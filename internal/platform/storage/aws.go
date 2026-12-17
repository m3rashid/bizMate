package storage

import (
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/shared"
	"bytes"
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

var (
	awsConfig   *aws.Config
	awsConfigMu sync.Mutex
)

func newConfig() (aws.Config, error) {
	awsConfigMu.Lock()
	defer awsConfigMu.Unlock()

	if awsConfig == nil {
		cfg, err := config.LoadDefaultConfig(context.Background(), config.WithRegion(env.Env.AwsRegion), config.WithSharedConfigProfile(""))
		if err != nil {
			return aws.Config{}, err
		}
		awsConfig = &cfg
	}

	return *awsConfig, nil
}

// GetSqsClient builds the SQS client, pointed at localstack when configured.
func GetSqsClient() (*sqs.Client, error) {
	cfg, err := newConfig()
	if err != nil {
		return nil, err
	}
	return sqs.NewFromConfig(cfg, func(options *sqs.Options) {
		if env.Env.AwsSqsEndpoint != "" {
			options.BaseEndpoint = aws.String(env.Env.AwsSqsEndpoint)
		}
	}), nil
}

// newS3Client points at an S3-compatible endpoint (localstack, minio) with path-style addressing; empty = real AWS.
func newS3Client(endpoint string) (*s3.Client, error) {
	cfg, err := newConfig()
	if err != nil {
		return nil, err
	}
	return s3.NewFromConfig(cfg, func(options *s3.Options) {
		if endpoint != "" {
			options.BaseEndpoint = aws.String(endpoint)
			options.UsePathStyle = true
		}
	}), nil
}

// GetS3Client is the client for server-side S3 calls (head, delete).
func GetS3Client() (*s3.Client, error) {
	return newS3Client(env.Env.AwsS3Endpoint)
}

// PresignPutObject signs a browser upload: type and length are signed, so S3 refuses a different file; 15m TTL.
func PresignPutObject(key, contentType string, contentLength int64) (string, http.Header, error) {
	// presigning makes no network call; the browser-facing endpoint only sets the signed host
	client, err := newS3Client(env.Env.AwsS3PublicEndpoint)
	if err != nil {
		return "", nil, err
	}
	presigned, err := s3.NewPresignClient(client).PresignPutObject(context.Background(), &s3.PutObjectInput{
		Bucket:        aws.String(env.Env.AwsBucketName),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(contentLength),
	}, s3.WithPresignExpires(15*time.Minute))
	if err != nil {
		return "", nil, err
	}

	headers := http.Header{}
	headers.Set("Content-Type", contentType)
	return presigned.URL, headers, nil
}

// PresignGetObject signs a short download, forcing attachment disposition and type so uploaded HTML cannot render from the bucket origin.
func PresignGetObject(key, fileName, contentType string) (string, error) {
	client, err := newS3Client(env.Env.AwsS3PublicEndpoint)
	if err != nil {
		return "", err
	}
	input := &s3.GetObjectInput{
		Bucket:                     aws.String(env.Env.AwsBucketName),
		Key:                        aws.String(key),
		ResponseContentDisposition: aws.String(`attachment; filename="` + shared.SafeFileName(fileName) + `"`),
	}
	if contentType != "" {
		input.ResponseContentType = aws.String(contentType)
	}
	presigned, err := s3.NewPresignClient(client).PresignGetObject(context.Background(), input, s3.WithPresignExpires(5*time.Minute))
	if err != nil {
		return "", err
	}
	return presigned.URL, nil
}

// PresignGetInlineObject signs an inline download (<img>), unlike PresignGetObject it forces no attachment disposition.
func PresignGetInlineObject(key, contentType string) (string, error) {
	client, err := newS3Client(env.Env.AwsS3PublicEndpoint)
	if err != nil {
		return "", err
	}
	input := &s3.GetObjectInput{
		Bucket: aws.String(env.Env.AwsBucketName),
		Key:    aws.String(key),
	}
	if contentType != "" {
		input.ResponseContentType = aws.String(contentType)
	}
	presigned, err := s3.NewPresignClient(client).PresignGetObject(context.Background(), input, s3.WithPresignExpires(5*time.Minute))
	if err != nil {
		return "", err
	}
	return presigned.URL, nil
}

// GetS3Object reads one object into memory; assets are capped at 4MB, so a thumbnail job never holds more.
func GetS3Object(key string) ([]byte, string, error) {
	client, err := GetS3Client()
	if err != nil {
		return nil, "", err
	}
	out, err := client.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String(env.Env.AwsBucketName),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, "", err
	}
	defer out.Body.Close()
	body, err := io.ReadAll(out.Body)
	if err != nil {
		return nil, "", err
	}
	return body, aws.ToString(out.ContentType), nil
}

func PutS3Object(key string, body []byte, contentType string) error {
	client, err := GetS3Client()
	if err != nil {
		return err
	}
	_, err = client.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket:      aws.String(env.Env.AwsBucketName),
		Key:         aws.String(key),
		Body:        bytes.NewReader(body),
		ContentType: aws.String(contentType),
	})
	return err
}

func HeadS3Object(key string) (int64, string, error) {
	client, err := GetS3Client()
	if err != nil {
		return 0, "", err
	}
	head, err := client.HeadObject(context.Background(), &s3.HeadObjectInput{
		Bucket: aws.String(env.Env.AwsBucketName),
		Key:    aws.String(key),
	})
	if err != nil {
		return 0, "", err
	}
	return aws.ToInt64(head.ContentLength), aws.ToString(head.ContentType), nil
}

func DeleteS3Object(key string) error {
	client, err := GetS3Client()
	if err != nil {
		return err
	}
	_, err = client.DeleteObject(context.Background(), &s3.DeleteObjectInput{
		Bucket: aws.String(env.Env.AwsBucketName),
		Key:    aws.String(key),
	})
	return err
}
