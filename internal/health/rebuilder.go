package health

import (
	"context"
	"encoding/hex"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"lukechampine.com/blake3"
	"s32p/internal/chunker"
	"s32p/internal/db"
)

// Rebuilder consumes CIDs from the rebuild queue and fetches missing chunks from P2P
type Rebuilder struct {
	db           *db.MetadataDB
	host         host.Host
	rebuildQueue chan string
	zfsPool      string
}

// NewRebuilder initializes a Rebuilder process
func NewRebuilder(database *db.MetadataDB, h host.Host, pool string, queue chan string) *Rebuilder {
	return &Rebuilder{
		db:           database,
		host:         h,
		zfsPool:      pool,
		rebuildQueue: queue,
	}
}

// Start begins listening to the rebuild queue
func (r *Rebuilder) Start(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			log.Println("Rebuilder shutting down")
			return
		case cid := <-r.rebuildQueue:
			r.rebuildChunk(ctx, cid)
		}
	}
}

// rebuildChunk finds the chunk on another node via P2P and downloads it
func (r *Rebuilder) rebuildChunk(ctx context.Context, cid string) {
	log.Printf("Rebuilder: Starting recovery for CID %s", cid)

	// Step 1: Query MetadataDB for nodes that hold this CID
	prefix := "chunk:" + cid + ":node:"
	keys, err := r.db.ListKeysWithPrefix(ctx, prefix)
	if err != nil || len(keys) == 0 {
		log.Printf("Rebuilder Error: No source found for CID %s", cid)
		return
	}
	
	targetNodeStr := strings.TrimPrefix(keys[0], prefix)
	if targetNodeStr == r.host.ID().String() {
		return // we already have it
	}
	
	peerID, err := peer.Decode(targetNodeStr)
	if err != nil {
		log.Printf("Rebuilder Error: Invalid peer ID %s", targetNodeStr)
		return
	}

	// Step 2: Establish libp2p stream to targetNode and request the chunk
	stream, err := r.host.NewStream(ctx, peerID, "/s32p/chunk/1.0.0")
	if err != nil {
		log.Printf("Rebuilder Error: Failed to connect to %s: %v", targetNodeStr, err)
		return
	}
	defer stream.Close()

	_, err = stream.Write([]byte(cid))
	if err != nil {
		return
	}

	const maxChunkSize = 512 * 1024 // 512KB max
	data, err := io.ReadAll(io.LimitReader(stream, maxChunkSize))
	if err != nil || len(data) == 0 {
		log.Printf("Rebuilder Error: Failed to read chunk from %s", targetNodeStr)
		return
	}

	// Verify data integrity by checking BLAKE3 hash
	hash := blake3.Sum256(data)
	computedCID := hex.EncodeToString(hash[:])
	if computedCID != cid {
		log.Printf("Rebuilder Error: Data integrity check failed for CID %s (got %s)", cid, computedCID)
		return
	}

	// Step 3: Save to local ZFS dataset
	chunk := chunker.Chunk{
		CID:  cid,
		Data: data,
	}
	
	datasetPath := filepath.Join("/", r.zfsPool, "chunks")
	os.MkdirAll(datasetPath, 0755)

	if err := chunker.SaveChunk(datasetPath, chunk); err != nil {
		log.Printf("Rebuilder Error: Failed to save recovered chunk %s: %v", cid, err)
	} else {
		log.Printf("Rebuilder: Successfully recovered CID %s to ZFS", cid)
		
		// Step 4: Update MetadataDB to announce we now also have a copy of this chunk
		chunkNodeKey := "chunk:" + cid + ":node:" + r.host.ID().String()
		r.db.Put(ctx, chunkNodeKey, []byte("1"))
	}
}
