package repository

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type museS3Store struct {
	client *s3.Client
	bucket string
	public string
}

func NewMuseObjectStore(ctx context.Context, cfg service.MuseRuntimeConfig) (service.MuseObjectStore, error) {
	if cfg.R2Bucket == "" || cfg.R2AccessKeyID == "" || cfg.R2Secret == "" {
		return nil, fmt.Errorf("media storage is not configured")
	}
	client, err := newS3Client(ctx, s3ClientParams{
		Endpoint:        cfg.R2Endpoint,
		Region:          cfg.R2Region,
		AccessKeyID:     cfg.R2AccessKeyID,
		SecretAccessKey: cfg.R2Secret,
		ForcePathStyle:  cfg.R2ForcePathStyle,
	})
	if err != nil {
		return nil, err
	}
	return &museS3Store{client: client, bucket: cfg.R2Bucket, public: strings.TrimRight(cfg.R2PublicBaseURL, "/")}, nil
}

func (s *museS3Store) Put(ctx context.Context, key, contentType string, data []byte) (string, error) {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      &s.bucket,
		Key:         &key,
		Body:        bytes.NewReader(data),
		ContentType: &contentType,
	})
	if err != nil {
		return "", err
	}
	if s.public == "" {
		return key, nil
	}
	return s.public + "/" + strings.TrimLeft(key, "/"), nil
}

func (s *museS3Store) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key})
	return err
}

func (s *museS3Store) Test(ctx context.Context) error {
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: &s.bucket})
	return err
}
