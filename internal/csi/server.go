package csi

import (
	"log"
	"net"
	"os"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc"
	"s32p/internal/db"
)

// Server encapsulates the gRPC server and CSI services
type Server struct {
	identityServer   *IdentityServer
	controllerServer *ControllerServer
	nodeServer       *NodeServer
	
	grpcServer *grpc.Server
}

// NewServer initializes the CSI gRPC Server
func NewServer(database *db.MetadataDB, nodeID string, p2pSocketPath string) (*Server, error) {
	p2pClient, err := NewP2PAgentClient(p2pSocketPath)
	if err != nil {
		return nil, err
	}

	return &Server{
		identityServer:   NewIdentityServer(database),
		controllerServer: NewControllerServer(NewP2PStorageManager(database)),
		nodeServer:       NewNodeServer(nodeID, p2pClient),
	}, nil
}

// Start listens on the specified Unix Domain Socket (UDS) or TCP port
func (s *Server) Start(endpoint string) error {
	// If it's a unix socket, ensure we remove the old file
	if len(endpoint) > 7 && endpoint[:7] == "unix://" {
		os.Remove(endpoint[7:])
		endpoint = endpoint[7:]
	}

	listener, err := net.Listen("unix", endpoint)
	if err != nil {
		return err
	}

	opts := []grpc.ServerOption{}
	s.grpcServer = grpc.NewServer(opts...)

	csi.RegisterIdentityServer(s.grpcServer, s.identityServer)
	csi.RegisterControllerServer(s.grpcServer, s.controllerServer)
	csi.RegisterNodeServer(s.grpcServer, s.nodeServer)

	log.Printf("CSI Server started, listening on: %s", endpoint)
	
	return s.grpcServer.Serve(listener)
}

// Stop gracefully stops the server
func (s *Server) Stop() {
	if s.grpcServer != nil {
		s.grpcServer.GracefulStop()
	}
	if s.nodeServer != nil && s.nodeServer.p2pClient != nil {
		s.nodeServer.p2pClient.Close()
	}
}
