package main

import (
	"context"
	"fmt"
	"time"

	"cloud.google.com/go/storage"
	// "github.com/aws/aws-sdk-go-v2/service/sqs"
	// "github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/rsturla/aviary/advisory-ingest-service/internal/osvprocessor"
	// "github.com/rsturla/aviary/common/awsclient"
	// "github.com/rsturla/aviary/common/checkpoint"
	// "github.com/rsturla/aviary/common/config"
	"github.com/rsturla/aviary/common/log"
	// "github.com/rsturla/aviary/common/messaging"
)

const (
	defaultCheckpoint  = "1970-01-01T00:00:00Z"
	checkpointInterval = 100  // Save checkpoint every 100 entries for bulk processing
	batchSize          = 1000 // Process entries in batches of 1000 to limit memory usage
)

func main() {
	ctx := context.Background()

	log.Info("starting OSV bulk ingestion")

	// TEMPORARILY DISABLED: Load AWS configuration
	// awsCfg, err := awsclient.LoadAWSConfig(ctx, nil)
	// if err != nil {
	// 	log.Fatal("failed to load AWS config", "error", err)
	// }

	// TEMPORARILY DISABLED: Load application configuration
	// cfg, err := config.NewConfig[Config](ctx, &awsCfg)
	// if err != nil {
	// 	log.Fatal("failed to load app config", "error", err)
	// }
	// log.Debug("loaded config", "config", cfg)

	// TEMPORARILY DISABLED: Initialize checkpoint manager
	// ssmClient := ssm.NewFromConfig(awsCfg)
	// checkpointManager := checkpoint.NewManager(ssmClient, cfg.OSVDevCheckpointSSMParam, defaultCheckpoint)

	// TEMPORARILY DISABLED: Initialize SQS publisher
	// sqsClient := sqs.NewFromConfig(awsCfg)
	// sqsPublisher := messaging.NewSQSPublisher(sqsClient, cfg.OSVDevSQSQueueURL)

	// Initialize GCS client (anonymous access for public bucket)
	gcsClient, err := storage.NewClient(ctx)
	if err != nil {
		log.Fatal("failed to create GCS client", "error", err)
	}
	defer gcsClient.Close()

	// TEMPORARILY DISABLED: Create processor
	// processor := osvprocessor.NewProcessor(gcsClient, sqsPublisher, checkpointManager)
	processor := osvprocessor.NewProcessor(gcsClient, nil, nil)

	// TEMPORARILY DISABLED: Get the current checkpoint
	// checkpointValue, err := checkpointManager.Get(ctx)
	// if err != nil {
	// 	log.Fatal("failed to get checkpoint", "error", err)
	// }
	checkpointValue := defaultCheckpoint
	log.Info("loaded checkpoint (hardcoded for testing)", "checkpoint", checkpointValue)

	// Parse checkpoint as time
	checkpointTime, err := time.Parse(time.RFC3339, checkpointValue)
	if err != nil {
		log.Fatal("failed to parse checkpoint", "error", err)
	}

	// TEMPORARILY DISABLED: Check if bulk load has already been completed
	// if checkpointValue != defaultCheckpoint {
	// 	log.Info("bulk load appears to have been completed previously", "checkpoint", checkpointValue)
	// 	fmt.Printf("\nWARNING: Checkpoint is not at default value (%s).\n", defaultCheckpoint)
	// 	fmt.Printf("Current checkpoint: %s\n", checkpointValue)
	// 	fmt.Printf("This suggests bulk ingestion has already run.\n")
	// 	fmt.Printf("Running again will re-process entries newer than the checkpoint.\n\n")
	// 	fmt.Printf("Do you want to continue? (yes/no): ")

	// 	var response string
	// 	fmt.Scanln(&response)
	// 	if response != "yes" && response != "y" {
	// 		log.Info("bulk ingestion cancelled by user")
	// 		os.Exit(0)
	// 	}
	// }

	startTime := time.Now()
	log.Info("starting bulk ingestion (streaming mode)", "fromCheckpoint", checkpointValue, "batchSize", batchSize)

	// Stream and process entries in batches (memory-efficient)
	processedCount, newCheckpoint, err := processor.StreamAndProcess(ctx, checkpointTime, checkpointInterval, batchSize)
	if err != nil {
		log.Fatal("failed to process entries", "error", err, "processedCount", processedCount)
	}

	duration := time.Since(startTime)
	log.Info("processed entries", "count", processedCount, "newCheckpoint", newCheckpoint, "duration", duration)

	// TEMPORARILY DISABLED: Save final checkpoint
	// if processedCount > 0 && newCheckpoint != checkpointValue {
	// 	if err := checkpointManager.Set(ctx, newCheckpoint); err != nil {
	// 		log.Fatal("failed to update final checkpoint", "error", err)
	// 	}
	// 	log.Info("updated final checkpoint", "checkpoint", newCheckpoint)
	// } else if processedCount == 0 {
	// 	log.Info("no new entries to process")
	// }

	if processedCount > 0 {
		log.Info("would have updated checkpoint to", "checkpoint", newCheckpoint)
	} else {
		log.Info("no new entries to process")
	}

	// Print summary
	fmt.Printf("\n=== Bulk Ingestion Complete ===\n")
	fmt.Printf("Processed: %d entries\n", processedCount)
	fmt.Printf("Duration: %s\n", duration)
	fmt.Printf("Final checkpoint: %s\n", newCheckpoint)
	if processedCount > 0 {
		fmt.Printf("Average: %.2f entries/second\n", float64(processedCount)/duration.Seconds())
	}
	fmt.Printf("==============================\n\n")

	log.Info("bulk ingestion completed successfully")
}
