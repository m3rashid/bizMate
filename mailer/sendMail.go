package mailer

import (
	"bizMate/utils"
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ses"
	"github.com/aws/aws-sdk-go-v2/service/ses/types"
)

type Mail struct {
	To       []string
	Subject  string
	BodyText string
	BodyHtml string
}

const charSet = "UTF-8"

// one SES client per process: rebuilding the AWS config on every email made
// each send needlessly slow. Only success is cached: a transient config
// failure must not disable email until restart.
var (
	sesClientMu sync.Mutex
	sesClient   *ses.Client
)

func getSESClient() (*ses.Client, error) {
	sesClientMu.Lock()
	defer sesClientMu.Unlock()

	if sesClient != nil {
		return sesClient, nil
	}
	cfg, err := config.LoadDefaultConfig(context.TODO(), config.WithRegion(utils.Env.AwsRegion), config.WithSharedConfigProfile(""))
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS configuration: %w", err)
	}
	sesClient = ses.NewFromConfig(cfg)
	return sesClient, nil
}

func (mail Mail) Send() error {
	if utils.Env.MailerEmail == "" {
		return errors.New("MAILER_EMAIL is not configured, skipping email")
	}

	sesClient, err := getSESClient()
	if err != nil {
		return err
	}

	input := &ses.SendEmailInput{
		Destination: &types.Destination{ToAddresses: mail.To},
		Message: &types.Message{
			Subject: &types.Content{
				Data:    &mail.Subject,
				Charset: aws.String(charSet),
			},
		},
		Source: aws.String(utils.Env.MailerEmail),
	}

	// one Body with both alternatives: assigning each part separately dropped
	// the text version whenever HTML was present
	body := &types.Body{}
	if mail.BodyText != "" {
		body.Text = &types.Content{
			Charset: aws.String(charSet),
			Data:    aws.String(mail.BodyText),
		}
	}

	if mail.BodyHtml != "" {
		body.Html = &types.Content{
			Charset: aws.String(charSet),
			Data:    aws.String(mail.BodyHtml),
		}
	}
	input.Message.Body = body

	res, err := sesClient.SendEmail(context.TODO(), input)
	if err != nil {
		return err
	}

	// MessageId is optional in the SES response: printing it unguarded crashed
	// the whole API process from the outbox goroutine
	if res.MessageId != nil {
		fmt.Printf("Email sent successfully. MessageID: %s\n", *res.MessageId)
	}
	return nil
}
