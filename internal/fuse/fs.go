package fuse

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"syscall"
	"time"

	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
	"s32p/internal/core/bucket"
	"s32p/internal/core/consistency"
	"s32p/internal/core/object"
	"s32p/internal/core/plane"
	"s32p/internal/core/storage"
	"s32p/internal/db"
)

// P2PFileSystem is our root FUSE filesystem node
type P2PFileSystem struct {
	fs.Inode
	bucketName string
	metadataDB *db.MetadataDB
	zfsPool    string
	netClient  plane.NetworkClient
	mu         sync.Mutex // For protecting local metadata operations in memory
}

var _ = (fs.NodeGetattrer)((*P2PFileSystem)(nil))
var _ = (fs.NodeReaddirer)((*P2PFileSystem)(nil))
var _ = (fs.NodeLookuper)((*P2PFileSystem)(nil))
var _ = (fs.NodeCreater)((*P2PFileSystem)(nil))

// FileMeta holds metadata for a file in the P2P system
type FileMeta struct {
	Name  string    `json:"name"`
	Size  uint64    `json:"size"`
	Mtime time.Time `json:"mtime"`
}

// NewP2PFileSystem creates a new FUSE root node for a bucket
func NewP2PFileSystem(bucketName string, mdb *db.MetadataDB, zfsPool string, netClient plane.NetworkClient) *P2PFileSystem {
	return &P2PFileSystem{
		bucketName: bucketName,
		metadataDB: mdb,
		zfsPool:    zfsPool,
		netClient:  netClient,
	}
}

// Getattr returns the attributes of the root directory
func (f *P2PFileSystem) Getattr(ctx context.Context, fh fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	out.Mode = fuse.S_IFDIR | 0755
	out.Nlink = 2
	return fs.OK
}

// Readdir lists the contents of the root directory
func (f *P2PFileSystem) Readdir(ctx context.Context) (fs.DirStream, syscall.Errno) {
	index := bucket.NewDBObjectIndex(f.metadataDB)
	objects, _, err := index.ListObjects(ctx, f.bucketName, "", "", 1000)
	
	entries := []fuse.DirEntry{}
	if err == nil {
		for _, obj := range objects {
			entries = append(entries, fuse.DirEntry{
				Mode: fuse.S_IFREG,
				Name: obj.Key,
			})
		}
	}

	return fs.NewListDirStream(entries), fs.OK
}

// Lookup finds a file in the directory
func (f *P2PFileSystem) Lookup(ctx context.Context, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	// Use ControlPlane to check if object exists and get metadata
	coordinator := consistency.NewDBCoordinator(f.metadataDB)
	controlPlane := plane.NewDBControlPlane(coordinator)

	rootNode, err := controlPlane.FetchMetadata(ctx, f.bucketName, name)
	if err != nil {
		return nil, syscall.ENOENT
	}

	out.Mode = fuse.S_IFREG | 0644
	out.Size = uint64(rootNode.DataSize)
	
	// Create a new child Inode for this file
	child := &P2PFile{
		bucketName: f.bucketName,
		name:       name,
		metadataDB: f.metadataDB,
		zfsPool:    f.zfsPool,
		netClient:  f.netClient,
	}
	
	return f.NewInode(ctx, child, fs.StableAttr{Mode: fuse.S_IFREG}), fs.OK
}

// Create creates a new file
func (f *P2PFileSystem) Create(ctx context.Context, name string, flags uint32, mode uint32, out *fuse.EntryOut) (node *fs.Inode, fh fs.FileHandle, fuseFlags uint32, errno syscall.Errno) {
	f.mu.Lock()
	defer f.mu.Unlock()

	// Initial empty file metadata via ControlPlane (empty root node)
	coordinator := consistency.NewDBCoordinator(f.metadataDB)
	controlPlane := plane.NewDBControlPlane(coordinator)
	
	emptyRoot := object.NewDAGNode("empty", nil, 0)
	if err := controlPlane.PublishMetadata(ctx, f.bucketName, name, emptyRoot); err != nil {
		return nil, nil, 0, syscall.EIO
	}

	out.Mode = fuse.S_IFREG | mode
	out.Size = 0

	child := &P2PFile{
		bucketName: f.bucketName,
		name:       name,
		metadataDB: f.metadataDB,
		zfsPool:    f.zfsPool,
		netClient:  f.netClient,
	}

	return f.NewInode(ctx, child, fs.StableAttr{Mode: fuse.S_IFREG}), child, 0, fs.OK
}

// -----------------------------------------------------------------------------
// P2PFile represents a file node in our FUSE filesystem
// -----------------------------------------------------------------------------

type P2PFile struct {
	fs.Inode
	bucketName string
	name       string
	metadataDB *db.MetadataDB
	zfsPool    string
	netClient  plane.NetworkClient

	mu      sync.Mutex
	dataBuf []byte
	loaded  bool
	dirty   bool
}

