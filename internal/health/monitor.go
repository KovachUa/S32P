package health

import (
	"context"
	"fmt"
	"log"
	"time"

	"s32p/internal/db"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/p2p/protocol/ping"
)

type NodeStatus string

const (
	StatusOnline   NodeStatus = "Online"
	StatusOffline  NodeStatus = "Offline"
	StatusDegraded NodeStatus = "Degraded"
)

// Monitor periodically checks the health of known cluster peers
type Monitor struct {
	host host.Host
	db   *db.MetadataDB
}

// NewMonitor initializes a new health monitor for P2P nodes
func NewMonitor(h host.Host, database *db.MetadataDB) *Monitor {
	return &Monitor{
		host: h,
		db:   database,
	}
}

// Start runs the background worker that pings peers
func (m *Monitor) Start(ctx context.Context) {
	// Run every 30 seconds
	ticker := time.NewTicker(30 * time.Second)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				log.Println("Health Monitor shutting down")
				return
			case <-ticker.C:
				m.checkPeers(ctx)
			}
		}
	}()
}

// checkPeers pings all connected peers and updates their status in MetadataDB
func (m *Monitor) checkPeers(ctx context.Context) {
	peers := m.host.Network().Peers()
	if len(peers) == 0 {
		return
	}

	for _, p := range peers {
		status := StatusOffline
		
		// Ping the peer with a 5 second timeout
		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		resCh := ping.Ping(pingCtx, m.host, p)
		
		select {
		case res := <-resCh:
			if res.Error == nil {
				status = StatusOnline
			}
		case <-pingCtx.Done():
			status = StatusOffline
		}
		cancel()

		// Save status to DB (e.g. /node/status/<peer_id> -> "Online")
		key := fmt.Sprintf("node/status/%s", p.String())
		if err := m.db.Put(ctx, key, []byte(status)); err != nil {
			log.Printf("Health Error: Failed to update status for peer %s: %v", p, err)
		} else {
			// Uncomment for debug: log.Printf("Peer %s is %s", p, status)
		}
	}
}
