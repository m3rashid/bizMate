package thumbnails

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"strings"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/jackc/pgx/v5"
)

// objectPrefix is where originals live; the bucket notification only
// forwards keys under it.
const objectPrefix = "workspaces/"

type s3Event struct {
	Records []struct {
		S3 struct {
			Object struct {
				Key string `json:"key"`
			} `json:"object"`
		} `json:"s3"`
	} `json:"Records"`
}

// ObjectKeys decodes an S3 event notification body into object keys. Keys
// arrive URL-encoded, and S3 delivers events at least once, so callers must
// be idempotent.
func ObjectKeys(body []byte) ([]string, error) {
	var event s3Event
	if err := json.Unmarshal(body, &event); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(event.Records))
	for _, record := range event.Records {
		key, err := url.QueryUnescape(record.S3.Object.Key)
		if err != nil || key == "" {
			continue
		}
		keys = append(keys, key)
	}
	return keys, nil
}

// RunWorker consumes thumbnail jobs until ctx is cancelled. It talks only to
// SQS, Postgres and S3; the API is never involved.
func RunWorker(ctx context.Context, q *repository.Queries, client *sqs.Client, queueURL string) {
	for ctx.Err() == nil {
		out, err := client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
			QueueUrl:            aws.String(queueURL),
			MaxNumberOfMessages: 10,
			WaitTimeSeconds:     20,
			// a batch may take minutes to render; a message that reappears
			// meanwhile is harmless because handling is idempotent
			VisibilityTimeout: 600,
		})
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("thumbnails: receive: %v", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}
		for _, message := range out.Messages {
			if err := handleMessage(ctx, q, aws.ToString(message.Body)); err != nil {
				// leave it: SQS redelivers, and the dead-letter queue
				// catches what keeps failing
				log.Printf("thumbnails: %v", err)
				continue
			}
			if _, err := client.DeleteMessage(ctx, &sqs.DeleteMessageInput{
				QueueUrl: aws.String(queueURL), ReceiptHandle: message.ReceiptHandle,
			}); err != nil {
				log.Printf("thumbnails: delete message: %v", err)
			}
		}
	}
}

func handleMessage(ctx context.Context, q *repository.Queries, body string) error {
	keys, err := ObjectKeys([]byte(body))
	if err != nil {
		// malformed notification: retrying cannot fix it
		log.Printf("thumbnails: bad event body: %v", err)
		return nil
	}
	for _, key := range keys {
		if err := handleObject(ctx, q, key); err != nil {
			return err
		}
	}
	return nil
}

func handleObject(ctx context.Context, q *repository.Queries, key string) error {
	if !strings.HasPrefix(key, objectPrefix) {
		return nil
	}
	asset, err := q.GetAssetByObjectKey(ctx, key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // the asset was deleted between upload and event
		}
		return err
	}
	if asset.ThumbnailKey != nil && *asset.ThumbnailKey != "" {
		return nil // duplicate event
	}

	data, _, err := utils.GetS3Object(key)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	thumb, err := Generate(ctx, asset.ContentType, data)
	if errors.Is(err, ErrUnsupported) {
		return nil
	}
	if err != nil {
		// the same bytes render the same way: retrying cannot succeed
		log.Printf("thumbnails: asset %s: %v", asset.ID, err)
		return nil
	}
	thumbKey := Key(asset.WorkspaceID, asset.ID)
	if err := utils.PutS3Object(thumbKey, thumb, "image/jpeg"); err != nil {
		return err
	}
	return q.SetAssetThumbnail(ctx, repository.SetAssetThumbnailParams{ThumbnailKey: &thumbKey, ID: asset.ID})
}
