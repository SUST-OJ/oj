package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

var (
	s3Client      *s3.Client
	presignClient *s3.PresignClient
	bucketName    string
	s3Endpoint    string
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

	// To prevent SignatureDoesNotMatch errors due to Host header mismatch,
	// the presigned URL must be signed using the public-facing endpoint (http://localhost:9000).
	publicEndpoint := endpoint
	if strings.Contains(endpoint, "s3:9000") {
		publicEndpoint = strings.Replace(endpoint, "s3:9000", "localhost:9000", 1)
	}

	presignResolver := aws.EndpointResolverWithOptionsFunc(func(service, reg string, options ...interface{}) (aws.Endpoint, error) {
		if service == s3.ServiceID {
			return aws.Endpoint{
				URL:           publicEndpoint,
				SigningRegion: region,
			}, nil
		}
		return aws.Endpoint{}, fmt.Errorf("unknown service: %s", service)
	})

	presignCfg, err := config.LoadDefaultConfig(context.TODO(),
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
		config.WithEndpointResolverWithOptions(presignResolver),
	)
	if err != nil {
		return fmt.Errorf("failed to load S3 SDK config for presigned URLs: %w", err)
	}

	presignS3Client := s3.NewFromConfig(presignCfg, func(o *s3.Options) {
		o.UsePathStyle = true
	})
	presignClient = s3.NewPresignClient(presignS3Client)

	// Ensure the bucket policy is removed so it remains private
	_, _ = s3Client.DeleteBucketPolicy(context.TODO(), &s3.DeleteBucketPolicyInput{
		Bucket: aws.String(bucketName),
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

// PresignFileURL generates a temporary presigned URL for a given stored S3 URL.
// If the input is not a valid S3 URL or doesn't belong to our bucket, it returns the input as is.
func PresignFileURL(ctx context.Context, rawURL string, expires time.Duration) (string, error) {
	if s3Client == nil || presignClient == nil {
		return rawURL, nil
	}

	// Stored URL format: http://s3:9000/sustoj-verifications/manual-verifications/...
	// The prefix is "/<bucketName>/"
	prefix := fmt.Sprintf("/%s/", bucketName)
	idx := strings.Index(rawURL, prefix)
	if idx == -1 {
		return rawURL, nil
	}

	key := rawURL[idx+len(prefix):]
	presignedReq, err := presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucketName),
		Key:    aws.String(key),
	}, s3.WithPresignExpires(expires))
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned URL: %w", err)
	}

	return presignedReq.URL, nil
}

// UploadFile uploads a file to the S3 bucket and returns its public URL.
// The reader is buffered into memory up to maxSize + 1 bytes first so PutObject
// receives a seekable body, preventing memory exhaustion (OOM/Zip Bomb) attacks.
// If maxSize <= 0, no limit is enforced.
func UploadFile(ctx context.Context, key string, fileReader io.Reader, contentType string, maxSize int64) (string, error) {
	var reader io.Reader = fileReader
	if maxSize > 0 {
		reader = io.LimitReader(fileReader, maxSize+1)
	}

	buf, err := io.ReadAll(reader)
	if err != nil {
		return "", fmt.Errorf("failed to buffer upload body: %w", err)
	}

	if maxSize > 0 && int64(len(buf)) > maxSize {
		return "", fmt.Errorf("file size exceeds the maximum allowed limit of %d bytes", maxSize)
	}

	if s3Client == nil {
		return "", errors.New("s3 client is not initialized")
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

// S3Object represents a metadata summary of a file in S3.
type S3Object struct {
	Key          string
	LastModified time.Time
}

// ListObjects lists all objects under a given prefix in the S3 bucket.
func ListObjects(ctx context.Context, prefix string) ([]S3Object, error) {
	if s3Client == nil {
		return nil, errors.New("s3 client is not initialized")
	}

	var objects []S3Object
	var continuationToken *string

	for {
		result, err := s3Client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(bucketName),
			Prefix:            aws.String(prefix),
			ContinuationToken: continuationToken,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to list S3 objects under prefix %s: %w", prefix, err)
		}

		for _, obj := range result.Contents {
			var lastMod time.Time
			if obj.LastModified != nil {
				lastMod = *obj.LastModified
			}
			objects = append(objects, S3Object{
				Key:          aws.ToString(obj.Key),
				LastModified: lastMod,
			})
		}

		if !aws.ToBool(result.IsTruncated) {
			break
		}
		continuationToken = result.NextContinuationToken
	}

	return objects, nil
}
