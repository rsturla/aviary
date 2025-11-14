package messaging

import (
  "context"
  "encoding/json"
  "fmt"

  "github.com/aws/aws-sdk-go-v2/service/sqs"
  "github.com/rsturla/aviary/common/log"
)

// SQSPublisher handles publishing messages to SQS queues
type SQSPublisher struct {
  client   *sqs.Client
  queueURL string
}

// NewSQSPublisher creates a new SQS publisher
func NewSQSPublisher(client *sqs.Client, queueURL string) *SQSPublisher {
  return &SQSPublisher{
    client:   client,
    queueURL: queueURL,
  }
}

// PublishJSON publishes a JSON-encoded message to the SQS queue
func (p *SQSPublisher) PublishJSON(ctx context.Context, message interface{}) error {
  // Marshal the message to JSON
  messageBody, err := json.Marshal(message)
  if err != nil {
    return fmt.Errorf("failed to marshal message: %w", err)
  }

  return p.Publish(ctx, string(messageBody))
}

// Publish publishes a string message to the SQS queue
func (p *SQSPublisher) Publish(ctx context.Context, message string) error {
  input := &sqs.SendMessageInput{
    QueueUrl:    &p.queueURL,
    MessageBody: &message,
  }

  result, err := p.client.SendMessage(ctx, input)
  if err != nil {
    return fmt.Errorf("failed to send SQS message: %w", err)
  }

  log.Debug("published to SQS", "messageId", *result.MessageId, "queueURL", p.queueURL)
  return nil
}
