package server

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"

	"github.com/xyrus/bridge4/core/config"
	"golang.org/x/net/webdav"
)

// Server is a WebDAV HTTP server backed by the local filesystem.
// Create one with New and call Start in a goroutine; cancel the context to
// trigger a graceful shutdown.
type Server struct {
	cfg     *config.Config
	httpSrv *http.Server
}

// New constructs a Server from the given Config. It does not start listening.
func New(cfg *config.Config) *Server {
	return &Server{cfg: cfg}
}

// Start binds the TCP port, begins serving WebDAV, and blocks until ctx is
// cancelled or a fatal listen error occurs.
//
// It returns nil after a clean shutdown (context cancelled) and a non-nil
// error only on unexpected failures (e.g., port already in use).
func (s *Server) Start(ctx context.Context) error {
	davHandler := &webdav.Handler{
		// /dav is the mount prefix; Windows Explorer expects it at the end of the URL.
		Prefix:     "/dav",
		FileSystem: webdav.Dir(s.cfg.RootDir),
		// MemLS is required for the LOCK/UNLOCK methods that Windows Explorer
		// uses before writing files. Without it, writes fail with 405.
		LockSystem: webdav.NewMemLS(),
		Logger: func(r *http.Request, err error) {
			if err != nil {
				log.Printf("WebDAV [%s %s]: %v", r.Method, r.URL.Path, err)
			}
		},
	}

	mux := http.NewServeMux()

	// /ping is a lightweight health check — used by the peer discovery layer
	// to confirm that a discovered mDNS node is actually serving.
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "bridge4-ok")
	})

	// Layer auth middleware over the DAV handler when a secret is configured.
	var davRoute http.Handler = davHandler
	if s.cfg.AuthToken != "" {
		davRoute = basicAuthMiddleware(s.cfg.AuthToken, davHandler)
	}
	mux.Handle("/dav/", davRoute)

	addr := fmt.Sprintf(":%d", s.cfg.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}

	s.httpSrv = &http.Server{Handler: mux}

	// Watch the context in a goroutine so Shutdown is called exactly once.
	go func() {
		<-ctx.Done()
		_ = s.httpSrv.Shutdown(context.Background())
	}()

	log.Printf("WebDAV server listening on %s  (root: %s)", addr, s.cfg.RootDir)
	if err := s.httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
