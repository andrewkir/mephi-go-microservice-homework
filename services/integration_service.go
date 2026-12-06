package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"go-microservice/models"
)

type AuditStore struct {
	client *minio.Client
	bucket string
}

func NewAuditStore(ctx context.Context, endpoint, bucket, accessKey, secretKey string) (*AuditStore, error) {
	address, err := url.Parse(endpoint)
	if err != nil || address.Host == "" ||
		(address.Scheme != "http" && address.Scheme != "https") ||
		(address.Path != "" && address.Path != "/") ||
		address.User != nil || address.RawQuery != "" || address.Fragment != "" {
		return nil, fmt.Errorf("S3_ENDPOINT must be an HTTP(S) URL with a host and optional port")
	}
	if accessKey == "" || secretKey == "" {
		return nil, fmt.Errorf("S3_ACCESS_KEY and S3_SECRET_KEY are required when S3_ENDPOINT is set")
	}

	client, err := minio.New(address.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure:       address.Scheme == "https",
		BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		return nil, fmt.Errorf("configure S3 client: %w", err)
	}
	exists, err := client.BucketExists(ctx, bucket)
	if err != nil {
		return nil, fmt.Errorf("check audit bucket %q: %w", bucket, err)
	}
	if !exists {
		err := client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{})
		if err != nil && minio.ToErrorResponse(err).Code != "BucketAlreadyOwnedByYou" {
			return nil, fmt.Errorf("create audit bucket %q: %w", bucket, err)
		}
	}
	return &AuditStore{client: client, bucket: bucket}, nil
}

func (s *AuditStore) Write(ctx context.Context, event models.AuditEvent) error {
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode audit event: %w", err)
	}
	key := fmt.Sprintf("audit/%s/%s-%d-%s.json",
		event.OccurredAt.Format(time.DateOnly), event.Action, event.UserID, rand.Text())
	_, err = s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: "application/json"})
	if err != nil {
		return fmt.Errorf("write S3 audit object: %w", err)
	}
	return nil
}
