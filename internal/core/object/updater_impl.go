package object

import (
	"context"
	"encoding/hex"
	"errors"
	"io"

	"lukechampine.com/blake3"

)

// DBObjectUpdater implements ObjectUpdater.
type DBObjectUpdater struct {
	controlPlane ControlPlane
}

func NewDBObjectUpdater(cp ControlPlane) *DBObjectUpdater {
	return &DBObjectUpdater{
		controlPlane: cp,
	}
}

func (u *DBObjectUpdater) Patch(ctx context.Context, originalRootCID string, offset int64, newData io.Reader) (*DAGNode, error) {
	// A full implementation would find the exact chunk bounds, 
	// split the new stream, and substitute links in the Merkle Tree.
	return nil, errors.New("Patch is not implemented in this prototype")
}

func (u *DBObjectUpdater) Merge(ctx context.Context, bucketID string, objectKey string, rootCIDs []string) (*DAGNode, error) {
	var combinedLinks []string
	var totalSize int64

	// Read each part's DAGNode to extract its underlying links
	for _, cid := range rootCIDs {
		// In a real system we fetch the DAGNode directly from DB by CID.
		// For now we assume ControlPlane can fetch it by key, or we just
		// fetch from a global map. Wait, our FetchMetadata expects bucketID and objectKey.
		// S3 multipart parts are typically saved as separate temporary objects.
		// We'll fetch them using a generic temporary key pattern.
		partKey := objectKey + ":part:" + cid
		node, err := u.controlPlane.FetchMetadata(ctx, bucketID, partKey)
		if err != nil {
			return nil, err
		}
		
		combinedLinks = append(combinedLinks, node.Links...)
		totalSize += node.DataSize
	}

	// Calculate new root CID for the combined links
	rootHashInput := ""
	for _, l := range combinedLinks {
		rootHashInput += l
	}
	rootHashBytes := blake3.Sum256([]byte(rootHashInput))
	newRootCID := hex.EncodeToString(rootHashBytes[:])

	return NewDAGNode(newRootCID, combinedLinks, totalSize), nil
}
