package s3api

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
	"s32p/internal/core/auth"
	"s32p/internal/core/bucket"
	"s32p/internal/core/consistency"
	"s32p/internal/core/object"
	"s32p/internal/core/plane"
	"s32p/internal/core/storage"
	"s32p/internal/db"
)

type S3Gateway struct {
	metadataDB *db.MetadataDB
	port       string
	zfsPool    string
	validator  auth.SignatureValidator
	netClient  plane.NetworkClient
	server     *http.Server
}

type FileMeta struct {
	Name  string    `json:"name"`
	Size  uint64    `json:"size"`
	Mtime time.Time `json:"mtime"`
	ACL   string    `json:"acl"`
	Nonce []byte    `json:"nonce,omitempty"`
	Salt  []byte    `json:"salt,omitempty"`
}

func NewS3Gateway(mdb *db.MetadataDB, port string, zfsPool string, netClient plane.NetworkClient) *S3Gateway {
	keystore := auth.NewDBKeyStore(mdb)
	validator := auth.NewV4Validator(keystore)

	return &S3Gateway{
		metadataDB: mdb,
		port:       port,
		zfsPool:    zfsPool,
		validator:  validator,
		netClient:  netClient,
	}
}

func (g *S3Gateway) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", g.handleRequest)
	addr := fmt.Sprintf(":%s", g.port)
	g.server = &http.Server{Addr: addr, Handler: mux}
	log.Printf("S3 API Gateway listening on http://0.0.0.0%s", addr)

	errChan := make(chan error, 1)
	go func() {
		if err := g.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errChan <- err
		}
		close(errChan)
	}()

	select {
	case err := <-errChan:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return g.server.Shutdown(shutdownCtx)
	}
}

