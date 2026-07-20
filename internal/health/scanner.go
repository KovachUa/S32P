package health

import (
	"context"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"time"

	"s32p/internal/db"
)

// Scanner periodically checks local ZFS chunks to ensure they meet the replication factor
type Scanner struct {
	db              *db.MetadataDB
	zfsPool         string
	rebuildQueue    chan string // Queue of CIDs that need rebuilding
	requiredCopies  int         // Example: 2 for n-way mirror
}

// NewScanner initializes the auditor process
func NewScanner(database *db.MetadataDB, pool string, queue chan string) *Scanner {
	return &Scanner{
		db:             database,
		zfsPool:        pool,
		rebuildQueue:   queue,
		requiredCopies: 2, // Hardcoded for simplicity, usually from Bucket Policy
	}
}

// Start runs the background worker that audits local chunks
func (s *Scanner) Start(ctx context.Context) {
	// Run an audit every hour (using 1 minute for testing purposes)
	ticker := time.NewTicker(1 * time.Minute)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				log.Println("Scanner shutting down")
				return
			case <-ticker.C:
				s.auditLocalChunks(ctx)
			}
		}
	}()
}

// auditLocalChunks walks through the ZFS pool, finding local chunks and checking their global metadata
func (s *Scanner) auditLocalChunks(ctx context.Context) {
	basePath := "/" + s.zfsPool // e.g. /tank/s32p
	
	// This walks the local filesystem looking for chunk files.
	// In a real S3 system, this would only look in dataset directories.
	err := filepath.Walk(basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors like permission denied
		}
		if info.IsDir() {
			return nil
		}

		cid := info.Name()
		// Retrieve metadata about this CID from the global DB
		prefix := "chunk:" + cid + ":node:"
		keys, err := s.db.ListKeysWithPrefix(ctx, prefix)
		
		// If we can't find it or copies are fewer than required
		if err != nil || len(keys) < s.requiredCopies {
			
			// Add jitter to avoid Thundering Herd
			jitter := time.Duration(rand.Intn(10)) * time.Second
			go func(c string, j time.Duration) {
				time.Sleep(j)
				// Send to rebuild queue
				select {
				case s.rebuildQueue <- c:
					log.Printf("Scanner: CID %s queued for rebuild", c)
				default:
					// Queue full
				}
			}(cid, jitter)
		}
		return nil
	})

	if err != nil {
		log.Printf("Scanner Error: Failed to walk ZFS path: %v", err)
	}
}
