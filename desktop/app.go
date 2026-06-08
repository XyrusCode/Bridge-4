package main

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/xyrus/bridge4/core/config"
	"github.com/xyrus/bridge4/core/discovery"
	"github.com/xyrus/bridge4/core/server"
)

// PeerInfo is the JSON-serialisable peer representation sent to the frontend.
type PeerInfo struct {
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	WebDAVURL string `json:"webdavUrl"`
}

// FileEntry is one item in a directory listing.
type FileEntry struct {
	Name  string `json:"name"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size"`
	Mod   string `json:"mod"` // RFC3339
}

// ServerStatus is returned by GetStatus so the frontend can reflect current state.
type ServerStatus struct {
	Running  bool   `json:"running"`
	Port     int    `json:"port"`
	RootDir  string `json:"rootDir"`
	NodeName string `json:"nodeName"`
	URL      string `json:"url,omitempty"`
}

// App is the central object Wails binds to the frontend.
// Every exported method becomes callable as window.go.main.App.<Method>().
type App struct {
	ctx         context.Context
	srvCancel   context.CancelFunc
	broadcaster *discovery.Broadcaster
	scanner     *discovery.Scanner

	mu      sync.RWMutex
	peers   map[string]PeerInfo // keyed by Name, deduplicates mDNS bursts
	cfg     config.Config
	running bool
}

func NewApp() *App {
	def := config.Default()
	return &App{
		peers: make(map[string]PeerInfo),
		cfg:   *def,
	}
}

// startup is called once by Wails after the webview is ready.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// Begin scanning for peers immediately so the list populates before the
	// user manually starts their own server.
	a.scanner = discovery.NewScanner()
	go a.scanner.Browse(ctx)
	go a.collectPeers(ctx)
}

// shutdown is called by Wails when the window is closed.
func (a *App) shutdown(_ context.Context) {
	if a.srvCancel != nil {
		a.srvCancel()
	}
	if a.broadcaster != nil {
		a.broadcaster.Close()
	}
}

// collectPeers drains the scanner channel and merges results into the peer map.
// It also emits a "peers:updated" event so the frontend re-renders automatically.
func (a *App) collectPeers(ctx context.Context) {
	for {
		select {
		case peer, ok := <-a.scanner.Peers:
			if !ok {
				return
			}
			a.mu.Lock()
			a.peers[peer.Name] = PeerInfo{
				Name:      peer.Name,
				Host:      peer.Host,
				Port:      peer.Port,
				WebDAVURL: peer.WebDAVURL(),
			}
			a.mu.Unlock()
			runtime.EventsEmit(ctx, "peers:updated")
		case <-ctx.Done():
			return
		}
	}
}

// --- Bound methods (callable from JS) ---

// StartServer starts the WebDAV engine and mDNS broadcaster.
func (a *App) StartServer(rootDir string, port int, authToken string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.running {
		return fmt.Errorf("server already running")
	}

	a.cfg.RootDir = rootDir
	a.cfg.Port = port
	a.cfg.AuthToken = authToken

	srvCtx, cancel := context.WithCancel(a.ctx)
	a.srvCancel = cancel

	srv := server.New(&a.cfg)
	go func() {
		if err := srv.Start(srvCtx); err != nil {
			log.Printf("server stopped: %v", err)
		}
		a.mu.Lock()
		a.running = false
		a.mu.Unlock()
		runtime.EventsEmit(a.ctx, "server:stopped")
	}()

	// Advertise on mDNS.
	if a.broadcaster != nil {
		a.broadcaster.Close()
	}
	b, err := discovery.NewBroadcaster(a.cfg.NodeName, port, "1.0")
	if err != nil {
		log.Printf("mDNS broadcast unavailable: %v", err)
	} else {
		a.broadcaster = b
	}

	a.running = true
	runtime.EventsEmit(a.ctx, "server:started")
	return nil
}

// StopServer gracefully stops the running server and mDNS broadcast.
func (a *App) StopServer() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.srvCancel != nil {
		a.srvCancel()
		a.srvCancel = nil
	}
	if a.broadcaster != nil {
		a.broadcaster.Close()
		a.broadcaster = nil
	}
	a.running = false
}

// GetStatus returns a snapshot of the server's current state.
func (a *App) GetStatus() ServerStatus {
	a.mu.RLock()
	defer a.mu.RUnlock()
	s := ServerStatus{
		Running:  a.running,
		Port:     a.cfg.Port,
		RootDir:  a.cfg.RootDir,
		NodeName: a.cfg.NodeName,
	}
	if a.running {
		s.URL = fmt.Sprintf("http://localhost:%d/dav/", a.cfg.Port)
	}
	return s
}

// GetPeers returns the current snapshot of discovered peers.
func (a *App) GetPeers() []PeerInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]PeerInfo, 0, len(a.peers))
	for _, p := range a.peers {
		out = append(out, p)
	}
	return out
}

// ListLocalFiles returns entries in the given local filesystem path.
func (a *App) ListLocalFiles(dir string) ([]FileEntry, error) {
	return listDir(dir)
}

// ListRemoteFiles fetches a directory listing from a remote peer's WebDAV server.
// davURL should look like "http://192.168.1.5:8765/dav/Documents".
func (a *App) ListRemoteFiles(davURL string) ([]FileEntry, error) {
	return propfindDir(davURL, "")
}

// PickFolder opens the native OS folder-picker dialog and returns the chosen path.
func (a *App) PickFolder() (string, error) {
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose folder to share",
	})
	if err != nil {
		return "", err
	}
	return dir, nil
}

// GenerateToken produces a new HMAC auth secret for copy-paste pairing.
func (a *App) GenerateToken() (string, error) {
	return config.NewToken()
}

// --- helpers ---

func listDir(dir string) ([]FileEntry, error) {
	entries, err := fs.ReadDir(os.DirFS(dir), ".")
	if err != nil {
		return nil, err
	}
	out := make([]FileEntry, 0, len(entries))
	for _, e := range entries {
		info, _ := e.Info()
		fe := FileEntry{Name: e.Name(), IsDir: e.IsDir()}
		if info != nil {
			fe.Size = info.Size()
			fe.Mod = info.ModTime().Format(time.RFC3339)
		}
		out = append(out, fe)
	}
	return out, nil
}

// propfindDir issues a WebDAV PROPFIND with Depth:1 and parses the result
// into FileEntry slice. This is a minimal parser sufficient for directory listings.
func propfindDir(baseURL, _ string) ([]FileEntry, error) {
	req, err := http.NewRequest("PROPFIND", baseURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 207 {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	// Delegate XML parsing to the lightweight helper.
	return parsePropfind(resp.Body)
}

// parsePropfind is in propfind.go (next file).
