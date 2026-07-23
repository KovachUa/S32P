package db

import (
	"context"
	"fmt"
	"time"

	"github.com/ipfs/go-datastore"
	"github.com/ipfs/go-datastore/query"
	"github.com/ipfs/boxo/blockservice"
	"github.com/ipfs/boxo/blockstore"
	"github.com/ipfs/boxo/exchange/offline"
	"github.com/ipfs/boxo/ipld/merkledag"
	badger "github.com/ipfs/go-ds-badger"
	crdt "github.com/ipfs/go-ds-crdt"
	pubsub "github.com/libp2p/go-libp2p-pubsub"
	"github.com/libp2p/go-libp2p/core/host"
)

// MetadataDB wraps the Merkle-CRDT datastore
type MetadataDB struct {
	Store       *crdt.Datastore
	ps          *pubsub.PubSub
	badgerStore *badger.Datastore
}

// NewMetadataDB initializes a Badger-backed CRDT datastore linked via GossipSub
func NewMetadataDB(ctx context.Context, h host.Host, dataPath string, clusterToken string) (*MetadataDB, error) {
	// 1. Initialize PubSub (GossipSub)
	ps, err := pubsub.NewGossipSub(ctx, h)
	if err != nil {
		return nil, fmt.Errorf("failed to create gossipsub: %w", err)
	}

	// 2. Initialize local Badger datastore for persistent storage
	badgerOpts := badger.DefaultOptions
	badgerStore, err := badger.NewDatastore(dataPath, &badgerOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize badger datastore: %w", err)
	}

	// 3. Configure the PubSub Broadcaster for CRDT
	topicName := fmt.Sprintf("s32p-metadata-%s", clusterToken)
	broadcaster, err := crdt.NewPubSubBroadcaster(ctx, ps, topicName)
	if err != nil {
		return nil, fmt.Errorf("failed to create pubsub broadcaster: %w", err)
	}

	// 4. Initialize DAGService required by CRDT
	bstore := blockstore.NewBlockstore(badgerStore)
	bservice := blockservice.New(bstore, offline.Exchange(bstore))
	dag := merkledag.NewDAGService(bservice)

	// 5. Initialize the CRDT Datastore
	opts := crdt.DefaultOptions()
	opts.RebroadcastInterval = 5 * time.Second

	crdtStore, err := crdt.New(
		badgerStore, 
		datastore.NewKey("s32p-crdt-namespace"), 
		dag,
		broadcaster, 
		opts,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create crdt datastore: %w", err)
	}

	return &MetadataDB{
		Store:       crdtStore,
		ps:          ps,
		badgerStore: badgerStore,
	}, nil
}

// Put saves a key-value pair into the global metadata database
func (db *MetadataDB) Put(ctx context.Context, key string, value []byte) error {
	return db.Store.Put(ctx, datastore.NewKey(key), value)
}

// Get retrieves a value by key from the metadata database
func (db *MetadataDB) Get(ctx context.Context, key string) ([]byte, error) {
	return db.Store.Get(ctx, datastore.NewKey(key))
}

// Close gracefully shuts down the CRDT store and BadgerDB
func (db *MetadataDB) Close() error {
	if err := db.Store.Close(); err != nil {
		return err
	}
	return db.badgerStore.Close()
}

// ListKeysWithPrefix returns all keys that start with a given prefix
func (db *MetadataDB) ListKeysWithPrefix(ctx context.Context, prefix string) ([]string, error) {
	q := query.Query{Prefix: prefix, KeysOnly: true}
	results, err := db.Store.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer results.Close()

	var keys []string
	for res := range results.Next() {
		if res.Error != nil {
			return nil, res.Error
		}
		keys = append(keys, res.Key)
	}
	return keys, nil
}
