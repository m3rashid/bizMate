package utils

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

var awsConfig *aws.Config

func newConfig() (aws.Config, error) {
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

func GetPresignURL() (string, error) {
	cfg, err := newConfig()
	if err != nil {
		return "", err
	}

	s3client := s3.NewFromConfig(cfg)
	presignClient := s3.NewPresignClient(s3client)

	presignedUrl, err := presignClient.PresignGetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String(Env.AwsBucketName),
		Key:    aws.String(RandomString32()),
	}, s3.WithPresignExpires(time.Minute*15))

	if err != nil {
		return "", err
	}

	return presignedUrl.URL, nil
}

func PutPresignURL(key string) (string, error) {
	cfg, err := newConfig()
	if err != nil {
		return "", err
	}

	s3client := s3.NewFromConfig(cfg)
	presignClient := s3.NewPresignClient(s3client)

	presignedUrl, err := presignClient.PresignPutObject(context.Background(), &s3.PutObjectInput{
		Bucket: aws.String(Env.AwsBucketName),
		Key:    aws.String(key),
	}, s3.WithPresignExpires(time.Minute*15))

	if err != nil {
		return "", err
	}

	return presignedUrl.URL, nil
}
