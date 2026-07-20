package auth

import (
	"context"
	"errors"
	"net/http"
)

var (
	ErrInvalidSignature = errors.New("AWS V4 signature does not match (authentication failed)")
	ErrAccessKeyUnknown = errors.New("access key is not registered in KeyStore")
	ErrMalformedRequest = errors.New("request is missing required AWS V4 headers (e.g., X-Amz-Date)")
)

// Credentials зберігає пару ключів доступу (як у класичному IAM).
type Credentials struct {
	AccessKey string
	SecretKey string
}

// KeyStore відповідає за спрощене "Керування ключами".
// Завдяки цій абстракції нам не потрібна база даних користувачів.
// Реалізація цього інтерфейсу буде просто читати ключі зі змінних оточення 
// або секретів Kubernetes, що ідеально підходить для мікросервісної архітектури.
type KeyStore interface {
	// GetCredentials отримує SecretKey на основі наданого AccessKey.
	GetCredentials(ctx context.Context, accessKey string) (*Credentials, error)
}

// SignatureValidator абстрагує складний механізм криптографічного підпису.
// Гарантує повну сумісність з офіційними клієнтами Amazon S3 (boto3, aws-cli тощо).
type SignatureValidator interface {
	// ValidateV4 виконує валідацію HTTP-запиту.
	// Процес включає:
	// 1. Побудову "Canonical Request" з URI, заголовків та параметрів.
	// 2. Хешування запиту (SHA-256).
	// 3. Формування "String to Sign".
	// 4. Пошук SecretKey через KeyStore.
	// 5. Виконання ланцюга HMAC-SHA256 для отримання фінального підпису.
	// 6. Порівняння результату з тим, що надіслав клієнт у заголовку Authorization.
	ValidateV4(ctx context.Context, req *http.Request) (*Credentials, error)
}
