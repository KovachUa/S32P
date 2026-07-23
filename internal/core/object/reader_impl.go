package object

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	// Retrieve the raw data for this CID from the data plane
	data, err := s.dataPlane.GetChunk(ctx, cid)
	if err != nil {
		return nil, fmt.Errorf("failed to get node %s: %w", cid, err)
	}

	// Try to unmarshal as a DAGNode (intermediate nodes are stored as JSON)
	var node DAGNode
	if err := json.Unmarshal(data, &node); err != nil {
		// If unmarshal fails, this is a leaf node (raw data), not an intermediate node
		return nil, fmt.Errorf("CID %s is a leaf node, not an intermediate DAGNode", cid)
	}

	return &node, nil
}

// FlatDAGReader implements DAGReader for a flat DAG structure.
type FlatDAGReader struct {
	ctx      context.Context
	rootNode *DAGNode
	store    BlockStore

	// For io.Reader and io.Seeker state
	currentChunkIdx int
	chunkReader     *bytes.Reader
	position        int64

	// Cached chunk sizes for Seek support
	chunkSizes []int
	chunksLoaded bool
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

			// Cache chunk size for Seek
			r.ensureChunkSizes(r.currentChunkIdx, len(data))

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

// ensureChunkSizes grows the chunkSizes slice to accommodate the given index.
func (r *FlatDAGReader) ensureChunkSizes(idx int, size int) {
	for len(r.chunkSizes) <= idx {
		r.chunkSizes = append(r.chunkSizes, 0)
	}
	r.chunkSizes[idx] = size
}

// Seek implements io.Seeker for HTTP Range request support.
func (r *FlatDAGReader) Seek(offset int64, whence int) (int64, error) {
	var newPos int64
	switch whence {
	case io.SeekStart:
		newPos = offset
	case io.SeekCurrent:
		newPos = r.position + offset
	case io.SeekEnd:
		newPos = r.rootNode.DataSize + offset
	default:
		return r.position, errors.New("invalid whence")
	}

	if newPos < 0 {
		return r.position, errors.New("negative seek position")
	}
	if newPos > r.rootNode.DataSize {
		newPos = r.rootNode.DataSize
	}

	// If seeking to the same position, no-op
	if newPos == r.position {
		return r.position, nil
	}

	// Reset reader state and walk chunks to find the right position
	r.chunkReader = nil
	r.position = 0
	r.currentChunkIdx = 0

	// Walk through chunks to find the target position
	var accumulated int64
	for i, link := range r.rootNode.Links {
		// Check if we have cached size for this chunk
		var chunkSize int
		if i < len(r.chunkSizes) && r.chunkSizes[i] > 0 {
			chunkSize = r.chunkSizes[i]
		} else {
			// Need to fetch chunk to know its size
			data, err := r.store.GetBlock(r.ctx, link)
			if err != nil {
				return r.position, fmt.Errorf("seek: failed to read chunk %d: %w", i, err)
			}
			chunkSize = len(data)
			r.ensureChunkSizes(i, chunkSize)
		}

		if accumulated+int64(chunkSize) > newPos {
			// Target position is within this chunk
			data, err := r.store.GetBlock(r.ctx, link)
			if err != nil {
				return r.position, err
			}
			reader := bytes.NewReader(data)
			offsetInChunk := newPos - accumulated
			reader.Seek(offsetInChunk, io.SeekStart)
			r.chunkReader = reader
			r.currentChunkIdx = i + 1
			r.position = newPos
			return r.position, nil
		}
		accumulated += int64(chunkSize)
	}

	// Position is at or past the end
	r.position = r.rootNode.DataSize
	r.currentChunkIdx = len(r.rootNode.Links)
	return r.position, nil
}

func (r *FlatDAGReader) Close() error {
	r.chunkReader = nil
	return nil
}
