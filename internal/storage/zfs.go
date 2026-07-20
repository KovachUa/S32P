package storage

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"s32p/internal/config"
)

// ZFSManager handles all local ZFS operations
type ZFSManager struct {
	Cfg *config.Config
}

// NewZFSManager creates a new instance of ZFSManager
func NewZFSManager(cfg *config.Config) *ZFSManager {
	return &ZFSManager{
		Cfg: cfg,
	}
}

// CreateBucket creates a new ZFS dataset for the given bucket
func (z *ZFSManager) CreateBucket(bucket string) error {
	datasetPath := fmt.Sprintf("%s/%s", z.Cfg.ZFSPool, bucket)
	
	// Check if dataset already exists
	cmdCheck := exec.Command("zfs", "list", datasetPath)
	if err := cmdCheck.Run(); err == nil {
		// Dataset exists, nothing to do
		return nil
	}

	// Create dataset
	cmdCreate := exec.Command("zfs", "create", "-p", datasetPath)
	out, err := cmdCreate.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to create zfs dataset %s: %v, output: %s", datasetPath, err, string(out))
	}
	
	log.Printf("ZFS: Created bucket volume %s\n", datasetPath)
	return nil
}

// CheckCapacity checks the capacity of the base ZFS pool
// Returns the capacity percentage (e.g. 85 for 85%) and an error if it exceeds the limit
func (z *ZFSManager) CheckCapacity() (int, error) {
	// zpool list -H -p -o capacity tank -> returns "85"
	// if we use a dataset path, we might need to extract the pool name first
	poolName := strings.Split(z.Cfg.ZFSPool, "/")[0]
	
	cmd := exec.Command("zpool", "list", "-H", "-o", "capacity", poolName)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("failed to check zpool capacity: %v, output: %s", err, string(out))
	}
	
	// Trim whitespace and the '%' sign if present
	capStr := strings.TrimSpace(string(out))
	capStr = strings.TrimSuffix(capStr, "%")
	
	capacity, err := strconv.Atoi(capStr)
	if err != nil {
		return 0, fmt.Errorf("failed to parse capacity %q: %v", capStr, err)
	}
	
	if capacity >= z.Cfg.ZFSCapacityMax {
		return capacity, fmt.Errorf("CRITICAL: ZFS pool capacity is at %d%% (limit is %d%%). Entering Read-Only mode", capacity, z.Cfg.ZFSCapacityMax)
	}
	
	return capacity, nil
}

// StartSnapshotWorker runs a background goroutine to take daily snapshots and prune old ones
func (z *ZFSManager) StartSnapshotWorker(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()

		// Run once immediately
		z.rotateSnapshots()

		for {
			select {
			case <-ctx.Done():
				log.Println("ZFS Snapshot worker shutting down")
				return
			case <-ticker.C:
				z.rotateSnapshots()
			}
		}
	}()
}

// rotateSnapshots creates a new snapshot and deletes those older than 3 days
func (z *ZFSManager) rotateSnapshots() {
	now := time.Now()
	dateStr := now.Format("2006-01-02")
	
	// Create snapshot for the entire base dataset (recursive)
	// zfs snapshot -r tank/s32p@2023-10-25
	snapName := fmt.Sprintf("%s@snap-%s", z.Cfg.ZFSPool, dateStr)
	log.Printf("ZFS: Creating daily snapshot %s...\n", snapName)
	
	cmdSnap := exec.Command("zfs", "snapshot", "-r", snapName)
	if err := cmdSnap.Run(); err != nil {
		log.Printf("ZFS Error: Failed to create snapshot %s: %v\n", snapName, err)
	}
	
	// List and destroy old snapshots
	cmdList := exec.Command("zfs", "list", "-t", "snapshot", "-o", "name", "-H", "-r", z.Cfg.ZFSPool)
	out, err := cmdList.Output()
	if err != nil {
		log.Printf("ZFS Error: Failed to list snapshots: %v\n", err)
		return
	}
	
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		// Expected format: tank/s32p@snap-YYYY-MM-DD
		parts := strings.Split(line, "@snap-")
		if len(parts) != 2 {
			continue // Not our snapshot
		}
		
		snapDate, err := time.Parse("2006-01-02", parts[1])
		if err != nil {
			continue
		}
		
		// If older than 3 days
		if now.Sub(snapDate) > 3*24*time.Hour {
			log.Printf("ZFS: Destroying old snapshot %s\n", line)
			cmdDestroy := exec.Command("zfs", "destroy", "-r", line)
			if err := cmdDestroy.Run(); err != nil {
				log.Printf("ZFS Error: Failed to destroy snapshot %s: %v\n", line, err)
			}
		}
	}
}
