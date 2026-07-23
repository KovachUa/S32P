package p2p

import (
	"context"
	"encoding/hex"
	"fmt"

	"io"
	"os"
	"path/filepath"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/net/connmgr"
	"s32p/internal/config"
)

// Node wraps the libp2p host
type Node struct {
	Host host.Host
	Cfg  *config.Config
}

// NewNode initializes a new libp2p node
func NewNode(ctx context.Context, cfg *config.Config) (*Node, error) {
	// Create a new connection manager
	connmgr, err := connmgr.NewConnManager(
		100, // Lowwater
		400, // HighWater
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create connmgr: %w", err)
	}

	listenAddr := fmt.Sprintf("/ip4/%s/tcp/%s", cfg.ListenAddr, cfg.Port)

	// Create a new libp2p Host
	h, err := libp2p.New(
		// Listen on configured address
		libp2p.ListenAddrStrings(listenAddr),
		// Use the connection manager
		libp2p.ConnectionManager(connmgr),
		// NAT port mapping
		libp2p.NATPortMap(),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create libp2p host: %w", err)
	}

	fmt.Printf("Host created. We are: %s\n", h.ID())
	fmt.Printf("Listening on:\n")
	for _, addr := range h.Addrs() {
		fmt.Printf(" - %s/p2p/%s\n", addr, h.ID())
	}

	return &Node{
		Host: h,
		Cfg:  cfg,
	}, nil
}

// Close shuts down the node
func (n *Node) Close() error {
	return n.Host.Close()
}

// Info returns the peer's info
func (n *Node) Info() peer.AddrInfo {
	return peer.AddrInfo{
		ID:    n.Host.ID(),
		Addrs: n.Host.Addrs(),
	}
}

// SetupChunkSync configures the libp2p stream handler for serving chunks
func (n *Node) SetupChunkSync(zfsPool string) {
	n.Host.SetStreamHandler("/s32p/chunk/1.0.0", func(s network.Stream) {
		defer s.Close()
		
		cidBuf := make([]byte, 64) // BLAKE3 hex is 64 chars
		readLen, err := io.ReadFull(s, cidBuf)
		if err != nil {
			return
		}
		cid := string(cidBuf[:readLen])

		// Validate that cid is a valid hex string (BLAKE3 hash)
		if _, err := hex.DecodeString(cid); err != nil || len(cid) != 64 {
			return
		}

		datasetPath := filepath.Join("/", zfsPool, "chunks")
		chunkPath := filepath.Join(datasetPath, cid)
		data, err := os.ReadFile(chunkPath)
		if err != nil {
			return // Chunk not found locally
		}

		s.Write(data)
	})
}
