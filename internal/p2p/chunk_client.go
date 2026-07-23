package p2p

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
)

// FetchChunk tries to fetch a chunk from known peers.
// This implements the plane.NetworkClient interface.
func (n *Node) FetchChunk(ctx context.Context, cid string) ([]byte, error) {
	// 1. Get a list of peers from the peerstore
	peers := n.Host.Network().Peers()
	if len(peers) == 0 {
		return nil, fmt.Errorf("no p2p peers available to fetch chunk")
	}

	// 2. Try peers one by one (in a real system, we would query a DHT to find who has the chunk)
	for _, p := range peers {
		data, err := n.fetchFromPeer(ctx, p, cid)
		if err == nil {
			return data, nil
		}
	}

	return nil, fmt.Errorf("chunk not found in p2p network")
}

func (n *Node) fetchFromPeer(ctx context.Context, p peer.ID, cid string) ([]byte, error) {
	// Open a stream to the peer using the chunk sync protocol
	streamCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	s, err := n.Host.NewStream(streamCtx, p, protocol.ID("/s32p/chunk/1.0.0"))
	if err != nil {
		return nil, err
	}
	defer s.Close()

	// Send the CID we want
	// The protocol expects exactly 64 bytes for BLAKE3 hex. 
	// If it's shorter/longer we should pad/truncate, but BLAKE3 hex is 64 bytes.
	cidBytes := []byte(cid)
	if len(cidBytes) != 64 {
		return nil, fmt.Errorf("invalid CID length: expected 64, got %d", len(cidBytes))
	}

	_, err = s.Write(cidBytes)
	if err != nil {
		return nil, err
	}

	// Read the chunk data back (limit to prevent OOM from malicious peers)
	const maxChunkSize = 512 * 1024 // 512KB max
	data, err := io.ReadAll(io.LimitReader(s, maxChunkSize))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("peer returned empty chunk")
	}

	return data, nil
}
