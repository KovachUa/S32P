package object

import (
	"bytes"
	"context"
	"errors"
	"io"

)

// DataPlaneBlockStore implements BlockStore using DataPlane and ControlPlane.
type DataPlaneBlockStore struct {
	dataPlane    DataPlane
	controlPlane ControlPlane
}

func NewDataPlaneBlockStore(dp DataPlane, cp ControlPlane) *DataPlaneBlockStore {
	return &DataPlaneBlockStore{
		dataPlane:    dp,
		controlPlane: cp,
	}
}

func (s *DataPlaneBlockStore) GetBlock(ctx context.Context, cid string) ([]byte, error) {
	return s.dataPlane.GetChunk(ctx, cid)
}

func (s *DataPlaneBlockStore) GetNode(ctx context.Context, cid string) (*DAGNode, error) {
	return nil, errors.New("GetNode by CID is not implemented")
}

// FlatDAGReader implements DAGReader for a flat DAG structure.
type FlatDAGReader struct {
	ctx      context.Context
	rootNode *DAGNode
	store    BlockStore

	// For io.Reader and io.Seeker state
	currentChunkIdx int
	chunkReader     io.Reader
	position        int64
}

func NewDAGReader(ctx context.Context, rootNode *DAGNode, store BlockStore) (*FlatDAGReader, error) {
	if rootNode == nil {
		return nil, errors.New("nil root node")
	}
	return &FlatDAGReader{
		ctx:      ctx,
		rootNode: rootNode,
		store:    store,
	}, nil
}

func (r *FlatDAGReader) Read(p []byte) (n int, err error) {
	if r.position >= r.rootNode.DataSize {
		return 0, io.EOF
	}

	for {
		if r.chunkReader == nil {
			if r.currentChunkIdx >= len(r.rootNode.Links) {
				return 0, io.EOF
			}
			
			cid := r.rootNode.Links[r.currentChunkIdx]
			data, err := r.store.GetBlock(r.ctx, cid)
			if err != nil {
				return 0, err
			}
			r.chunkReader = bytes.NewReader(data)
			r.currentChunkIdx++
		}

		n, err = r.chunkReader.Read(p)
		r.position += int64(n)
		
		if err == io.EOF {
			// Current chunk is done, move to next in the next loop iteration
			r.chunkReader = nil
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}

func (r *FlatDAGReader) Seek(offset int64, whence int) (int64, error) {
	if offset != r.position {
		return r.position, errors.New("seeking not implemented")
	}
	return r.position, nil
}

func (r *FlatDAGReader) Close() error {
	r.chunkReader = nil
	return nil
}
