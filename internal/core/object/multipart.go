package object

import (
	"context"
	"io"
)

// UploadPart містить інформацію про один успішно завантажений фрагмент.
// RootCID у нашому випадку виступає ідеальним аналогом ETag з S3 API.
type UploadPart struct {
	PartNumber int
	RootCID    string
}

// MultipartManager керує життєвим циклом великих файлів (Multipart Uploads).
// Головна перевага цієї абстракції — "Віртуальне злиття", що робить систему
// на порядки швидшою за класичні S3 сервери.
type MultipartManager interface {
	// Initiate розпочинає нову сесію завантаження.
	// Повертає глобально унікальний uploadID.
	Initiate(ctx context.Context, bucketID, objectKey string) (uploadID string, err error)

	// UploadPart приймає потік даних для конкретного фрагмента.
	// Він використовує DAGBuilder для нарізки та збереження цього шматка у ZFS.
	// Оскільки всі ноди в кластері рівні (Dynamo-стиль), частини одного файлу 
	// можуть вантажитися паралельно на абсолютно різні ноди кластера!
	UploadPart(ctx context.Context, uploadID string, partNumber int, data io.Reader) (*UploadPart, error)

	// Complete фіналізує завантаження.
	// Замість дорогого фізичного копіювання байтів (I/O), цей метод викликає
	// ObjectUpdater.Merge() і за лічені мілісекунди "зшиває" всі зібрані RootCID
	// у єдине фінальне Merkle-дерево.
	Complete(ctx context.Context, uploadID string, parts []UploadPart) (*Object, error)

	// Abort скасовує процес. Всі завантажені раніше чанки перетворюються на 
	// "сміття", яке пізніше вичистить Garbage Collector.
	Abort(ctx context.Context, uploadID string) error
}
