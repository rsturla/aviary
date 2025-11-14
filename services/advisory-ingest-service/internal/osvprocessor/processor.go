package osvprocessor

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"time"

	"cloud.google.com/go/storage"
	"github.com/rsturla/aviary/advisory-ingest-service/internal/osv"
	"github.com/rsturla/aviary/common/checkpoint"
	"github.com/rsturla/aviary/common/log"
	"github.com/rsturla/aviary/common/messaging"
)

const (
	OSVBucketName   = "osv-vulnerabilities"
	ModifiedCSVFile = "modified_id.csv"
)

// Processor handles reading and processing OSV entries from GCS
type Processor struct {
	gcsClient         *storage.Client
	sqsPublisher      *messaging.SQSPublisher
	checkpointManager *checkpoint.Manager
}

// NewProcessor creates a new OSV processor
func NewProcessor(
	gcsClient *storage.Client,
	sqsPublisher *messaging.SQSPublisher,
	checkpointManager *checkpoint.Manager,
) *Processor {
	return &Processor{
		gcsClient:         gcsClient,
		sqsPublisher:      sqsPublisher,
		checkpointManager: checkpointManager,
	}
}

// CheckpointManager returns the checkpoint manager
func (p *Processor) CheckpointManager() *checkpoint.Manager {
	return p.checkpointManager
}

// CollectNewEntries streams the CSV from GCS and collects entries newer than the checkpoint
func (p *Processor) CollectNewEntries(ctx context.Context, checkpoint time.Time) ([]osv.Entry, error) {
	bucket := p.gcsClient.Bucket(OSVBucketName)
	obj := bucket.Object(ModifiedCSVFile)

	// Open the CSV file
	reader, err := obj.NewReader(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to open CSV file: %w", err)
	}
	defer reader.Close()

	csvReader := csv.NewReader(reader)
	csvReader.FieldsPerRecord = 2 // Expect 2 fields per record

	var newEntries []osv.Entry

	for {
		record, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read CSV record: %w", err)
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
		newEntries = append(newEntries, osv.NewEntry(record[0], record[1]))
	}

	return newEntries, nil
}

// ProcessEntries processes a slice of entries oldest-first with incremental checkpointing
func (p *Processor) ProcessEntries(ctx context.Context, entries []osv.Entry, checkpointInterval int) (int, string, error) {
	if len(entries) == 0 {
		return 0, "", nil
	}

	// Reverse the entries so we process oldest-first
	// This ensures checkpoint moves forward progressively
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}

	var (
		processedCount = 0
		newCheckpoint  = ""
	)

	for _, entry := range entries {
		// TEMPORARILY DISABLED: Publish to SQS (log to console instead)
		if p.sqsPublisher != nil {
			if err := p.sqsPublisher.PublishJSON(ctx, entry); err != nil {
				log.Info("failed to publish to SQS", "id", entry.ID, "error", err)
				// Continue processing other entries even if one fails
			} else {
				log.Info("OSV entry published", "timestamp", entry.Timestamp, "id", entry.ID, "ecosystem", entry.Ecosystem)
			}
		} else {
			// Console logging when SQS is disabled
			log.Info("would publish to SQS", "timestamp", entry.Timestamp, "id", entry.ID, "ecosystem", entry.Ecosystem)
		}

		// Update checkpoint to current entry (moves progressively forward through time)
		newCheckpoint = entry.Timestamp
		processedCount++

		// Save checkpoint at specified interval
		if checkpointInterval > 0 && processedCount%checkpointInterval == 0 {
			if p.checkpointManager != nil {
				if err := p.checkpointManager.Set(ctx, newCheckpoint); err != nil {
					log.Info("failed to save incremental checkpoint", "error", err)
				} else {
					log.Debug("saved incremental checkpoint", "checkpoint", newCheckpoint, "count", processedCount)
				}
			} else {
				// Console logging when checkpoint is disabled
				log.Debug("would save checkpoint", "checkpoint", newCheckpoint, "count", processedCount)
			}
		}
	}

	return processedCount, newCheckpoint, nil
}

