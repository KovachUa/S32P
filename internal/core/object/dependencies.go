package object

import "context"

// DataPlane defines the dependency interface for chunk operations,
// preventing a circular dependency with the actual plane package.
type DataPlane interface {
	PutChunk(ctx context.Context, cid string, data []byte) error
	GetChunk(ctx context.Context, cid string) ([]byte, error)
}

// ControlPlane defines the dependency interface for metadata operations.
type ControlPlane interface {
	PublishMetadata(ctx context.Context, bucketID, objectKey string, rootNode *DAGNode) error
	FetchMetadata(ctx context.Context, bucketID, objectKey string) (*DAGNode, error)
}
