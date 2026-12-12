#!/bin/sh
# LocalStack SES starts empty: verify the sender so the backend can send mail,
# and keep sent messages available at /_aws/ses for tests to read.
awslocal ses verify-email-identity --email-address no-reply@bizmate.test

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
