package discovery

import "fmt"

// Peer is an immutable snapshot of a discovered Bridge-4 node.
// It carries everything needed to connect without further DNS queries.
type Peer struct {
	Name string // mDNS instance name (human-readable, e.g. "Xyrus-PC")
	Host string // IPv4 address as a dotted-decimal string
	Port int
}

// WebDAVURL returns the base WebDAV URL for this peer.
// Append a relative path to browse or transfer files, e.g.:
//
//	http.Get(peer.WebDAVURL() + "/Documents/notes.txt")
func (p Peer) WebDAVURL() string {
	return fmt.Sprintf("http://%s:%d/dav", p.Host, p.Port)
}

// PingURL returns the health-check endpoint for this peer.
func (p Peer) PingURL() string {
	return fmt.Sprintf("http://%s:%d/ping", p.Host, p.Port)
}

func (p Peer) String() string {
	return fmt.Sprintf("%s @ %s:%d", p.Name, p.Host, p.Port)
}
