package bucket

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"s32p/internal/core/object"
	"s32p/internal/db"
)

// DBObjectIndex is a concrete implementation of ObjectIndex using the Gossip-DB.
type DBObjectIndex struct {
	db *db.MetadataDB
}

func NewDBObjectIndex(database *db.MetadataDB) *DBObjectIndex {
	return &DBObjectIndex{db: database}
}

func (i *DBObjectIndex) PutObject(ctx context.Context, bucketID, key string, obj *object.Object) error {
	metaKey := fmt.Sprintf("bucket:%s:file:%s:meta", bucketID, key)
	data, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	return i.db.Put(ctx, metaKey, data)
}

func (i *DBObjectIndex) GetObject(ctx context.Context, bucketID, key string) (*object.Object, error) {
	metaKey := fmt.Sprintf("bucket:%s:file:%s:meta", bucketID, key)
	data, err := i.db.Get(ctx, metaKey)
	if err != nil || len(data) == 0 {
		return nil, fmt.Errorf("object not found")
	}

	var obj object.Object
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, err
	}

	return &obj, nil
}

func (i *DBObjectIndex) ListObjects(ctx context.Context, bucketID, prefix, cursor string, limit int) ([]*object.Object, string, error) {
	searchPrefix := fmt.Sprintf("/bucket:%s:file:%s", bucketID, prefix)
	
	keys, err := i.db.ListKeysWithPrefix(ctx, "")
	if err != nil {
		return nil, "", err
	}

	var objects []*object.Object
	var newCursor string

	count := 0
	foundCursor := (cursor == "")

	for _, k := range keys {
		if !strings.HasPrefix(k, searchPrefix) {
			continue
		}
		
		if !strings.HasSuffix(k, ":meta") {
			continue
		}
		
		if !foundCursor {
			if k == cursor {
				foundCursor = true
			}
			continue
		}
		
		data, err := i.db.Get(ctx, strings.TrimPrefix(k, "/"))
		if err == nil {
			var obj object.Object
			if json.Unmarshal(data, &obj) == nil {
				// Because the schema currently doesn't store the key inside Object,
				// we manually assign it if needed, or simply return the structure.
				objects = append(objects, &obj)
				count++
			}
		}
		
		if count >= limit {
			newCursor = k
			break
		}
	}

	return objects, newCursor, nil
}

func (i *DBObjectIndex) DeleteObject(ctx context.Context, bucketID, key string) error {
	metaKey := fmt.Sprintf("bucket:%s:file:%s:meta", bucketID, key)
	return i.db.Put(ctx, metaKey, []byte("DELETED")) // Tombstone
}
