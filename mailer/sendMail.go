package mailer

import (
	"bizMate/utils"
	"context"
	"errors"
	"fmt"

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

func (mail Mail) Send() error {
	if utils.Env.MailerEmail == "" {
		return errors.New("MAILER_EMAIL is not configured, skipping email")
	}

	cfg, err := config.LoadDefaultConfig(context.TODO(), config.WithRegion(utils.Env.AwsRegion), config.WithSharedConfigProfile(""))
	if err != nil {
		return fmt.Errorf("failed to load AWS configuration: %w", err)
	}

	sesClient := ses.NewFromConfig(cfg)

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

	fmt.Printf("Email sent successfully. MessageID: %s\n", *res.MessageId)
	return nil
}
