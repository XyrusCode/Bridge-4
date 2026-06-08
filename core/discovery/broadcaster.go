package discovery

import (
	"fmt"

	"github.com/grandcat/zeroconf"
)

// ServiceType is the private mDNS service identifier for Bridge-4.
// Using a non-standard name avoids collisions with generic WebDAV (_webdav._tcp)
// and lets us filter results to Bridge-4 nodes exclusively.
const ServiceType = "_bridge4._tcp"

// Broadcaster registers this node on the local multicast DNS network so that
// other Bridge-4 instances can discover it without manual IP configuration.
type Broadcaster struct {
	srv *zeroconf.Server
}

// NewBroadcaster starts advertising the given node on mDNS immediately.
// version is embedded in the TXT record so peers can detect incompatible versions.
//
// Call Close() before the process exits to send mDNS goodbye packets (TTL=0),
// which causes peers to evict this node from their caches right away instead of
// waiting for the default 75-second TTL to expire.
func NewBroadcaster(nodeName string, port int, version string) (*Broadcaster, error) {
	txt := []string{
		"ver=" + version,
		"app=bridge4",
	}
	srv, err := zeroconf.Register(nodeName, ServiceType, "local.", port, txt, nil)
	if err != nil {
		return nil, fmt.Errorf("mDNS register: %w", err)
	}
	return &Broadcaster{srv: srv}, nil
}

// Close sends mDNS goodbye packets and releases the multicast socket.
// It is safe to call multiple times.
func (b *Broadcaster) Close() {
	if b.srv != nil {
		b.srv.Shutdown()
	}
}
