package csi

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// NodeServer implements the CSI Node interface
type NodeServer struct {
	csi.UnimplementedNodeServer
	nodeID    string
	p2pClient P2PAgentClient
}

// NewNodeServer creates a new NodeServer
func NewNodeServer(nodeID string, p2pClient P2PAgentClient) *NodeServer {
	return &NodeServer{
		nodeID:    nodeID,
		p2pClient: p2pClient,
	}
}

// NodeGetInfo returns info about the node
func (ns *NodeServer) NodeGetInfo(ctx context.Context, req *csi.NodeGetInfoRequest) (*csi.NodeGetInfoResponse, error) {
	return &csi.NodeGetInfoResponse{
		NodeId: ns.nodeID,
	}, nil
}

// NodeGetCapabilities returns the supported capabilities of the node server
func (ns *NodeServer) NodeGetCapabilities(ctx context.Context, req *csi.NodeGetCapabilitiesRequest) (*csi.NodeGetCapabilitiesResponse, error) {
	return &csi.NodeGetCapabilitiesResponse{
		Capabilities: []*csi.NodeServiceCapability{
			{
				Type: &csi.NodeServiceCapability_Rpc{
					Rpc: &csi.NodeServiceCapability_RPC{
						Type: csi.NodeServiceCapability_RPC_STAGE_UNSTAGE_VOLUME,
					},
				},
			},
		},
	}, nil
}

// NodePublishVolume will handle the actual mount
func (ns *NodeServer) NodePublishVolume(ctx context.Context, req *csi.NodePublishVolumeRequest) (*csi.NodePublishVolumeResponse, error) {
	if req.GetVolumeId() == "" {
		return nil, status.Error(codes.InvalidArgument, "Volume ID cannot be empty")
	}
	if req.GetTargetPath() == "" {
		return nil, status.Error(codes.InvalidArgument, "Target Path cannot be empty")
	}
	if req.GetVolumeCapability() == nil {
		return nil, status.Error(codes.InvalidArgument, "Volume Capability cannot be empty")
	}

	volID := req.GetVolumeId()
	targetPath := req.GetTargetPath()

	// 1. Define internal staging directory for FUSE mount
	stagingPath := filepath.Join("/var/lib/s32p/mounts", volID)
	if err := os.MkdirAll(stagingPath, 0750); err != nil {
		return nil, status.Errorf(codes.Internal, "Failed to create staging path: %v", err)
	}
	if err := os.MkdirAll(targetPath, 0750); err != nil {
		return nil, status.Errorf(codes.Internal, "Failed to create target path: %v", err)
	}

	// 2. Idempotency check: see if already bind-mounted
	out, _ := exec.Command("findmnt", "-n", targetPath).Output()
	if strings.Contains(string(out), stagingPath) {
		return &csi.NodePublishVolumeResponse{}, nil
	}

	// 3. Delegate the FUSE mounting to the local P2P agent daemon (at staging path)
	err := ns.p2pClient.MountVolume(ctx, volID, stagingPath)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "Failed to mount FUSE via P2P agent: %v", err)
	}

	// 4. Bind mount the staging path into the container's TargetPath
	mountCmd := exec.Command("mount", "--bind", stagingPath, targetPath)
	if output, err := mountCmd.CombinedOutput(); err != nil {
		// Attempt to unmount from agent to avoid dangling FUSE process
		ns.p2pClient.UnmountVolume(context.Background(), volID, stagingPath)
		return nil, status.Errorf(codes.Internal, "Bind mount failed: %v, output: %s", err, string(output))
	}

	return &csi.NodePublishVolumeResponse{}, nil
}

// NodeUnpublishVolume will handle the actual unmount
func (ns *NodeServer) NodeUnpublishVolume(ctx context.Context, req *csi.NodeUnpublishVolumeRequest) (*csi.NodeUnpublishVolumeResponse, error) {
	if req.GetVolumeId() == "" {
		return nil, status.Error(codes.InvalidArgument, "Volume ID cannot be empty")
	}
	if req.GetTargetPath() == "" {
		return nil, status.Error(codes.InvalidArgument, "Target Path cannot be empty")
	}

	volID := req.GetVolumeId()
	targetPath := req.GetTargetPath()
	stagingPath := filepath.Join("/var/lib/s32p/mounts", volID)

	// 1. Unmount the bind mount first
	exec.Command("umount", targetPath).Run() // Ignore errors if already unmounted

	// 2. Delegate unmounting FUSE to the P2P agent daemon
	err := ns.p2pClient.UnmountVolume(ctx, volID, stagingPath)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "Failed to unmount FUSE via P2P agent: %v", err)
	}

	return &csi.NodeUnpublishVolumeResponse{}, nil
}