var _ = (fs.NodeReader)((*P2PFile)(nil))
var _ = (fs.NodeWriter)((*P2PFile)(nil))
var _ = (fs.NodeGetattrer)((*P2PFile)(nil))

func (f *P2PFile) Getattr(ctx context.Context, fh fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	coordinator := consistency.NewDBCoordinator(f.metadataDB)
	controlPlane := plane.NewDBControlPlane(coordinator)

	rootNode, err := controlPlane.FetchMetadata(ctx, f.bucketName, f.name)
	if err != nil {
		return syscall.ENOENT
	}

	out.Mode = fuse.S_IFREG | 0644
	out.Size = uint64(rootNode.DataSize)
	return fs.OK
}

func (f *P2PFile) load(ctx context.Context) error {
	if f.loaded {
		return nil
	}
	f.loaded = true

	localBackend := storage.NewZFSLocalBackend(f.zfsPool)
	dataPlane := plane.NewP2PDataPlane(localBackend, f.netClient)
	coordinator := consistency.NewDBCoordinator(f.metadataDB)
	controlPlane := plane.NewDBControlPlane(coordinator)
	blockStore := object.NewDataPlaneBlockStore(dataPlane, controlPlane)

	rootNode, err := controlPlane.FetchMetadata(ctx, f.bucketName, f.name)
	if err != nil {
		return fmt.Errorf("failed to fetch metadata: %w", err)
	}

	dagReader, err := object.NewDAGReader(ctx, rootNode, blockStore)
	if err != nil {
		return fmt.Errorf("failed to create DAG reader: %w", err)
	}
	defer dagReader.Close()

	data, err := io.ReadAll(dagReader)
	if err != nil {
		return fmt.Errorf("failed to read data: %w", err)
	}
	f.dataBuf = data
	return nil
}

// Read handles reading from the file
func (f *P2PFile) Read(ctx context.Context, fh fs.FileHandle, dest []byte, off int64) (fuse.ReadResult, syscall.Errno) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.load(ctx); err != nil {
		return nil, syscall.EIO
	}

	if off >= int64(len(f.dataBuf)) {
		return fuse.ReadResultData(nil), fs.OK
	}

	end := int(off) + len(dest)
	if end > len(f.dataBuf) {
		end = len(f.dataBuf)
	}

	return fuse.ReadResultData(f.dataBuf[off:end]), fs.OK
}

// Write handles writing to the file
func (f *P2PFile) Write(ctx context.Context, fh fs.FileHandle, data []byte, off int64) (uint32, syscall.Errno) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.load(ctx); err != nil {
		return 0, syscall.EIO
	}
	f.dirty = true

	end := int(off) + len(data)
	if end > len(f.dataBuf) {
		newBuf := make([]byte, end)
		copy(newBuf, f.dataBuf)
		f.dataBuf = newBuf
	}
	copy(f.dataBuf[off:], data)

	// Update metadata size immediately
	metaKey := fmt.Sprintf("bucket:%s:file:%s:meta", f.bucketName, f.name)
	var meta FileMeta
	if metaBytes, err := f.metadataDB.Get(ctx, metaKey); err == nil {
		json.Unmarshal(metaBytes, &meta)
	}
	meta.Name = f.name
	meta.Size = uint64(len(f.dataBuf))
	meta.Mtime = time.Now()
	if newMetaBytes, err := json.Marshal(meta); err == nil {
		_ = f.metadataDB.Put(ctx, metaKey, newMetaBytes)
	}

	return uint32(len(data)), fs.OK
}

var _ = (fs.NodeFlusher)((*P2PFile)(nil))

func (f *P2PFile) Flush(ctx context.Context, fh fs.FileHandle) syscall.Errno {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.dirty {
		return fs.OK
	}

	localBackend := storage.NewZFSLocalBackend(f.zfsPool)
	dataPlane := plane.NewP2PDataPlane(localBackend, f.netClient)
	dagBuilder := object.NewStreamDAGBuilder(dataPlane)
	
	coordinator := consistency.NewDBCoordinator(f.metadataDB)
	controlPlane := plane.NewDBControlPlane(coordinator)

	rootNode, err := dagBuilder.BuildFromStream(ctx, bytes.NewReader(f.dataBuf))
	if err != nil {
		return syscall.EIO
	}

	err = controlPlane.PublishMetadata(ctx, f.bucketName, f.name, rootNode)
	if err != nil {
		return syscall.EIO
	}

	f.dirty = false
	return fs.OK
}

// Mount mounts the filesystem at the given path
func Mount(bucketName string, mountPoint string, mdb *db.MetadataDB, zfsPool string, netClient plane.NetworkClient) (*fuse.Server, error) {
	root := NewP2PFileSystem(bucketName, mdb, zfsPool, netClient)
	
	opts := &fs.Options{}
	opts.Debug = false

	server, err := fs.Mount(mountPoint, root, opts)
	if err != nil {
		return nil, err
	}

	return server, nil
}
