package object

import (
	"errors"
	"time"
)

var (
	ErrInvalidObjectKey = errors.New("invalid object key")
)

// Object представляє логічно атомарну одиницю (файл) для клієнта.
// Архітектурно це не монолітний файл, а лише запис метаданих (вказівник)
// на кореневий хеш (Root CID) дерева Merkle DAG у Gossip-БД.
type Object struct {
	// BucketID вказує, якому бакету належить цей об'єкт.
	BucketID string `json:"bucket_id"`

	// Key — це класичний шлях/назва об'єкта в S3 (наприклад, "videos/2026/summer.mp4").
	Key string `json:"key"`

	// RootCID — найважливіше поле. Це криптографічне посилання (Content Identifier) 
	// на кореневий вузол Merkle DAG. При зміні хоча б одного байта файлу, цей RootCID зміниться.
	RootCID string `json:"root_cid"`

	// ChunkLinks — масив CID дочірніх чанків кореневого DAG-вузла.
	// Зберігається разом з метаданими, щоб DAGReader міг відновити дерево.
	ChunkLinks []string `json:"chunk_links,omitempty"`

	// TotalSize — логічний розмір усього об'єкта в байтах.
	// Завдяки Merkle DAG тут немає класичних обмежень (може бути петабайти).
	TotalSize int64 `json:"total_size"`

	// UpdatedAt фіксує час останньої модифікації.
	UpdatedAt time.Time `json:"updated_at"`
}

// NewObject створює новий об'єкт (метадані) на основі вже сформованого Merkle DAG.
func NewObject(bucketID, key, rootCID string, totalSize int64, chunkLinks ...[]string) (*Object, error) {
	if key == "" {
		return nil, ErrInvalidObjectKey
	}

	var links []string
	if len(chunkLinks) > 0 {
		links = chunkLinks[0]
	}

	return &Object{
		BucketID:   bucketID,
		Key:        key,
		RootCID:    rootCID,
		ChunkLinks: links,
		TotalSize:  totalSize,
		UpdatedAt:  time.Now().UTC(),
	}, nil
}