func (g *S3Gateway) handleRequest(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/")
	parts := strings.SplitN(path, "/", 2)

	if len(parts) == 0 || parts[0] == "" {
		g.handleListBuckets(w, r)
		return
	}

	bucketName := parts[0]
	objectKey := ""
	if len(parts) > 1 {
		objectKey = parts[1]
	}

	acl := "private"
	bucketCfgKey := fmt.Sprintf("bucket:%s:config", bucketName)
	if cfgData, err := g.metadataDB.Get(context.Background(), bucketCfgKey); err == nil && len(cfgData) > 0 {
		acl = string(cfgData)
	}

	creds, _ := g.validator.ValidateV4(context.Background(), r)
	accessKey, secretKey := "", ""
	if creds != nil {
		accessKey = creds.AccessKey
		secretKey = creds.SecretKey
	}

	accessManager := bucket.NewBasicAccessManager()
	dummyBucket := &bucket.Bucket{ACL: bucket.ACLPolicy(acl)}

	// Derive the encryption key properly (will be used later in handlePutObject/handleGetObject)
	_, _ = accessManager.DeriveEncryptionKey(context.Background(), dummyBucket, secretKey)

	isRead := (r.Method == http.MethodGet)
	isWrite := (r.Method == http.MethodPut)

	if isRead {
		if err := accessManager.CheckReadAccess(context.Background(), dummyBucket, accessKey, secretKey); err != nil {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
	} else if isWrite {
		if err := accessManager.CheckWriteAccess(context.Background(), dummyBucket, accessKey, secretKey); err != nil {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
	}

	if objectKey == "" {
		switch r.Method {
		case http.MethodPut:
			reqAcl := r.Header.Get("x-amz-acl")
			if reqAcl == "" {
				reqAcl = "private"
			}
			g.handleCreateBucket(w, bucketName, reqAcl)
		case http.MethodGet:
			g.handleListObjects(w, bucketName)
		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	switch r.Method {
	case http.MethodPut:
		g.handlePutObject(w, r, bucketName, objectKey, acl, secretKey)
	case http.MethodGet:
		g.handleGetObject(w, bucketName, objectKey, secretKey)
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func deriveKey(secretKey string, salt []byte) []byte {
	return argon2.IDKey([]byte(secretKey), salt, 1, 64*1024, 2, 32)
}

func encryptData(plaintext []byte, secretKey string) ([]byte, []byte, []byte, error) {
	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write(plaintext)
	hmacHash := mac.Sum(nil)

	salt := hmacHash[:16]
	nonce := hmacHash[16:28]

	key := deriveKey(secretKey, salt)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, nil, err
	}

	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, nil, err
	}

	ciphertext := aesgcm.Seal(nil, nonce, plaintext, nil)
	return ciphertext, nonce, salt, nil
}

func decryptData(ciphertext []byte, nonce []byte, salt []byte, secretKey string) ([]byte, error) {
	key := deriveKey(secretKey, salt)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	plaintext, err := aesgcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, err
	}
	return plaintext, nil
}

func (g *S3Gateway) handleListBuckets(w http.ResponseWriter, r *http.Request) {
	ctx := context.Background()
	
	registry := bucket.NewDBGlobalRegistry(g.metadataDB)
	buckets, err := registry.ListBuckets(ctx)
	if err != nil {
		w.Header().Set("Content-Type", "application/xml")
		w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><ListAllMyBucketsResult><Buckets></Buckets></ListAllMyBucketsResult>`))
		return
	}

	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?><ListAllMyBucketsResult><Buckets>`)
	for _, b := range buckets {
		sb.WriteString(`<Bucket><Name>`)
		sb.WriteString(b.Name)
		sb.WriteString(`</Name></Bucket>`)
	}
	sb.WriteString(`</Buckets></ListAllMyBucketsResult>`)

	w.Header().Set("Content-Type", "application/xml")
	w.Write([]byte(sb.String()))
}

func (g *S3Gateway) handleCreateBucket(w http.ResponseWriter, bucketName string, acl string) {
	ctx := context.Background()
	
	registry := bucket.NewDBGlobalRegistry(g.metadataDB)
	b, err := bucket.NewBucket("id-"+bucketName, bucketName, bucket.ACLPolicy(acl))
	if err == nil {
		_ = registry.AnnounceBucket(ctx, b)
	}

	bucketCfgKey := fmt.Sprintf("bucket:%s:config", bucketName)
	_ = g.metadataDB.Put(ctx, bucketCfgKey, []byte(acl))
	w.WriteHeader(http.StatusOK)
}

func (g *S3Gateway) handleListObjects(w http.ResponseWriter, bucketName string) {
	ctx := context.Background()
	
	index := bucket.NewDBObjectIndex(g.metadataDB)
	objects, _, err := index.ListObjects(ctx, bucketName, "", "", 1000)
	if err != nil {
		w.Header().Set("Content-Type", "application/xml")
		w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><Name>` + bucketName + `</Name></ListBucketResult>`))
		return
	}

	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><Name>`)
	sb.WriteString(bucketName)
	sb.WriteString(`</Name>`)
	for _, obj := range objects {
		sb.WriteString(`<Contents><Key>`)
		sb.WriteString(obj.Key)
		sb.WriteString(`</Key></Contents>`)
	}
	sb.WriteString(`</ListBucketResult>`)

	w.Header().Set("Content-Type", "application/xml")
	w.Write([]byte(sb.String()))
}

func (g *S3Gateway) handlePutObject(w http.ResponseWriter, r *http.Request, bucketName, objectKey, acl, secretKey string) {
	ctx := context.Background()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	defer r.Body.Close()

	var dataToWrite []byte
	var nonce []byte
	var salt []byte

	if acl == "private" {
		ciphertext, n, s, err := encryptData(body, secretKey)
		if err != nil {
			http.Error(w, "Encryption failed", http.StatusInternalServerError)
			return
		}
		dataToWrite = ciphertext
		nonce = n
		salt = s
	} else {
		dataToWrite = body
	}

	// Instantiate plane components to handle object storage
	localBackend := storage.NewZFSLocalBackend(g.zfsPool)
	dataPlane := plane.NewP2PDataPlane(localBackend, g.netClient)
	dagBuilder := object.NewStreamDAGBuilder(dataPlane)
	
	coordinator := consistency.NewDBCoordinator(g.metadataDB)
	controlPlane := plane.NewDBControlPlane(coordinator)

	// 1. Build the DAG and write chunks to the DataPlane (ZFS)
	rootNode, err := dagBuilder.BuildFromStream(ctx, bytes.NewReader(dataToWrite))
	if err != nil {
		http.Error(w, "Chunking failed", http.StatusInternalServerError)
		return
	}

	// 2. Publish the Metadata through the ControlPlane (Quorum sync)
	err = controlPlane.PublishMetadata(ctx, bucketName, objectKey, rootNode)
	if err != nil {
		http.Error(w, "Failed to publish metadata", http.StatusInternalServerError)
		return
	}

	// 3. We also need to save the specific Gateway Meta (like ACL, nonce, salt)
	meta := FileMeta{
		Name:  objectKey,
		Size:  uint64(len(body)),
		Mtime: time.Now(),
		ACL:   acl,
		Nonce: nonce,
		Salt:  salt,
	}
	metaBytes, _ := json.Marshal(meta)
	metaKey := fmt.Sprintf("bucket:%s:file:%s:gateway_meta", bucketName, objectKey)
	_ = g.metadataDB.Put(ctx, metaKey, metaBytes)

	w.Header().Set("ETag", `"`+fmt.Sprintf("%x", len(body))+`"`)
	w.WriteHeader(http.StatusOK)
}

func (g *S3Gateway) handleGetObject(w http.ResponseWriter, bucketName, objectKey, secretKey string) {
	ctx := context.Background()
	
	metaKey := fmt.Sprintf("bucket:%s:file:%s:gateway_meta", bucketName, objectKey)
	metaBytes, err := g.metadataDB.Get(ctx, metaKey)
	if err != nil || len(metaBytes) == 0 {
		http.Error(w, "NoSuchKey", http.StatusNotFound)
		return
	}

	var meta FileMeta
	json.Unmarshal(metaBytes, &meta)

	// Use the abstractions
	localBackend := storage.NewZFSLocalBackend(g.zfsPool)
	dataPlane := plane.NewP2PDataPlane(localBackend, g.netClient)
	coordinator := consistency.NewDBCoordinator(g.metadataDB)
	controlPlane := plane.NewDBControlPlane(coordinator)
	blockStore := object.NewDataPlaneBlockStore(dataPlane, controlPlane)

	rootNode, err := controlPlane.FetchMetadata(ctx, bucketName, objectKey)
	if err != nil {
		http.Error(w, "NoSuchKey", http.StatusNotFound)
		return
	}

	dagReader, err := object.NewDAGReader(ctx, rootNode, blockStore)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	defer dagReader.Close()

	// Handle Encryption
	if meta.ACL == "private" {
		// AES-GCM requires full ciphertext for decryption (authenticated block cipher)
		data, readErr := io.ReadAll(dagReader)
		if readErr != nil {
			http.Error(w, "Chunk missing", http.StatusInternalServerError)
			return
		}
		
		plaintext, err := decryptData(data, meta.Nonce, meta.Salt, secretKey)
		if err != nil {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}

		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(plaintext)))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		io.Copy(w, bytes.NewReader(plaintext))
	} else {
		// Stream directly to client without buffering entire file in RAM
		w.Header().Set("Content-Length", fmt.Sprintf("%d", rootNode.DataSize))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		io.Copy(w, dagReader)
	}
}
