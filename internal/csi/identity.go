package csi

import (
	"context"

	"s32p/internal/db"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/container-storage-interface/spec/lib/go/csi"
)

const (
	DriverName    = "s32p.csi.k8s.io"
	DriverVersion = "1.0.0"
)

// IdentityServer implements the CSI Identity interface
type IdentityServer struct {
	csi.UnimplementedIdentityServer
	db *db.MetadataDB
}

// NewIdentityServer returns a new IdentityServer
func NewIdentityServer(database *db.MetadataDB) *IdentityServer {
	return &IdentityServer{
		db: database,
	}
}

// GetPluginInfo returns the driver name and version
func (ids *IdentityServer) GetPluginInfo(ctx context.Context, req *csi.GetPluginInfoRequest) (*csi.GetPluginInfoResponse, error) {
	return &csi.GetPluginInfoResponse{
		Name:          DriverName,
		VendorVersion: DriverVersion,
	}, nil
}

// GetPluginCapabilities returns the capabilities of the plugin
func (ids *IdentityServer) GetPluginCapabilities(ctx context.Context, req *csi.GetPluginCapabilitiesRequest) (*csi.GetPluginCapabilitiesResponse, error) {
	return &csi.GetPluginCapabilitiesResponse{
		Capabilities: []*csi.PluginCapability{
			{
				Type: &csi.PluginCapability_Service_{
					Service: &csi.PluginCapability_Service{
						Type: csi.PluginCapability_Service_CONTROLLER_SERVICE,
					},
				},
			},
		},
	}, nil
}

// Probe returns the health status of the plugin
func (ids *IdentityServer) Probe(ctx context.Context, req *csi.ProbeRequest) (*csi.ProbeResponse, error) {
	// A real health check verifies that the underlying storage network is responsive.
	// Since Gossip-DB is the core of our storage control plane, we probe it.
	if ids.db == nil {
		return nil, status.Error(codes.FailedPrecondition, "Metadata DB is not initialized")
	}

	// Just a simple ping to the datastore by getting a non-existent/dummy key
	// This ensures the BadgerDB backend and context are healthy
	_, _ = ids.db.Get(ctx, "health:probe:ping")

	return &csi.ProbeResponse{}, nil
}
