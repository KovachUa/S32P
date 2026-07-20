package consistency

import (
	"context"
	"encoding/json"
	"fmt"

	"s32p/internal/core/object"
	"s32p/internal/db"
)

// DBCoordinator implements Coordinator using the local MetadataDB.
// In a real P2P quorum environment (Dynamo-style W+R>N), this would 
// block until W nodes confirm the write, and read from R nodes.
// For now, since MetadataDB is built on go-ds-crdt, writes are broadcasted, 
// and we simulate the synchronous wait by ensuring local write succeeds.
type DBCoordinator struct {
	db *db.MetadataDB
}

func NewDBCoordinator(database *db.MetadataDB) *DBCoordinator {
	return &DBCoordinator{db: database}
}

func (c *DBCoordinator) WriteMetadataSynchronously(ctx context.Context, bucketID, objectKey string, obj *object.Object) error {
	metaKey := fmt.Sprintf("bucket:%s:file:%s:meta", bucketID, objectKey)
	data, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	
	// db.Put is synchronously writing to BadgerDB and putting it into the Gossip broadcast queue.
	// We assume success means it's durably written locally.
	return c.db.Put(ctx, metaKey, data)
}

func (c *DBCoordinator) ReadMetadataSynchronously(ctx context.Context, bucketID, objectKey string) (*object.Object, error) {
	metaKey := fmt.Sprintf("bucket:%s:file:%s:meta", bucketID, objectKey)
	data, err := c.db.Get(ctx, metaKey)
	if err != nil || len(data) == 0 {
		return nil, fmt.Errorf("metadata not found in quorum")
	}

	var obj object.Object
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, err
	}

	return &obj, nil
}
