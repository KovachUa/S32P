package plane

import (
	"context"
	
	"s32p/internal/core/object"
)

// ControlPlane керує логічною структурою файлів (Merkle DAG) у Gossip-БД.
// Цей рівень працює строго синхронно і використовує Coordinator для
// гарантії Strong Read-After-Write Consistency.
type ControlPlane interface {
	// PublishMetadata бере зібране дерево (Root CID) і синхронно фіксує його
	// в кластері. Виконується лише після того, як Data Plane успішно
	// зберіг усі фізичні байти на локальному диску.
	PublishMetadata(ctx context.Context, bucketID, objectKey string, rootNode *object.DAGNode) error

	// FetchMetadata синхронно дістає актуальні метадані об'єкта (Root CID),
	// гарантуючи, що клієнт не отримає Stale Data.
	FetchMetadata(ctx context.Context, bucketID, objectKey string) (*object.DAGNode, error)
}
