package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
)

// Config holds all runtime parameters for a Bridge-4 node.
// It is safe to copy; all fields are value types.
type Config struct {
	Port      int
	RootDir   string
	NodeName  string // Advertised via mDNS
	AuthToken string // Shared HMAC secret; empty = auth disabled
}

// Default returns sensible out-of-the-box settings.
// RootDir is ~/Bridge4 on desktop OSes, /sdcard/Bridge4 on Android.
func Default() *Config {
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "Bridge-4-Node"
	}
	return &Config{
		Port:     8765,
		RootDir:  defaultRootDir(),
		NodeName: hostname,
	}
}

// NewToken generates a cryptographically random 32-byte hex string.
// Call once on first run and persist the result — this is the shared
// HMAC secret used to authenticate peer requests.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func defaultRootDir() string {
	if runtime.GOOS == "android" {
		return "/sdcard/Bridge4"
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Bridge4")
}
