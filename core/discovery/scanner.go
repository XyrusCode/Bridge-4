package discovery

import (
	"context"
	"log"

	"github.com/grandcat/zeroconf"
)

// Scanner continuously browses the local network for Bridge-4 peers.
// Discovered peers are sent on the Peers channel. The channel is buffered
// (capacity 32) so brief slowdowns in the receiver won't block the mDNS loop.
type Scanner struct {
	// Peers receives each discovered peer. The channel is never closed by Scanner;
	// callers should stop reading when their context is done.
	Peers chan Peer
}

// NewScanner allocates a Scanner with a buffered channel.
func NewScanner() *Scanner {
	return &Scanner{Peers: make(chan Peer, 32)}
}

// Browse starts mDNS discovery and blocks until ctx is cancelled.
// Run this in a dedicated goroutine:
//
//	scanner := discovery.NewScanner()
//	go scanner.Browse(ctx)
//	for peer := range scanner.Peers { ... }
//
// Browse only surfaces peers with at least one IPv4 address to avoid sending
// link-local IPv6 addresses that may not be routable across the LAN.
func (s *Scanner) Browse(ctx context.Context) {
	resolver, err := zeroconf.NewResolver()
	if err != nil {
		log.Printf("discovery: mDNS resolver init error: %v", err)
		return
	}

	// zeroconf streams *ServiceEntry values into this channel as they are
	// discovered; it closes the channel when ctx is done.
	entries := make(chan *zeroconf.ServiceEntry)

	// Fan-out goroutine: convert zeroconf entries to our Peer type.
	go func() {
		for entry := range entries {
			if len(entry.AddrIPv4) == 0 {
				continue
			}
			select {
			case s.Peers <- Peer{
				Name: entry.Instance,
				Host: entry.AddrIPv4[0].String(),
				Port: entry.Port,
			}:
			case <-ctx.Done():
				return
			}
		}
	}()

	if err := resolver.Browse(ctx, ServiceType, "local.", entries); err != nil {
		log.Printf("discovery: mDNS browse error: %v", err)
	}
}
