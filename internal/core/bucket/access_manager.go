package bucket

import (
	"context"
	"errors"
)

var (
	ErrAccessDenied = errors.New("access denied: 403 Forbidden")
)

// AccessManager відповідає за перевірку прав доступу згідно з політиками ACL.
// Цей інтерфейс архітектурно відокремлює логіку бакета від правил безпеки S3 API Gateway.
type AccessManager interface {
	// CheckReadAccess перевіряє права на читання об'єкта.
	// - PublicRead: пускає всіх (повертає nil).
	// - Private / WriteOnly: категорично вимагає перевірки SecretKey власника.
	CheckReadAccess(ctx context.Context, b *Bucket, accessKey, secretKey string) error

	// CheckWriteAccess перевіряє права на запис об'єкта.
	// - WriteOnly: пускає всіх (дозволяє анонімне завантаження даних).
	// - Private / PublicRead: категорично вимагає перевірки SecretKey власника.
	CheckWriteAccess(ctx context.Context, b *Bucket, accessKey, secretKey string) error

	// DeriveEncryptionKey генерує ключ шифрування для захищених бакетів.
	// Для Private бакетів цей ключ використовується як для шифрування, так і для розшифрування.
	// Для WriteOnly бакетів анонімні користувачі використовують загальний відкритий ключ бакета, 
	// а цей метод повертає приватний ключ власника для розшифрування.
	DeriveEncryptionKey(ctx context.Context, b *Bucket, secretKey string) ([]byte, error)
}
