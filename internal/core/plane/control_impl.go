package plane

import (
	"context"
	
	"s32p/internal/core/consistency"
	"s32p/internal/core/object"
)

// DBControlPlane implements ControlPlane using a consistency Coordinator.
type DBControlPlane struct {
	coordinator consistency.Coordinator
}

func NewDBControlPlane(coordinator consistency.Coordinator) *DBControlPlane {
	return &DBControlPlane{
		coordinator: coordinator,
	}
}

func (cp *DBControlPlane) PublishMetadata(ctx context.Context, bucketID, objectKey string, rootNode *object.DAGNode) error {
	// Construct the Object representation using the root CID of the DAG.
	obj, err := object.NewObject(bucketID, objectKey, rootNode.CID, rootNode.DataSize)
	if err != nil {
		return err
	}
	
	// Synchronously write through the coordinator
	return cp.coordinator.WriteMetadataSynchronously(ctx, bucketID, objectKey, obj)
}

func (cp *DBControlPlane) FetchMetadata(ctx context.Context, bucketID, objectKey string) (*object.DAGNode, error) {
	// Read the Object representation synchronously
	obj, err := cp.coordinator.ReadMetadataSynchronously(ctx, bucketID, objectKey)
	if err != nil {
		return nil, err
	}
	
	// Reconstruct a simple reference to the Root DAG Node.
	// We don't have the full tree yet, but we have the CID and total size.
	rootNode := object.NewDAGNode(obj.RootCID, nil, obj.TotalSize)
	return rootNode, nil
}
