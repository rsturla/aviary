package main

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"time"

	"cloud.google.com/go/storage"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/rsturla/aviary/advisory-ingest-service/internal/osv"
	"github.com/rsturla/aviary/common/awsclient"
	"github.com/rsturla/aviary/common/checkpoint"
	"github.com/rsturla/aviary/common/lambdaconfig"
	"github.com/rsturla/aviary/common/log"
	"github.com/rsturla/aviary/common/messaging"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
)

const (
	osvBucketName     = "osv-vulnerabilities"
	modifiedCSVFile   = "modified_id.csv"
	defaultCheckpoint = "1970-01-01T00:00:00Z"
)

var (
	cfg               *config
	checkpointManager *checkpoint.Manager
	sqsPublisher      *messaging.SQSPublisher
	gcsClient         *storage.Client
)

func init() {
	var err error
	ctx := context.Background()

	awsCfg, err := awsclient.LoadAWSConfig(ctx, nil)
	if err != nil {
		log.Fatal("failed to load AWS config", "error", err)
	}

	cfg, err = lambdaconfig.NewConfig[config](ctx, &awsCfg)
	if err != nil {
		log.Fatal("failed to load app config", "error", err)
	}
	log.Debug("loaded config", "config", cfg)

	// Initialize checkpoint manager
	ssmClient := ssm.NewFromConfig(awsCfg)
	checkpointManager = checkpoint.NewManager(ssmClient, cfg.OSVDevCheckpointSSMParam, defaultCheckpoint)

	// Initialize SQS publisher
	sqsClient := sqs.NewFromConfig(awsCfg)
	sqsPublisher = messaging.NewSQSPublisher(sqsClient, cfg.OSVDevSQSQueueURL)

	// Initialize GCS client (anonymous access for public bucket)
	gcsClient, err = storage.NewClient(ctx)
	if err != nil {
		log.Fatal("failed to create GCS client", "error", err)
	}
}

func main() {
	lambda.Start(handler)
}

func handler(ctx context.Context, event events.EventBridgeEvent) error {
	log.Info("starting OSV poller")

	// Get the last checkpoint from SSM
	checkpointValue, err := checkpointManager.Get(ctx)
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

	// Stream and process the modified_id.csv from GCS
	newCheckpoint, processedCount, err := processModifiedCSV(ctx, checkpointTime)
	if err != nil {
		return fmt.Errorf("failed to process modified CSV: %w", err)
	}

	log.Info("processed entries", "count", processedCount, "newCheckpoint", newCheckpoint)

	// Update checkpoint if we processed any entries
	if processedCount > 0 && newCheckpoint != checkpointValue {
		if err := checkpointManager.Set(ctx, newCheckpoint); err != nil {
			return fmt.Errorf("failed to update checkpoint: %w", err)
		}
		log.Info("updated checkpoint", "checkpoint", newCheckpoint)
	} else {
		log.Info("no new entries to process")
	}

	return nil
}

// processModifiedCSV streams the modified_id.csv from GCS and processes new entries
func processModifiedCSV(ctx context.Context, checkpoint time.Time) (string, int, error) {
	bucket := gcsClient.Bucket(osvBucketName)
	obj := bucket.Object(modifiedCSVFile)

	// Open the CSV file
	reader, err := obj.NewReader(ctx)
	if err != nil {
		return "", 0, fmt.Errorf("failed to open CSV file: %w", err)
	}
	defer reader.Close()

	csvReader := csv.NewReader(reader)
	csvReader.FieldsPerRecord = 2 // Expect 2 fields per record

	// Step 1: Collect all new entries into memory
	var newEntries []osv.Entry

	for {
		record, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", 0, fmt.Errorf("failed to read CSV record: %w", err)
		}

		// Parse the modified time
		modifiedTime, err := time.Parse(time.RFC3339, record[0])
		if err != nil {
			log.Info("failed to parse timestamp, skipping", "timestamp", record[0], "error", err)
			continue
		}

		// Check if we've reached the checkpoint (already processed)
		if !modifiedTime.After(checkpoint) {
			log.Debug("reached checkpoint, stopping collection", "modifiedTime", modifiedTime, "checkpoint", checkpoint)
			break
		}

		// Collect this new entry
		newEntries = append(newEntries, osv.Entry{
			Timestamp: record[0],
			ID:        record[1],
		})
	}

	log.Info("collected new entries", "count", len(newEntries))

	if len(newEntries) == 0 {
		return checkpoint.Format(time.RFC3339), 0, nil
	}

	// Step 2: Reverse the entries so we process oldest-first
	// This ensures checkpoint moves forward progressively
	for i, j := 0, len(newEntries)-1; i < j; i, j = i+1, j-1 {
		newEntries[i], newEntries[j] = newEntries[j], newEntries[i]
	}

	// Step 3: Process entries oldest-first, updating checkpoint as we go
	var (
		processedCount = 0
		newCheckpoint  = ""
	)

	for _, entry := range newEntries {
		if err := sqsPublisher.PublishJSON(ctx, entry); err != nil {
			log.Info("failed to publish to SQS", "id", entry.ID, "error", err)
			// Continue processing other entries even if one fails
		} else {
			log.Info("OSV entry published", "timestamp", entry.Timestamp, "id", entry.ID)
		}

		// Update checkpoint to current entry (moves progressively forward through time)
		newCheckpoint = entry.Timestamp
		processedCount++

		// Save checkpoint every 10 entries for resumability
		if processedCount%10 == 0 {
			if err := checkpointManager.Set(ctx, newCheckpoint); err != nil {
				log.Info("failed to save incremental checkpoint", "error", err)
			} else {
				log.Debug("saved incremental checkpoint", "checkpoint", newCheckpoint, "count", processedCount)
			}
		}
	}

	return newCheckpoint, processedCount, nil
}

