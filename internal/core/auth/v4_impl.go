package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"

	"s32p/internal/db"
)

// DBKeyStore implements KeyStore using the metadata DB.
type DBKeyStore struct {
	db *db.MetadataDB
}

func NewDBKeyStore(database *db.MetadataDB) *DBKeyStore {
	return &DBKeyStore{db: database}
}

func (s *DBKeyStore) GetCredentials(ctx context.Context, accessKey string) (*Credentials, error) {
	key := "iam:user:" + accessKey + ":secret"
	secretBytes, err := s.db.Get(ctx, key)
	if err != nil || len(secretBytes) == 0 {
		return nil, ErrAccessKeyUnknown
	}
	return &Credentials{
		AccessKey: accessKey,
		SecretKey: string(secretBytes),
	}, nil
}

// V4Validator implements the SignatureValidator for AWS V4.
type V4Validator struct {
	store KeyStore
}

func NewV4Validator(store KeyStore) *V4Validator {
	return &V4Validator{store: store}
}

func (v *V4Validator) ValidateV4(ctx context.Context, req *http.Request) (*Credentials, error) {
	authHeader := req.Header.Get("Authorization")
	if authHeader == "" {
		return nil, ErrMalformedRequest
	}

	if !strings.HasPrefix(authHeader, "AWS4-HMAC-SHA256 ") {
		return nil, ErrMalformedRequest
	}

	// Parse Authorization header parts
	var credPart, signedHeadersStr, providedSignature string
	parts := strings.Split(authHeader[17:], ",")
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if strings.HasPrefix(p, "Credential=") {
			credPart = p[11:]
		} else if strings.HasPrefix(p, "SignedHeaders=") {
			signedHeadersStr = p[14:]
		} else if strings.HasPrefix(p, "Signature=") {
			providedSignature = p[10:]
		}
	}

	if credPart == "" || signedHeadersStr == "" || providedSignature == "" {
		return nil, ErrMalformedRequest
	}

	credParts := strings.Split(credPart, "/")
	if len(credParts) != 5 {
		return nil, ErrMalformedRequest
	}
	accessKey := credParts[0]
	dateStamp := credParts[1]
	regionName := credParts[2]
	serviceName := credParts[3]

	creds, err := v.store.GetCredentials(ctx, accessKey)
	if err != nil {
		return nil, err
	}

	// Read amz-date
	amzDate := req.Header.Get("X-Amz-Date")
	if amzDate == "" {
		amzDate = req.Header.Get("Date")
	}
	if amzDate == "" {
		return nil, ErrMalformedRequest
	}

	// 1. Create Canonical Request
	method := req.Method
	canonicalURI := req.URL.Path
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonicalQuery := req.URL.RawQuery // Should be sorted, but skipping sorting for basic S3 ops

	var canonicalHeaders strings.Builder
	signedHeaders := strings.Split(signedHeadersStr, ";")
	for _, h := range signedHeaders {
		val := req.Header.Get(h)
		if h == "host" {
			val = req.Host
		}
		canonicalHeaders.WriteString(h + ":" + strings.TrimSpace(val) + "\n")
	}

	payloadHash := req.Header.Get("X-Amz-Content-Sha256")
	if payloadHash == "" {
		payloadHash = "UNSIGNED-PAYLOAD"
	}

	canonicalRequest := method + "\n" + canonicalURI + "\n" + canonicalQuery + "\n" + canonicalHeaders.String() + "\n" + signedHeadersStr + "\n" + payloadHash
	canonicalRequestHash := fmt.Sprintf("%x", sha256.Sum256([]byte(canonicalRequest)))

	// 2. Create String To Sign
	credentialScope := dateStamp + "/" + regionName + "/" + serviceName + "/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + credentialScope + "\n" + canonicalRequestHash

	// 3. Calculate Signature
	signingKey := getSignatureKey(creds.SecretKey, dateStamp, regionName, serviceName)
	expectedSignature := fmt.Sprintf("%x", hmacSHA256(signingKey, stringToSign))

	// Compare signatures safely
	if !hmac.Equal([]byte(expectedSignature), []byte(providedSignature)) {
		return nil, ErrAccessKeyUnknown // or a specific signature mismatch error
	}

	return creds, nil
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func getSignatureKey(key, dateStamp, regionName, serviceName string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+key), dateStamp)
	kRegion := hmacSHA256(kDate, regionName)
	kService := hmacSHA256(kRegion, serviceName)
	kSigning := hmacSHA256(kService, "aws4_request")
	return kSigning
}
