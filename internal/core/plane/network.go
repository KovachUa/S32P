package plane

import "context"

// NetworkClient abstracts the P2P network layer for the DataPlane,
// allowing it to fetch chunks from remote peers when they are missing locally.
type NetworkClient interface {
	// FetchChunk requests a chunk by its CID from the P2P network.
	FetchChunk(ctx context.Context, cid string) ([]byte, error)
}
