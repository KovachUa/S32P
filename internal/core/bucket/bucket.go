package bucket

import (
	"errors"
	"time"
)

var (
	ErrInvalidBucketName = errors.New("invalid bucket name")
)

// Bucket представляє криптографічний простір імен (Namespace) у Gossip-БД.
// Відповідно до архітектури, він:
// - Глобальний (не прив'язаний до регіону)
// - Безлімітний (не має лімітів на розмір чи кількість файлів)
type Bucket struct {
	// ID — криптографічний ідентифікатор бакета (наприклад, хеш назви).
	ID string `json:"id"`

	// Name — логічна назва бакета (простір імен).
	Name string `json:"name"`

	// ACL визначає політику доступу до бакета (Private або PublicRead).
	ACL ACLPolicy `json:"acl"`

	// CreatedAt — час створення бакета.
	CreatedAt time.Time `json:"created_at"`

	// BucketKeyHash — хеш загального ключа бакета. 
	// Використовується у Конвергентному шифруванні: HMAC-SHA256(Bucket_Key, Plaintext_Chunk)
	BucketKeyHash []byte `json:"bucket_key_hash,omitempty"`
}

// NewBucket створює новий екземпляр бакета із заданими параметрами.
func NewBucket(id, name string, acl ACLPolicy) (*Bucket, error) {
	if name == "" {
		return nil, ErrInvalidBucketName
	}

	// За замовчуванням застосовуємо політику Zero-Trust (Private)
	if acl == "" {
		acl = ACLPrivate
	}

	return &Bucket{
		ID:        id,
		Name:      name,
		ACL:       acl,
		CreatedAt: time.Now().UTC(),
	}, nil
}

// IsPublicRead перевіряє, чи призначений бакет для Static Web Hosting / CDN.
func (b *Bucket) IsPublicRead() bool {
	return b.ACL == ACLPublicRead
}

// IsPrivate перевіряє, чи використовується для бакета Zero-Trust шифрування.
func (b *Bucket) IsPrivate() bool {
	return b.ACL == ACLPrivate
}

// IsWriteOnly перевіряє, чи працює бакет у режимі Drop-Box (тільки запис).
func (b *Bucket) IsWriteOnly() bool {
	return b.ACL == ACLWriteOnly
}
