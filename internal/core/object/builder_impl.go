package object

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"

	"lukechampine.com/blake3"
	chunk "github.com/ipfs/boxo/chunker"

)

// StreamChunker implements Chunker.
type StreamChunker struct {
	splitter chunk.Splitter
}

func NewStreamChunker(r io.Reader) (*StreamChunker, error) {
	splitter, err := chunk.FromString(r, "fastcdc-262144")
	if err != nil {
		return nil, err
	}
	return &StreamChunker{splitter: splitter}, nil
}

func (s *StreamChunker) NextChunk() ([]byte, error) {
	return s.splitter.NextBytes()
}

// StreamDAGBuilder implements DAGBuilder using DataPlane.
type StreamDAGBuilder struct {
	dataPlane DataPlane
}

func NewStreamDAGBuilder(dp DataPlane) *StreamDAGBuilder {
	return &StreamDAGBuilder{
		dataPlane: dp,
	}
}

func (b *StreamDAGBuilder) BuildFromStream(ctx context.Context, r io.Reader) (*DAGNode, error) {
	ch, err := NewStreamChunker(r)
	if err != nil {
		return nil, fmt.Errorf("failed to init chunker: %w", err)
	}

	var childLinks []string
	var totalSize int64

	for {
		data, err := ch.NextChunk()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		// Calculate hash
		hash := blake3.Sum256(data)
		cid := hex.EncodeToString(hash[:])

		// Save the chunk using DataPlane (which saves locally and schedules replication)
		if err := b.dataPlane.PutChunk(ctx, cid, data); err != nil {
			return nil, fmt.Errorf("failed to save chunk: %w", err)
		}

		childLinks = append(childLinks, cid)
		totalSize += int64(len(data))
	}

	rootHashInput := ""
	for _, l := range childLinks {
		rootHashInput += l
	}
	rootHashBytes := blake3.Sum256([]byte(rootHashInput))
	rootCID := hex.EncodeToString(rootHashBytes[:])

	return NewDAGNode(rootCID, childLinks, totalSize), nil
}
