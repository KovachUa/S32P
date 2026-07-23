package bucket

import (
	"context"
	"golang.org/x/crypto/argon2"
)

type BasicAccessManager struct{}

func NewBasicAccessManager() *BasicAccessManager {
	return &BasicAccessManager{}
}

func (m *BasicAccessManager) CheckReadAccess(ctx context.Context, b *Bucket, accessKey, secretKey string) error {
	if b.ACL == ACLPublicRead {
		return nil // Everyone can read
	}
	if accessKey != "admin" || secretKey == "" {
		return ErrAccessDenied
	}
	return nil
}

func (m *BasicAccessManager) CheckWriteAccess(ctx context.Context, b *Bucket, accessKey, secretKey string) error {
	if b.ACL == ACLWriteOnly {
		return nil // Everyone can write
	}
	if accessKey != "admin" || secretKey == "" {
		return ErrAccessDenied
	}
	return nil
}

func (m *BasicAccessManager) DeriveEncryptionKey(ctx context.Context, b *Bucket, secretKey string) ([]byte, error) {
	salt := make([]byte, 16)
	copy(salt, "default_salt_123")
	if len(b.BucketKeyHash) > 0 {
		copy(salt, b.BucketKeyHash)
	}
	key := argon2.IDKey([]byte(secretKey), salt, 1, 64*1024, 2, 32)
	return key, nil
}
