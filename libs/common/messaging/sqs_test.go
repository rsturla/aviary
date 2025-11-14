package messaging

import (
  "testing"
)

func TestNewSQSPublisher(t *testing.T) {
  tests := []struct {
    name     string
    queueURL string
  }{
    {
      name:     "creates publisher with queue URL",
      queueURL: "https://sqs.us-east-1.amazonaws.com/123456789012/test-queue",
    },
  }

  for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
      publisher := NewSQSPublisher(nil, tt.queueURL)
      if publisher == nil {
        t.Fatal("expected non-nil publisher")
      }
      if publisher.queueURL != tt.queueURL {
        t.Errorf("expected queueURL %s, got %s", tt.queueURL, publisher.queueURL)
      }
    })
  }
}
