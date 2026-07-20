package bucket

import (
	"context"
)

// GlobalRegistry визначає інтерфейс для глобального управління простором імен бакетів.
// У системі S32P відсутнє поняття "регіону", тому кожен бакет є глобальним для всієї P2P-мережі.
type GlobalRegistry interface {
	// AnnounceBucket публікує метадані бакета у глобальний Gossip-простір (наприклад, через libp2p pubsub).
	// Це гарантує, що всі інші ноди в кластері, незалежно від їх географічного розташування,
	// швидко дізнаються про створення нового простору імен та його ACL політику.
	AnnounceBucket(ctx context.Context, b *Bucket) error

	// ResolveBucket шукає бакет за його логічним ім'ям.
	// Пошук відбувається блискавично, оскільки використовується локальна репліка Gossip-БД.
	ResolveBucket(ctx context.Context, name string) (*Bucket, error)

	// ListBuckets повертає перелік усіх глобально відомих бакетів, які існують у мережі.
	ListBuckets(ctx context.Context) ([]*Bucket, error)
}
