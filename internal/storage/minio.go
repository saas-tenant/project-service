package storage

import (
	"context"
	"fmt"
	"io"
	"log"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type MinIOStorage struct {
	client     *minio.Client
	bucketName string
}

func NewMinIOStorage(
	endpoint string,
	accessKey string,
	secretKey string,
	bucketName string,
	useSSL bool,
) (*MinIOStorage, error) {

	client, err := minio.New(endpoint, &minio.Options{
		Creds: credentials.NewStaticV4(
			accessKey,
			secretKey,
			"",
		),
		Secure: useSSL,
	})

	if err != nil {
		return nil, fmt.Errorf("create MinIO client: %w", err)
	}

	storage := &MinIOStorage{
		client:     client,
		bucketName: bucketName,
	}

	// Check whether the bucket already exists.
	ctx := context.Background()

	exists, err := client.BucketExists(ctx, bucketName)
	if err != nil {
		return nil, fmt.Errorf("check MinIO bucket: %w", err)
	}

	if !exists {
		err = client.MakeBucket(ctx, bucketName, minio.MakeBucketOptions{})
		if err != nil {
			return nil, fmt.Errorf("create MinIO bucket: %w", err)
		}

		log.Printf("MinIO bucket created: %s", bucketName)
	} else {
		log.Printf("MinIO bucket already exists: %s", bucketName)
	}

	return storage, nil
}

func (s *MinIOStorage) Upload(
	ctx context.Context,
	objectKey string,
	file io.Reader,
	fileSize int64,
	contentType string,
) (minio.UploadInfo, error) {
	info, err := s.client.PutObject(
		ctx,
		s.bucketName,
		objectKey,
		file,
		fileSize,
		minio.PutObjectOptions{
			ContentType: contentType,
		},
	)
	if err != nil {
		return minio.UploadInfo{}, fmt.Errorf("upload file to MinIO: %w", err)
	}

	log.Printf("File uploaded to MinIO: %s", objectKey)

	return info, nil
}

func (s *MinIOStorage) Download(
	ctx context.Context,
	objectKey string,
) (*minio.Object, minio.ObjectInfo, error) {
	object, err := s.client.GetObject(
		ctx,
		s.bucketName,
		objectKey,
		minio.GetObjectOptions{},
	)
	if err != nil {
		return nil, minio.ObjectInfo{}, fmt.Errorf("get object from MinIO: %w", err)
	}

	// GetObject is lazy. Stat verifies that the object exists.
	info, err := object.Stat()
	if err != nil {
		object.Close()
		return nil, minio.ObjectInfo{}, fmt.Errorf("stat MinIO object: %w", err)
	}

	return object, info, nil
}

func (s *MinIOStorage) List(
	ctx context.Context,
	prefix string,
) ([]minio.ObjectInfo, error) {
	var objects []minio.ObjectInfo

	objectCh := s.client.ListObjects(
		ctx,
		s.bucketName,
		minio.ListObjectsOptions{
			Prefix:    prefix,
			Recursive: true,
		},
	)

	for object := range objectCh {
		if object.Err != nil {
			return nil, fmt.Errorf("list MinIO objects: %w", object.Err)
		}

		objects = append(objects, object)
	}

	return objects, nil
}
