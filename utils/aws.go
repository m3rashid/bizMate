package utils

import (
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
		cfg, err := config.LoadDefaultConfig(context.Background(), config.WithRegion(Env.AwsRegion), config.WithSharedConfigProfile(""))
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
		if Env.AwsSqsEndpoint != "" {
			options.BaseEndpoint = aws.String(Env.AwsSqsEndpoint)
		}
	}), nil
}

// newS3Client points the client at an S3-compatible endpoint (localstack,
// minio) when one is configured, using path-style addressing which those
// implementations require. An empty endpoint means real AWS S3.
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
	return newS3Client(Env.AwsS3Endpoint)
}

// PresignPutObject signs a direct browser upload for one object key. The
// content type and length are part of the signature, so S3 refuses a different
// file than the one the API authorized. The URL expires in 15 minutes.
func PresignPutObject(key, contentType string, contentLength int64) (string, http.Header, error) {
	// presigning makes no network call, so the browser-facing endpoint is used
	// only so the signed host is the one the browser will actually reach
	client, err := newS3Client(Env.AwsS3PublicEndpoint)
	if err != nil {
		return "", nil, err
	}
	presigned, err := s3.NewPresignClient(client).PresignPutObject(context.Background(), &s3.PutObjectInput{
		Bucket:        aws.String(Env.AwsBucketName),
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

// PresignGetObject signs a short-lived download. The disposition and type are
// forced on the response so an uploaded HTML file can never render from the
// bucket's origin.
func PresignGetObject(key, fileName, contentType string) (string, error) {
	client, err := newS3Client(Env.AwsS3PublicEndpoint)
	if err != nil {
		return "", err
	}
	input := &s3.GetObjectInput{
		Bucket:                     aws.String(Env.AwsBucketName),
		Key:                        aws.String(key),
		ResponseContentDisposition: aws.String(`attachment; filename="` + SafeFileName(fileName) + `"`),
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

// PresignGetInlineObject signs a download meant to render in the browser (an
// <img> tag), so unlike PresignGetObject it does not force an attachment
// disposition.
func PresignGetInlineObject(key, contentType string) (string, error) {
	client, err := newS3Client(Env.AwsS3PublicEndpoint)
	if err != nil {
		return "", err
	}
	input := &s3.GetObjectInput{
		Bucket: aws.String(Env.AwsBucketName),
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

// GetS3Object reads one object into memory. Uploaded assets are capped at
// 4MB, so a thumbnail job never holds more than that.
func GetS3Object(key string) ([]byte, string, error) {
	client, err := GetS3Client()
	if err != nil {
		return nil, "", err
	}
	out, err := client.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String(Env.AwsBucketName),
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
		Bucket:      aws.String(Env.AwsBucketName),
		Key:         aws.String(key),
		Body:        bytes.NewReader(body),
		ContentType: aws.String(contentType),
	})
	return err
}

// HeadS3Object returns the stored size and content type of one object.
func HeadS3Object(key string) (int64, string, error) {
	client, err := GetS3Client()
	if err != nil {
		return 0, "", err
	}
	head, err := client.HeadObject(context.Background(), &s3.HeadObjectInput{
		Bucket: aws.String(Env.AwsBucketName),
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
		Bucket: aws.String(Env.AwsBucketName),
		Key:    aws.String(key),
	})
	return err
}
