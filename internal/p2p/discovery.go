package p2p

import (
	"context"
	"fmt"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/mdns"
)

// discoveryNotifee is a handler that gets notified when new peers are discovered via mDNS
type discoveryNotifee struct {
	h host.Host
}

// HandlePeerFound connects to peers discovered via mDNS
func (n *discoveryNotifee) HandlePeerFound(pi peer.AddrInfo) {
	fmt.Printf("mDNS: Found peer: %s\n", pi.ID)
	if pi.ID == n.h.ID() {
		return // Don't connect to ourselves
	}
	err := n.h.Connect(context.Background(), pi)
	if err != nil {
		fmt.Printf("mDNS: Failed to connect to peer %s: %s\n", pi.ID, err)
	} else {
		fmt.Printf("mDNS: Successfully connected to peer %s\n", pi.ID)
	}
}

// SetupDiscovery sets up mDNS discovery for the given host and cluster token
func SetupDiscovery(h host.Host, token string) (mdns.Service, error) {
	// Use the cluster token as the rendezvous string to only find peers in the same cluster
	rendezvous := fmt.Sprintf("s32p-cluster-%s", token)

	mdnsService := mdns.NewMdnsService(h, rendezvous, &discoveryNotifee{h: h})
	if err := mdnsService.Start(); err != nil {
		return nil, fmt.Errorf("failed to start mDNS service: %w", err)
	}

	fmt.Printf("mDNS discovery started with token: %s\n", rendezvous)
	return mdnsService, nil
}
