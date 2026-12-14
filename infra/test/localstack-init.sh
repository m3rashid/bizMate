#!/bin/sh
# LocalStack SES starts empty: verify the sender so the backend can send mail,
# and keep sent messages available at /_aws/ses for tests to read.
awslocal ses verify-email-identity --email-address no-reply@bizmate.test

# S3 keeps uploaded files. The browser PUTs straight to it with a presigned
# URL, so the bucket needs CORS; origins are wide open in local dev only.
bucket="${AWS_BUCKET_NAME:-bizmate}"
awslocal s3api head-bucket --bucket "$bucket" 2>/dev/null || awslocal s3 mb "s3://$bucket"
awslocal s3api put-bucket-cors --bucket "$bucket" --cors-configuration '{
  "CORSRules": [{
    "AllowedOrigins": ["*"],
    "AllowedMethods": ["GET", "PUT"],
    "AllowedHeaders": ["*"],
    "ExposeHeaders": ["ETag"],
    "MaxAgeSeconds": 3600
  }]
}'

# Workflow run queue with a dead-letter queue for poison messages.
create_queue() {
  name=$1
  awslocal sqs create-queue --queue-name "$name-dlq" >/dev/null
  dlq_url=$(awslocal sqs get-queue-url --queue-name "$name-dlq" --output text --query QueueUrl)
  dlq_arn=$(awslocal sqs get-queue-attributes --queue-url "$dlq_url" --attribute-names QueueArn --output text --query Attributes.QueueArn)
  awslocal sqs create-queue --queue-name "$name" >/dev/null
  url=$(awslocal sqs get-queue-url --queue-name "$name" --output text --query QueueUrl)
  awslocal sqs set-queue-attributes --queue-url "$url" \
    --attributes "{\"RedrivePolicy\":\"{\\\"deadLetterTargetArn\\\":\\\"$dlq_arn\\\",\\\"maxReceiveCount\\\":\\\"5\\\"}\"}"
}

create_queue workflow-jobs
create_queue workflow-commands
create_queue thumbnail-jobs

# The thumbnail worker reacts to object uploads, so S3 forwards created
# objects under workspaces/ to the queue. Generated thumbnails live under
# thumbnails/, outside the filter, which is what stops the worker from
# re-triggering itself.
thumbnail_queue_url=$(awslocal sqs get-queue-url --queue-name thumbnail-jobs --output text --query QueueUrl)
thumbnail_queue_arn=$(awslocal sqs get-queue-attributes --queue-url "$thumbnail_queue_url" --attribute-names QueueArn --output text --query Attributes.QueueArn)
awslocal s3api put-bucket-notification-configuration --bucket "$bucket" \
  --notification-configuration "{\"QueueConfigurations\":[{\"QueueArn\":\"$thumbnail_queue_arn\",\"Events\":[\"s3:ObjectCreated:*\"],\"Filter\":{\"Key\":{\"FilterRules\":[{\"Name\":\"prefix\",\"Value\":\"workspaces/\"}]}}}]}"
