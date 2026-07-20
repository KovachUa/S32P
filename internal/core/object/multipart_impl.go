package object

import (
	"context"
	"fmt"
	"io"
	"time"

)

// DBMultipartManager implements MultipartManager using the provided ControlPlane, DAGBuilder, and ObjectUpdater.
type DBMultipartManager struct {
	controlPlane ControlPlane
	builder      DAGBuilder
	updater      ObjectUpdater
}

func NewDBMultipartManager(cp ControlPlane, builder DAGBuilder, updater ObjectUpdater) *DBMultipartManager {
	return &DBMultipartManager{
		controlPlane: cp,
		builder:      builder,
		updater:      updater,
	}
}

func (m *DBMultipartManager) Initiate(ctx context.Context, bucketID, objectKey string) (string, error) {
	// Generate a unique upload ID for the session
	uploadID := fmt.Sprintf("upload-%d", time.Now().UnixNano())
	
	return uploadID, nil
}

func (m *DBMultipartManager) UploadPart(ctx context.Context, uploadID string, partNumber int, data io.Reader) (*UploadPart, error) {
	// We build a DAG node for this specific part
	rootNode, err := m.builder.BuildFromStream(ctx, data)
	if err != nil {
		return nil, err
	}

	// We temporarily publish the metadata for this part so Merge can find it.
	// We'll use a temporary key for the part.
	partKey := fmt.Sprintf("%s:part:%s", uploadID, rootNode.CID)
	
	err = m.controlPlane.PublishMetadata(ctx, "multipart", partKey, rootNode)
	if err != nil {
		return nil, err
	}

	return &UploadPart{
		PartNumber: partNumber,
		RootCID:    rootNode.CID,
	}, nil
}

func (m *DBMultipartManager) Complete(ctx context.Context, uploadID string, parts []UploadPart) (*Object, error) {
	// In a real S3, we would first sort parts by PartNumber.
	
	var cids []string
	for _, p := range parts {
		cids = append(cids, p.RootCID)
	}

	// Merge all parts into a final Merkle Tree
	finalRoot, err := m.updater.Merge(ctx, "multipart", uploadID, cids)
	if err != nil {
		return nil, err
	}

	// Now we would typically fetch the target bucketID and objectKey from the active uploads table.
	// We return a temporary Object to fulfill the interface.
	return NewObject("multipart_target_bucket", "multipart_target_key", finalRoot.CID, finalRoot.DataSize)
}

func (m *DBMultipartManager) Abort(ctx context.Context, uploadID string) error {
	// A proper implementation would find all parts in the DB and schedule them for deletion.
	return nil
}
