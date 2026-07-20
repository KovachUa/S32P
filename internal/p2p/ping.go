package p2p

import (
	"fmt"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/p2p/protocol/ping"
)

// SetupPing configures the libp2p ping protocol on the host.
// This is used to test basic connectivity between peers.
func SetupPing(h host.Host) *ping.PingService {
	// PingService intercepts ping requests from other peers
	pingService := ping.NewPingService(h)

	// Since NewPingService automatically registers the stream handler,
	// we just print that it's ready.
	fmt.Println("Ping service registered")
	return pingService
}
