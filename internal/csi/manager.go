package csi

import (
	"context"
	"errors"
	"fmt"
	"s32p/internal/db"

	"github.com/ipfs/go-datastore"
)

var (
	ErrBucketExists   = errors.New("bucket already exists")
	ErrBucketNotFound = errors.New("bucket not found")
)

// StorageManager defines the interface for interacting with the P2P storage network
type StorageManager interface {
	CreateBucket(ctx context.Context, name string, acl string) error
	DeleteBucket(ctx context.Context, name string) error
	BucketExists(ctx context.Context, name string) (bool, error)
	CreateSnapshot(ctx context.Context, name string, sourceVolumeId string) error
	DeleteSnapshot(ctx context.Context, snapshotId string) error
}

// P2PStorageManager implements StorageManager using the underlying Gossip DB
type P2PStorageManager struct {
	metadataDB *db.MetadataDB
}

// NewP2PStorageManager creates a new instance of P2PStorageManager
func NewP2PStorageManager(database *db.MetadataDB) *P2PStorageManager {
	return &P2PStorageManager{
		metadataDB: database,
	}
}

// CreateBucket creates a new bucket in the Gossip DB
func (m *P2PStorageManager) CreateBucket(ctx context.Context, name string, acl string) error {
	exists, err := m.BucketExists(ctx, name)
	if err != nil {
		return err
	}
	if exists {
		return ErrBucketExists
	}

	key := fmt.Sprintf("/bucket/acl/%s", name)
	// Storing ACL setting for the bucket
	return m.metadataDB.Put(ctx, key, []byte(acl))
}

// DeleteBucket marks a bucket as deleted (tombstone)
func (m *P2PStorageManager) DeleteBucket(ctx context.Context, name string) error {
	exists, err := m.BucketExists(ctx, name)
	if err != nil {
		return err
	}
	if !exists {
		return ErrBucketNotFound
	}

	key := fmt.Sprintf("/bucket/acl/%s", name)
	// Tombstone approach for P2P network instead of actual deletion
	return m.metadataDB.Put(ctx, key, []byte("DELETED"))
}

// BucketExists checks if a bucket is currently registered and not deleted
func (m *P2PStorageManager) BucketExists(ctx context.Context, name string) (bool, error) {
	key := fmt.Sprintf("/bucket/acl/%s", name)
	val, err := m.metadataDB.Get(ctx, key)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	if string(val) == "DELETED" {
		return false, nil
	}
	return true, nil
}

// CreateSnapshot creates a snapshot by just referencing the current Root CID of the bucket
func (m *P2PStorageManager) CreateSnapshot(ctx context.Context, name string, sourceVolumeId string) error {
	exists, err := m.BucketExists(ctx, sourceVolumeId)
	if err != nil {
		return err
	}
	if !exists {
		return ErrBucketNotFound
	}

	snapKey := fmt.Sprintf("/snapshot/%s", name)
	// Fast O(1) text link to the volume's current state (or Root CID)
	return m.metadataDB.Put(ctx, snapKey, []byte(sourceVolumeId))
}

// DeleteSnapshot tomb-stones a snapshot
func (m *P2PStorageManager) DeleteSnapshot(ctx context.Context, snapshotId string) error {
	snapKey := fmt.Sprintf("/snapshot/%s", snapshotId)
	return m.metadataDB.Put(ctx, snapKey, []byte("DELETED"))
}
