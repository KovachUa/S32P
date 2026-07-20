package plane

import (
	"context"

	"s32p/internal/core/storage"
)

// P2PDataPlane implements DataPlane.
// It writes to the LocalBackend and in a real distributed system,
// it would asynchronously broadcast the chunks to peer nodes.
type P2PDataPlane struct {
	localBackend storage.LocalBackend
	network      NetworkClient
}

func NewP2PDataPlane(backend storage.LocalBackend, netClient NetworkClient) *P2PDataPlane {
	return &P2PDataPlane{
		localBackend: backend,
		network:      netClient,
	}
}

func (dp *P2PDataPlane) PutChunk(ctx context.Context, cid string, data []byte) error {
	// Synchronously write to local storage
	err := dp.localBackend.Write(ctx, cid, data)
	if err != nil {
		return err
	}
	
	return nil
}

func (dp *P2PDataPlane) GetChunk(ctx context.Context, cid string) ([]byte, error) {
	// First, try reading from local backend
	data, err := dp.localBackend.Read(ctx, cid)
	if err == nil {
		return data, nil
	}
	
	// If the file is not found or corrupted locally, fetch from network
	if (err == storage.ErrChunkNotFound || err == storage.ErrDataCorrupted) && dp.network != nil {
		data, netErr := dp.network.FetchChunk(ctx, cid)
		if netErr == nil {
			// Save the fetched chunk locally to heal/cache it
			_ = dp.localBackend.Write(ctx, cid, data)
			return data, nil
		}
	}
	
	return nil, err
}
