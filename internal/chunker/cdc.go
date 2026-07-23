package chunker

import (
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"lukechampine.com/blake3"
	chunk "github.com/ipfs/boxo/chunker"
)

// Chunk represents a block of data and its cryptographic CID
type Chunk struct {
	CID  string
	Data []byte
}

// Chunker splits an io.Reader into Chunks using FastCDC and hashes them with BLAKE3
func SplitAndHash(r io.Reader) ([]Chunk, error) {
	// Create a FastCDC chunker with average chunk size of 256KB
	// Since go-ipfs-chunker doesn't directly export NewFastCDC, 
	// we use FromString to initialize it
	splitter, err := chunk.FromString(r, "fastcdc-262144") // 256KB
	if err != nil {
		return nil, fmt.Errorf("failed to create chunker: %w", err)
	}

	var chunks []Chunk

	// Read chunks until EOF
	for {
		c, err := splitter.NextBytes()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("chunking error: %w", err)
		}

		// Calculate BLAKE3 hash for the chunk
		hash := blake3.Sum256(c)
		cid := hex.EncodeToString(hash[:])

		chunks = append(chunks, Chunk{
			CID:  cid,
			Data: c,
		})
	}

	return chunks, nil
}

// SaveChunk writes a chunk to the specified ZFS dataset directory
// The filename will be the CID
func SaveChunk(datasetPath string, chunk Chunk) error {
	filePath := filepath.Join(datasetPath, chunk.CID)
	
	// Open file with O_CREATE|O_WRONLY|O_EXCL to prevent overwriting if it already exists
	// This gives us instant deduplication
	f, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
	if err != nil {
		if os.IsExist(err) {
			// Chunk already exists, deduplication successful!
			return nil
		}
		return fmt.Errorf("failed to open chunk file %s: %w", filePath, err)
	}
	if _, err := f.Write(chunk.Data); err != nil {
		f.Close()
		os.Remove(filePath)
		return fmt.Errorf("failed to write chunk data: %w", err)
	}

	return f.Close()
}
