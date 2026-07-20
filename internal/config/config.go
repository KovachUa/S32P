package config

import (
	"os"
)

// Config holds the application configuration
type Config struct {
	BootstrapToken string
	ListenAddr     string
	Port           string
	ZFSPool        string
	ZFSCapacityMax int // Maximum allowed capacity in percent (e.g., 90)
}

// Load loads the configuration from environment variables or defaults
func Load() *Config {
	token := os.Getenv("S32P_BOOTSTRAP_TOKEN")
	if token == "" {
		token = "default-cluster-token"
	}

	port := os.Getenv("S32P_PORT")
	if port == "" {
		port = "4001"
	}

	listenAddr := os.Getenv("S32P_LISTEN_ADDR")
	if listenAddr == "" {
		listenAddr = "0.0.0.0"
	}

	zfsPool := os.Getenv("S32P_ZFS_POOL")
	if zfsPool == "" {
		zfsPool = "tank/s32p" // Default base dataset/pool
	}

	return &Config{
		BootstrapToken: token,
		ListenAddr:     listenAddr,
		Port:           port,
		ZFSPool:        zfsPool,
		ZFSCapacityMax: 90, // We could parse S32P_ZFS_CAPACITY_MAX, hardcoding 90 for now
	}
}
