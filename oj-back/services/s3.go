package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

var (
	s3Client   *s3.Client
	bucketName string
	s3Endpoint string
)

// InitS3 initializes the S3 client using standard credentials and custom resolver for local dev testing.
func InitS3(endpoint, region, accessKey, secretKey, bName string) error {
	bucketName = bName
	s3Endpoint = endpoint

	// Set custom resolver / endpoint for local S3 (RustFS)
	resolver := aws.EndpointResolverWithOptionsFunc(func(service, reg string, options ...interface{}) (aws.Endpoint, error) {
		if service == s3.ServiceID {
			return aws.Endpoint{
				URL:           endpoint,
				SigningRegion: region,
			}, nil
		}
		return aws.Endpoint{}, fmt.Errorf("unknown service: %s", service)
	})

	cfg, err := config.LoadDefaultConfig(context.TODO(),
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
		config.WithEndpointResolverWithOptions(resolver),
	)
	if err != nil {
		return fmt.Errorf("failed to load S3 SDK config: %w", err)
	}

	s3Client = s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.UsePathStyle = true // Essential for local S3 providers like MinIO/RustFS
	})

	// Check if bucket exists, if not, create it
	_, err = s3Client.HeadBucket(context.TODO(), &s3.HeadBucketInput{
		Bucket: aws.String(bucketName),
	})
	if err != nil {
		var nsk *types.NoSuchBucket
		var nf *types.NotFound
		// Check if it's a NotFound error
		if errors.As(err, &nsk) || errors.As(err, &nf) || strings.Contains(err.Error(), "NotFound") || strings.Contains(err.Error(), "404") {
			slog.Info("S3 bucket does not exist, creating it", "bucket", bucketName)
			_, err = s3Client.CreateBucket(context.TODO(), &s3.CreateBucketInput{
				Bucket: aws.String(bucketName),
			})
			if err != nil {
				return fmt.Errorf("failed to create S3 bucket %s: %w", bucketName, err)
			}
			slog.Info("Successfully created S3 bucket", "bucket", bucketName)
		} else {
			return fmt.Errorf("failed to head S3 bucket %s: %w", bucketName, err)
		}
	} else {
		slog.Info("S3 bucket already exists", "bucket", bucketName)
	}

	return nil
}

// UploadFile uploads a file to the S3 bucket and returns its public URL.
// The reader is fully buffered into memory first so PutObject receives a
// seekable body, which is required when the endpoint uses plain HTTP (no TLS).
func UploadFile(ctx context.Context, key string, fileReader io.Reader, contentType string) (string, error) {
	if s3Client == nil {
		return "", errors.New("s3 client is not initialized")
	}

	buf, err := io.ReadAll(fileReader)
	if err != nil {
		return "", fmt.Errorf("failed to buffer upload body: %w", err)
	}

	_, err = s3Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(bucketName),
		Key:           aws.String(key),
		Body:          bytes.NewReader(buf),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(int64(len(buf))),
	})
	if err != nil {
		return "", fmt.Errorf("failed to upload file to S3: %w", err)
	}

	// Build public URL
	publicURL := fmt.Sprintf("%s/%s/%s", strings.TrimSuffix(s3Endpoint, "/"), bucketName, key)
	return publicURL, nil
}

// DownloadFile gets an object from the S3 bucket and returns its body reader.
func DownloadFile(ctx context.Context, key string) (io.ReadCloser, error) {
	if s3Client == nil {
		return nil, errors.New("s3 client is not initialized")
	}

	result, err := s3Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucketName),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get S3 object: %w", err)
	}

	return result.Body, nil
}

// DeleteFile deletes an object from the S3 bucket.
func DeleteFile(ctx context.Context, key string) error {
	if s3Client == nil {
		return errors.New("s3 client is not initialized")
	}

	_, err := s3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(bucketName),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("failed to delete S3 object: %w", err)
	}

	return nil
}