// CollectAndProcess is a convenience method that collects and processes entries
func (p *Processor) CollectAndProcess(ctx context.Context, checkpoint time.Time, checkpointInterval int) (int, string, error) {
	// Collect new entries
	entries, err := p.CollectNewEntries(ctx, checkpoint)
	if err != nil {
		return 0, "", fmt.Errorf("failed to collect entries: %w", err)
	}

	log.Info("collected new entries", "count", len(entries))

	if len(entries) == 0 {
		return 0, checkpoint.Format(time.RFC3339), nil
	}

	// Process entries
	processedCount, newCheckpoint, err := p.ProcessEntries(ctx, entries, checkpointInterval)
	if err != nil {
		return processedCount, newCheckpoint, fmt.Errorf("failed to process entries: %w", err)
	}

	return processedCount, newCheckpoint, nil
}

// StreamAndProcess processes entries in batches without loading all into memory
// This is more memory-efficient for bulk ingestion of large datasets
func (p *Processor) StreamAndProcess(ctx context.Context, checkpoint time.Time, checkpointInterval int, batchSize int) (int, string, error) {
	bucket := p.gcsClient.Bucket(OSVBucketName)
	obj := bucket.Object(ModifiedCSVFile)

	// Open the CSV file
	reader, err := obj.NewReader(ctx)
	if err != nil {
		return 0, "", fmt.Errorf("failed to open CSV file: %w", err)
	}
	defer reader.Close()

	csvReader := csv.NewReader(reader)
	csvReader.FieldsPerRecord = 2 // Expect 2 fields per record

	var (
		totalProcessed  = 0
		finalCheckpoint = ""
		currentBatch    = make([]osv.Entry, 0, batchSize)
	)

	log.Info("starting streaming processing with deduplication", "batchSize", batchSize)

	for {
		record, err := csvReader.Read()
		if err == io.EOF {
			// Process final batch if any
			if len(currentBatch) > 0 {
				count, chkpt, err := p.ProcessEntries(ctx, currentBatch, checkpointInterval)
				if err != nil {
					return totalProcessed, finalCheckpoint, fmt.Errorf("failed to process final batch: %w", err)
				}
				totalProcessed += count
				if chkpt != "" {
					finalCheckpoint = chkpt
				}
				log.Info("processed final batch", "batchSize", len(currentBatch), "totalProcessed", totalProcessed)
			}
			break
		}
		if err != nil {
			return totalProcessed, finalCheckpoint, fmt.Errorf("failed to read CSV record: %w", err)
		}

		// Parse the modified time
		modifiedTime, err := time.Parse(time.RFC3339, record[0])
		if err != nil {
			log.Info("failed to parse timestamp, skipping", "timestamp", record[0], "error", err)
			continue
		}

		// Check if we've reached the checkpoint (already processed)
		if !modifiedTime.After(checkpoint) {
			log.Debug("reached checkpoint, stopping stream", "modifiedTime", modifiedTime, "checkpoint", checkpoint)
			// Process final batch
			if len(currentBatch) > 0 {
				count, chkpt, err := p.ProcessEntries(ctx, currentBatch, checkpointInterval)
				if err != nil {
					return totalProcessed, finalCheckpoint, fmt.Errorf("failed to process final batch: %w", err)
				}
				totalProcessed += count
				if chkpt != "" {
					finalCheckpoint = chkpt
				}
				log.Info("processed final batch before checkpoint", "batchSize", len(currentBatch), "totalProcessed", totalProcessed)
			}
			break
		}

		// Add to current batch
		currentBatch = append(currentBatch, osv.NewEntry(record[0], record[1]))

		// Process batch when it reaches batchSize
		if len(currentBatch) >= batchSize {
			count, chkpt, err := p.ProcessEntries(ctx, currentBatch, checkpointInterval)
			if err != nil {
				return totalProcessed, finalCheckpoint, fmt.Errorf("failed to process batch: %w", err)
			}
			totalProcessed += count
			if chkpt != "" {
				finalCheckpoint = chkpt
			}
			log.Info("processed batch", "batchSize", len(currentBatch), "totalProcessed", totalProcessed, "totalSkipped")

			// Reset batch
			currentBatch = make([]osv.Entry, 0, batchSize)
		}
	}

	if finalCheckpoint == "" {
		finalCheckpoint = checkpoint.Format(time.RFC3339)
	}

	return totalProcessed, finalCheckpoint, nil
}
