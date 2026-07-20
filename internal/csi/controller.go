package csi

import (
	"context"
	"errors"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ControllerServer implements the CSI Controller interface
type ControllerServer struct {
	csi.UnimplementedControllerServer
	manager StorageManager
}

// NewControllerServer creates a new ControllerServer
func NewControllerServer(manager StorageManager) *ControllerServer {
	return &ControllerServer{
		manager: manager,
	}
}

// CreateVolume registers a new logical bucket in our P2P network
// O(1) instantaneous operation, no physical formatting required
func (cs *ControllerServer) CreateVolume(ctx context.Context, req *csi.CreateVolumeRequest) (*csi.CreateVolumeResponse, error) {
	if req.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "Volume Name cannot be empty")
	}
	if req.GetVolumeCapabilities() == nil || len(req.GetVolumeCapabilities()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Volume Capabilities cannot be empty")
	}

	volName := req.GetName()
	
	// Extract parameters from StorageClass (e.g. acl=public-read)
	acl := "private" // default
	params := req.GetParameters()
	if val, ok := params["acl"]; ok {
		acl = val
	}

	// Create the bucket logical entry in the Gossip Database
	err := cs.manager.CreateBucket(ctx, volName, acl)
	if err != nil {
		if errors.Is(err, ErrBucketExists) {
			return nil, status.Errorf(codes.AlreadyExists, "Volume %s already exists", volName)
		}
		return nil, status.Errorf(codes.Internal, "Failed to register volume in P2P metadata DB: %v", err)
	}

	return &csi.CreateVolumeResponse{
		Volume: &csi.Volume{
			VolumeId:      volName,
			CapacityBytes: req.GetCapacityRange().GetRequiredBytes(),
			VolumeContext: req.GetParameters(),
		},
	}, nil
}

// DeleteVolume removes the logical bucket registration
func (cs *ControllerServer) DeleteVolume(ctx context.Context, req *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
	if req.GetVolumeId() == "" {
		return nil, status.Error(codes.InvalidArgument, "Volume ID cannot be empty")
	}

	volName := req.GetVolumeId()
	
	// Tombstone the bucket metadata
	err := cs.manager.DeleteBucket(ctx, volName)
	if err != nil {
		if errors.Is(err, ErrBucketNotFound) {
			// Per CSI spec, DeleteVolume should be idempotent and return OK if not found
			return &csi.DeleteVolumeResponse{}, nil
		}
		return nil, status.Errorf(codes.Internal, "Failed to delete volume in P2P metadata DB: %v", err)
	}

	return &csi.DeleteVolumeResponse{}, nil
}

// ControllerPublishVolume is a No-Op because P2P volumes are globally available
func (cs *ControllerServer) ControllerPublishVolume(ctx context.Context, req *csi.ControllerPublishVolumeRequest) (*csi.ControllerPublishVolumeResponse, error) {
	if req.GetVolumeId() == "" {
		return nil, status.Error(codes.InvalidArgument, "Volume ID cannot be empty")
	}
	if req.GetNodeId() == "" {
		return nil, status.Error(codes.InvalidArgument, "Node ID cannot be empty")
	}

	// Our volumes are intrinsically attached everywhere at all times.
	return &csi.ControllerPublishVolumeResponse{
		PublishContext: map[string]string{},
	}, nil
}

// ControllerUnpublishVolume is a No-Op
func (cs *ControllerServer) ControllerUnpublishVolume(ctx context.Context, req *csi.ControllerUnpublishVolumeRequest) (*csi.ControllerUnpublishVolumeResponse, error) {
	if req.GetVolumeId() == "" {
		return nil, status.Error(codes.InvalidArgument, "Volume ID cannot be empty")
	}
	
	return &csi.ControllerUnpublishVolumeResponse{}, nil
}

// CreateSnapshot creates a lightweight O(1) snapshot of the volume
func (cs *ControllerServer) CreateSnapshot(ctx context.Context, req *csi.CreateSnapshotRequest) (*csi.CreateSnapshotResponse, error) {
	if req.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "Snapshot Name cannot be empty")
	}
	if req.GetSourceVolumeId() == "" {
		return nil, status.Error(codes.InvalidArgument, "Source Volume ID cannot be empty")
	}

	snapName := req.GetName()
	volId := req.GetSourceVolumeId()

	err := cs.manager.CreateSnapshot(ctx, snapName, volId)
	if err != nil {
		if errors.Is(err, ErrBucketNotFound) {
			return nil, status.Errorf(codes.NotFound, "Source volume %s not found", volId)
		}
		return nil, status.Errorf(codes.Internal, "Failed to create snapshot: %v", err)
	}

	return &csi.CreateSnapshotResponse{
		Snapshot: &csi.Snapshot{
			SnapshotId:     snapName,
			SourceVolumeId: volId,
			CreationTime:   timestamppb.Now(),
			ReadyToUse:     true, // O(1) snapshot is ready instantly
		},
	}, nil
}

// DeleteSnapshot deletes the snapshot marker
func (cs *ControllerServer) DeleteSnapshot(ctx context.Context, req *csi.DeleteSnapshotRequest) (*csi.DeleteSnapshotResponse, error) {
	if req.GetSnapshotId() == "" {
		return nil, status.Error(codes.InvalidArgument, "Snapshot ID cannot be empty")
	}

	err := cs.manager.DeleteSnapshot(ctx, req.GetSnapshotId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "Failed to delete snapshot: %v", err)
	}

	return &csi.DeleteSnapshotResponse{}, nil
}

// ControllerGetCapabilities returns the capabilities of the controller
func (cs *ControllerServer) ControllerGetCapabilities(ctx context.Context, req *csi.ControllerGetCapabilitiesRequest) (*csi.ControllerGetCapabilitiesResponse, error) {
	return &csi.ControllerGetCapabilitiesResponse{
		Capabilities: []*csi.ControllerServiceCapability{
			{
				Type: &csi.ControllerServiceCapability_Rpc{
					Rpc: &csi.ControllerServiceCapability_RPC{
						Type: csi.ControllerServiceCapability_RPC_CREATE_DELETE_VOLUME,
					},
				},
			},
			{
				Type: &csi.ControllerServiceCapability_Rpc{
					Rpc: &csi.ControllerServiceCapability_RPC{
						Type: csi.ControllerServiceCapability_RPC_PUBLISH_UNPUBLISH_VOLUME,
					},
				},
			},
			{
				Type: &csi.ControllerServiceCapability_Rpc{
					Rpc: &csi.ControllerServiceCapability_RPC{
						Type: csi.ControllerServiceCapability_RPC_CREATE_DELETE_SNAPSHOT,
					},
				},
			},
		},
	}, nil
}
