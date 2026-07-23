package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"s32p/internal/config"
	"s32p/internal/csi"
	"s32p/internal/db"
	"s32p/internal/health"
	"s32p/internal/p2p"
	"s32p/internal/s3api"
)

func main() {
	var addUser = flag.String("add-user", "", "Add a new IAM user (requires -secret)")
	var secret = flag.String("secret", "", "Secret key for the new IAM user")
	flag.Parse()

	fmt.Println("Starting S32P Node...")

	// Load Configuration
	cfg := config.Load()
	fmt.Printf("Config loaded: Port=%s, Token=%s\n", cfg.Port, cfg.BootstrapToken)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Initialize P2P Node
	node, err := p2p.NewNode(ctx, cfg)
	if err != nil {
		log.Fatalf("Failed to initialize P2P node: %v", err)
	}
	defer node.Close()

	// Setup mDNS Discovery
	mdnsService, err := p2p.SetupDiscovery(node.Host, cfg.BootstrapToken)
	if err != nil {
		log.Fatalf("Failed to setup mDNS discovery: %v", err)
	}
	defer mdnsService.Close()

	// Setup Ping Protocol to verify connections
	p2p.SetupPing(node.Host)

	// Setup Chunk Transfer Protocol
	node.SetupChunkSync(cfg.ZFSPool)

	// Initialize CRDT Metadata Database
	dbPath := fmt.Sprintf("/var/lib/s32p/badger_%s", cfg.Port) // Unique path per node for local testing
	metadataDB, err := db.NewMetadataDB(ctx, node.Host, dbPath, cfg.BootstrapToken)
	if err != nil {
		log.Fatalf("Failed to initialize Metadata DB: %v", err)
	}
	defer metadataDB.Close()
	fmt.Println("CRDT Metadata DB initialized")

	if *addUser != "" {
		if *secret == "" {
			log.Fatalf("Must provide -secret when using -add-user")
		}
		key := fmt.Sprintf("iam:user:%s:secret", *addUser)
		if err := metadataDB.Put(ctx, key, []byte(*secret)); err != nil {
			log.Fatalf("Failed to add user: %v", err)
		}
		fmt.Printf("Successfully added user '%s' to IAM database.\n", *addUser)
		return // Exit after adding user
	}

	// Initialize Self-Healing processes
	rebuildQueue := make(chan string, 1000)
	
	healthMonitor := health.NewMonitor(node.Host, metadataDB)
	go healthMonitor.Start(ctx)
	
	scanner := health.NewScanner(metadataDB, cfg.ZFSPool, rebuildQueue)
	go scanner.Start(ctx)
	
	rebuilder := health.NewRebuilder(metadataDB, node.Host, cfg.ZFSPool, rebuildQueue)
	go rebuilder.Start(ctx)
	
	fmt.Println("Self-Healing daemons (Monitor, Scanner, Rebuilder) started")

	// Start P2P Agent UDS Server (for FUSE mounts)
	agentEndpoint := "/var/run/s32p-agent.sock"
	if err := p2p.StartAgentServer(agentEndpoint, metadataDB, cfg.ZFSPool, node); err != nil {
		log.Fatalf("Failed to start Agent RPC server: %v", err)
	}

	// Initialize Kubernetes CSI Server
	csiEndpoint := fmt.Sprintf("unix:///var/lib/s32p/csi-%s.sock", cfg.Port) // Unique socket for local testing
	csiServer, err := csi.NewServer(metadataDB, node.Host.ID().String(), "/var/run/s32p-agent.sock")
	if err != nil {
		log.Fatalf("Failed to initialize CSI server: %v", err)
	}
	go func() {
		if err := csiServer.Start(csiEndpoint); err != nil {
			log.Fatalf("Failed to start CSI server: %v", err)
		}
	}()
	defer csiServer.Stop()

	// Initialize S3 API Gateway HTTP Server
	s3port := "9000"
	if port := os.Getenv("S32P_S3_PORT"); port != "" {
		s3port = port
	}
	s3Gateway := s3api.NewS3Gateway(metadataDB, s3port, cfg.ZFSPool, node)
	go func() {
		if err := s3Gateway.Start(ctx); err != nil {
			log.Fatalf("Failed to start S3 API Gateway: %v", err)
		}
	}()

	// Wait for termination signal
	fmt.Println("S32P Node is running. Press Ctrl+C to exit.")
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	fmt.Println("\nShutting down S32P Node...")
	cancel() // trigger context cancellation
	time.Sleep(2 * time.Second) // wait for sub-processes to react
}

