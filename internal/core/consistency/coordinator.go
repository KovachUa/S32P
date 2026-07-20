package consistency

import (
	"context"
	
	"s32p/internal/core/object"
)

// Coordinator відповідає за забезпечення жорсткої узгодженості (Strong Read-After-Write Consistency).
// У P2P мережах зазвичай діє Eventual Consistency, але завдяки цьому компоненту
// S3 API клієнти завжди отримують найактуальніші дані.
type Coordinator interface {
	// WriteMetadataSynchronously блокує завершення запиту доти, доки 
	// транзакція з метаданими (оновлення RootCID) не буде підтверджена кластером.
	// Завдяки цьому клієнт отримує HTTP 200 OK ЛИШЕ тоді, коли система гарантує, 
	// що наступне читання з будь-якої ноди "побачить" ці зміни.
	WriteMetadataSynchronously(ctx context.Context, bucketID, objectKey string, obj *object.Object) error

	// ReadMetadataSynchronously опитує необхідну кількість нод кластера 
	// для знаходження найсвіжішої версії метаданих (RootCID).
	// Цей метод нівелює ризик читання застарілих даних (Stale Reads), 
	// наприклад, якщо локальна копія Gossip-БД тимчасово відстала від мережі.
	ReadMetadataSynchronously(ctx context.Context, bucketID, objectKey string) (*object.Object, error)
}
