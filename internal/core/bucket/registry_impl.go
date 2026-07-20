package bucket

import (
	"context"
	"encoding/json"
	"strings"

	"s32p/internal/db"
)

// DBGlobalRegistry implements GlobalRegistry using MetadataDB.
type DBGlobalRegistry struct {
	db *db.MetadataDB
}

func NewDBGlobalRegistry(database *db.MetadataDB) *DBGlobalRegistry {
	return &DBGlobalRegistry{
		db: database,
	}
}

func (r *DBGlobalRegistry) AnnounceBucket(ctx context.Context, b *Bucket) error {
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	key := "bucket:meta:" + b.Name
	return r.db.Put(ctx, key, data)
}

func (r *DBGlobalRegistry) ResolveBucket(ctx context.Context, name string) (*Bucket, error) {
	key := "bucket:meta:" + name
	data, err := r.db.Get(ctx, key)
	if err != nil || len(data) == 0 {
		return nil, ErrInvalidBucketName // or ErrNotFound
	}
	var b Bucket
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

func (r *DBGlobalRegistry) ListBuckets(ctx context.Context) ([]*Bucket, error) {
	keys, err := r.db.ListKeysWithPrefix(ctx, "")
	if err != nil {
		return nil, err
	}

	var buckets []*Bucket
	for _, k := range keys {
		if strings.HasPrefix(k, "/bucket:meta:") {
			data, err := r.db.Get(ctx, strings.TrimPrefix(k, "/"))
			if err == nil {
				var b Bucket
				if json.Unmarshal(data, &b) == nil {
					buckets = append(buckets, &b)
				}
			}
		}
	}
	return buckets, nil
}
