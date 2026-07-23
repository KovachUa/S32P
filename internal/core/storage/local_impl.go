package storage

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ZFSLocalBackend implements LocalBackend using the local filesystem (ZFS dataset).
type ZFSLocalBackend struct {
	datasetPath string
}

func NewZFSLocalBackend(zfsPool string) *ZFSLocalBackend {
	path := filepath.Join("/", zfsPool, "chunks")
	os.MkdirAll(path, 0755)
	return &ZFSLocalBackend{
		datasetPath: path,
	}
}

func (b *ZFSLocalBackend) Write(ctx context.Context, cid string, data []byte) error {
	filePath := filepath.Join(b.datasetPath, cid)
	
	f, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
	if err != nil {
		if os.IsExist(err) {
			// Chunk already exists, deduplication successful
			return nil
		}
		return err
	}

	if _, writeErr := f.Write(data); writeErr != nil {
		f.Close()
		os.Remove(filePath)
		return writeErr
	}
	return f.Close()
}

func (b *ZFSLocalBackend) Read(ctx context.Context, cid string) ([]byte, error) {
	filePath := filepath.Join(b.datasetPath, cid)
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrChunkNotFound
		}
		// In a real ZFS setup, if a file is corrupted, reading it returns an I/O error (EIO)
		if strings.Contains(err.Error(), "input/output error") {
			return nil, ErrDataCorrupted
		}
		return nil, err
	}
	return data, nil
}

func (b *ZFSLocalBackend) CheckHealth(ctx context.Context) error {
	// zpool status -x
	cmd := exec.CommandContext(ctx, "zpool", "status", "-x")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return err
	}
	if !strings.Contains(string(out), "pool is healthy") && !strings.Contains(string(out), "all pools are healthy") {
		return ErrZFSHealthBad
	}
	return nil
}
