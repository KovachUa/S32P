package p2p

import (
	"fmt"
	"log"
	"net"
	"net/rpc"
	"os"
	"sync"
	
	"github.com/hanwen/go-fuse/v2/fuse"
	s32pfuse "s32p/internal/fuse"
	"s32p/internal/db"
	"s32p/internal/core/plane"
)

// MountArgs holds arguments for RPC calls
type MountArgs struct {
	BucketName string
	MountPath  string
}

// MountReply holds the reply
type MountReply struct {
	Success bool
	Error   string
}

// AgentRPC exposes UDS methods to the CSI driver
type AgentRPC struct {
	metadataDB *db.MetadataDB
	zfsPool    string
	// active mounts: mountPath -> fuse.Server
	mounts map[string]*fuse.Server
	mu     sync.Mutex
	netClient plane.NetworkClient
}

// MountVolume starts a FUSE mount at the given path
func (a *AgentRPC) MountVolume(args *MountArgs, reply *MountReply) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if _, exists := a.mounts[args.MountPath]; exists {
		reply.Success = true // Already mounted
		return nil
	}

	server, err := s32pfuse.Mount(args.BucketName, args.MountPath, a.metadataDB, a.zfsPool, a.netClient)
	if err != nil {
		reply.Success = false
		reply.Error = fmt.Sprintf("Failed to mount FUSE: %v", err)
		return nil
	}

	go server.Serve() // Start FUSE server in background
	
	a.mounts[args.MountPath] = server
	reply.Success = true
	log.Printf("FUSE mounted bucket %s at %s", args.BucketName, args.MountPath)
	return nil
}

// UnmountVolume stops the FUSE mount
func (a *AgentRPC) UnmountVolume(args *MountArgs, reply *MountReply) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	server, exists := a.mounts[args.MountPath]
	if !exists {
		reply.Success = true // Already unmounted
		return nil
	}

	err := server.Unmount()
	if err != nil {
		reply.Success = false
		reply.Error = fmt.Sprintf("Failed to unmount FUSE: %v", err)
		return nil
	}

	delete(a.mounts, args.MountPath)
	reply.Success = true
	log.Printf("FUSE unmounted from %s", args.MountPath)
	return nil
}

// StartAgentServer starts the RPC server
func StartAgentServer(socketPath string, mdb *db.MetadataDB, zfsPool string, netClient plane.NetworkClient) error {
	os.Remove(socketPath)

	agent := &AgentRPC{
		metadataDB: mdb,
		zfsPool:    zfsPool,
		mounts:     make(map[string]*fuse.Server),
		netClient:  netClient,
	}
	
	// Create a new RPC server to avoid registering globally on DefaultServer
	server := rpc.NewServer()
	err := server.Register(agent)
	if err != nil {
		return err
	}

	if err := os.RemoveAll(socketPath); err != nil {
		return err
	}

	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		return err
	}
	
	log.Printf("P2P Agent RPC server listening on %s", socketPath)
	go server.Accept(listener)
	
	return nil
}
