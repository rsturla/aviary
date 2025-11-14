package main

import (
	"context"
	"fmt"
	"time"

	"cloud.google.com/go/storage"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/rsturla/aviary/advisory-ingest-service/internal/osvprocessor"
	"github.com/rsturla/aviary/common/awsclient"
	"github.com/rsturla/aviary/common/checkpoint"
	"github.com/rsturla/aviary/common/config"
	"github.com/rsturla/aviary/common/log"
	"github.com/rsturla/aviary/common/messaging"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
)

const (
	defaultCheckpoint  = "1970-01-01T00:00:00Z"
	checkpointInterval = 10 // Save checkpoint every 10 entries
)

var (
	cfg       *Config
	processor *osvprocessor.Processor
)

func init() {
	var err error
	ctx := context.Background()

	awsCfg, err := awsclient.LoadAWSConfig(ctx, nil)
	if err != nil {
		log.Fatal("failed to load AWS config", "error", err)
	}

	cfg, err = config.NewConfig[Config](ctx, &awsCfg)
	if err != nil {
		log.Fatal("failed to load app config", "error", err)
	}
	log.Debug("loaded config", "config", cfg)

	// Initialize checkpoint manager
	ssmClient := ssm.NewFromConfig(awsCfg)
	checkpointManager := checkpoint.NewManager(ssmClient, cfg.OSVDevCheckpointSSMParam, defaultCheckpoint)

	// Initialize SQS publisher
	sqsClient := sqs.NewFromConfig(awsCfg)
	sqsPublisher := messaging.NewSQSPublisher(sqsClient, cfg.OSVDevSQSQueueURL)

	// Initialize GCS client (anonymous access for public bucket)
	gcsClient, err := storage.NewClient(ctx)
	if err != nil {
		log.Fatal("failed to create GCS client", "error", err)
	}

	// Create processor
	processor = osvprocessor.NewProcessor(gcsClient, sqsPublisher, checkpointManager)
}

func main() {
	lambda.Start(handler)
}

func handler(ctx context.Context, event events.EventBridgeEvent) error {
	log.Info("starting OSV poller")

	// Get the last checkpoint from SSM
	checkpointValue, err := processor.CheckpointManager().Get(ctx)
	if err != nil {
		return fmt.Errorf("failed to get checkpoint: %w", err)
	}
	log.Info("loaded checkpoint", "checkpoint", checkpointValue)

	// Ensure bulk load has been completed
	if checkpointValue == defaultCheckpoint {
		return fmt.Errorf("bulk load has not been completed: checkpoint is still at default value %s. Please run the bulk ingestion task first", defaultCheckpoint)
	}

	// Parse checkpoint as time
	checkpointTime, err := time.Parse(time.RFC3339, checkpointValue)
	if err != nil {
		return fmt.Errorf("failed to parse checkpoint: %w", err)
	}

	// Collect and process new entries using shared processor
	processedCount, newCheckpoint, err := processor.CollectAndProcess(ctx, checkpointTime, checkpointInterval)
	if err != nil {
		return fmt.Errorf("failed to process entries: %w", err)
	}

	log.Info("processed entries", "count", processedCount, "newCheckpoint", newCheckpoint)

	// Update checkpoint if we processed any entries
	if processedCount > 0 && newCheckpoint != checkpointValue {
		if err := processor.CheckpointManager().Set(ctx, newCheckpoint); err != nil {
			return fmt.Errorf("failed to update checkpoint: %w", err)
		}
		log.Info("updated checkpoint", "checkpoint", newCheckpoint)
	} else {
		log.Info("no new entries to process")
	}

	return nil
}
