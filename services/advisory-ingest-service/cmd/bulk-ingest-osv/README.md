# OSV Bulk Ingestion Task

## Overview

The OSV Bulk Ingestion task is a standalone Go application that performs the initial bulk load of all OSV (Open Source Vulnerabilities) entries. It reads the entire `modified_id.csv` file from the public GCS bucket, publishes entries to SQS, and initializes the checkpoint in SSM Parameter Store.

This is a **one-time operation** that must run before the incremental osv-poller Lambda function can begin processing updates.

## Purpose

- **Initial Data Load**: Processes all historical OSV vulnerability entries
- **Checkpoint Initialization**: Sets the SSM checkpoint to enable incremental processing
- **Long-Running**: Designed to run without timeout constraints (ECS Task, local execution, etc.)
- **Resumable**: Uses incremental checkpointing (every 100 entries) to support restart after interruption

## How It Works

### High-Level Flow

```
┌─────────────────┐
│  Start Task     │  Triggered manually (ECS, local, etc.)
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│  Load Checkpoint│  Check if bulk load already ran
│  from SSM       │
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│  Stream CSV     │  Read from gs://osv-vulnerabilities/modified_id.csv
│  from GCS       │  Collect ALL entries (or entries > checkpoint if resuming)
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│  Reverse &      │  Process oldest→newest
│  Process Entries│  Publish to SQS
│                 │  Checkpoint every 100 entries
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│  Save Final     │  Update SSM checkpoint
│  Checkpoint     │  Enable incremental poller
└─────────────────┘
```

### Processing Algorithm

1. **Load Checkpoint**
   - Retrieves current checkpoint from SSM
   - If checkpoint ≠ default (`1970-01-01`), warns user (bulk load may have already run)
   - Prompts for confirmation to continue

2. **Collect Entries**
   - Streams CSV from GCS bucket
   - Collects all entries newer than checkpoint into memory
   - For initial bulk load: processes ALL ~600k entries

3. **Reverse Entries**
   - Reverses collected entries to process oldest→newest
   - Ensures checkpoint progresses chronologically

4. **Process & Publish**
   - For each entry (oldest→newest):
     - Publishes to SQS queue
     - Updates checkpoint to current timestamp
     - Saves checkpoint every 100 entries to SSM

5. **Completion**
   - Saves final checkpoint
   - Prints summary statistics

---

## Configuration

### Environment Variables

| Variable | Description | Required | Example |
|----------|-------------|----------|---------|
| `OSV_DEV_CHECKPOINT_SSM_PARAM` | SSM parameter name for storing checkpoint | Yes | `/aviary/osv-dev/checkpoint` |
| `OSV_DEV_SQS_QUEUE_URL` | SQS queue URL for publishing entries | Yes | `https://sqs.us-east-1.amazonaws.com/123456789012/osv-dev-queue` |
| `AWS_REGION` | AWS region | No (default: us-east-1) | `us-east-1` |

### IAM Permissions

The execution role requires:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "ssm:GetParameter",
        "ssm:PutParameter"
      ],
      "Resource": "arn:aws:ssm:*:*:parameter/aviary/osv-dev/checkpoint"
    },
    {
      "Effect": "Allow",
      "Action": [
        "sqs:SendMessage"
      ],
      "Resource": "arn:aws:sqs:*:*:osv-dev-queue"
    }
  ]
}
```

**Note:** No AWS credentials needed for GCS access (public bucket)

---

## Running the Task

### Option 1: Local Execution

**Prerequisites:**
- AWS credentials configured (via `~/.aws/credentials` or environment variables)
- Go 1.25.4+ installed
- Internet access to GCS bucket

**Steps:**

1. Build the application:
   ```bash
   cd /workspaces/aviary/feat/ingest-service/services/advisory-ingest-service
   go build -o bulk-ingest-osv ./cmd/bulk-ingest-osv
   ```

2. Set environment variables:
   ```bash
   export OSV_DEV_CHECKPOINT_SSM_PARAM="/aviary/osv-dev/checkpoint"
   export OSV_DEV_SQS_QUEUE_URL="https://sqs.us-east-1.amazonaws.com/123456789012/osv-dev-queue"
   export AWS_REGION="us-east-1"
   ```

3. Run the application:
   ```bash
   ./bulk-ingest-osv
   ```

**Expected Output:**
```
{"level":"info","msg":"starting OSV bulk ingestion"}
{"level":"info","msg":"loaded checkpoint","checkpoint":"1970-01-01T00:00:00Z"}
{"level":"info","msg":"starting bulk ingestion","fromCheckpoint":"1970-01-01T00:00:00Z"}
{"level":"info","msg":"collected new entries","count":654321}
{"level":"info","msg":"OSV entry published","timestamp":"2020-01-01T00:00:00Z","id":"PyPI/PYSEC-2020-001"}
...
{"level":"debug","msg":"saved incremental checkpoint","checkpoint":"2020-01-05T12:00:00Z","count":100}
...
{"level":"info","msg":"processed entries","count":654321,"newCheckpoint":"2024-12-01T00:00:00Z","duration":"2h15m30s"}
{"level":"info","msg":"updated final checkpoint","checkpoint":"2024-12-01T00:00:00Z"}

=== Bulk Ingestion Complete ===
Processed: 654321 entries
Duration: 2h15m30s
Final checkpoint: 2024-12-01T00:00:00Z
Average: 80.50 entries/second
==============================
```

### Option 2: AWS ECS Task (Recommended for Production)

**Why ECS?**
- No timeout constraints (unlike Lambda's 15-minute max)
- Automatic scaling and retry on failure
- Better logging and monitoring
- Can allocate more CPU/memory for faster processing

**ECS Task Definition Example:**

```json
{
  "family": "osv-bulk-ingest",
  "networkMode": "awsvpc",
  "requiresCompatibilities": ["FARGATE"],
  "cpu": "2048",
  "memory": "4096",
  "containerDefinitions": [
    {
      "name": "bulk-ingest-osv",
      "image": "123456789012.dkr.ecr.us-east-1.amazonaws.com/osv-bulk-ingest:latest",
      "environment": [
        {
          "name": "OSV_DEV_CHECKPOINT_SSM_PARAM",
          "value": "/aviary/osv-dev/checkpoint"
        },
        {
          "name": "OSV_DEV_SQS_QUEUE_URL",
          "value": "https://sqs.us-east-1.amazonaws.com/123456789012/osv-dev-queue"
        },
        {
          "name": "AWS_REGION",
          "value": "us-east-1"
        }
      ],
      "logConfiguration": {
        "logDriver": "awslogs",
        "options": {
          "awslogs-group": "/ecs/osv-bulk-ingest",
          "awslogs-region": "us-east-1",
          "awslogs-stream-prefix": "ecs"
        }
      }
    }
  ],
  "executionRoleArn": "arn:aws:iam::123456789012:role/ecsTaskExecutionRole",
  "taskRoleArn": "arn:aws:iam::123456789012:role/osvBulkIngestTaskRole"
}
```

**Run the task:**
```bash
aws ecs run-task \
  --cluster my-cluster \
  --task-definition osv-bulk-ingest \
  --launch-type FARGATE \
  --network-configuration "awsvpcConfiguration={subnets=[subnet-12345],securityGroups=[sg-12345],assignPublicIp=ENABLED}"
```

### Option 3: AWS Batch Job

Similar to ECS but with better job queue management and automatic retry capabilities.

---

## Performance Expectations

### Initial Bulk Load (All Entries)

**Typical Dataset:**
- Total entries: ~600,000-700,000
- File size: ~50-80 MB (CSV)
- Entry rate: 50-100 entries/second (depends on SQS latency)

**Time Estimates:**

| Entry Count | Processing Time | Notes |
|-------------|----------------|-------|
| 100,000 | ~20-30 minutes | Small ecosystem subset |
| 600,000 | **2-3 hours** | Full dataset (typical) |
| 1,000,000 | 3-5 hours | Future growth |

**Factors affecting performance:**
- SQS send latency (primary bottleneck)
- Network bandwidth to GCS and SQS
- CPU allocated (for JSON marshaling)
- SSM checkpoint write frequency

---

## Operational Considerations

### Resumability

**If the task fails or is interrupted:**

1. Checkpoint is saved every 100 entries
2. On restart, task loads last checkpoint
3. Skips already-processed entries (streams from top until hitting checkpoint)
4. Resumes processing remaining entries

**Example:**
```
Run 1: Process 300,000 entries → crash
Checkpoint saved: 2022-06-15T00:00:00Z

Run 2: Start with checkpoint 2022-06-15T00:00:00Z
Collects entries > 2022-06-15
Processes remaining 300,000 entries
```

### Preventing Duplicate Runs

**Safety Check:**
- On startup, checks if checkpoint ≠ default value
- If already initialized, prompts user for confirmation
- User must type "yes" to continue

**Console Prompt:**
```
WARNING: Checkpoint is not at default value (1970-01-01T00:00:00Z).
Current checkpoint: 2024-01-01T00:00:00Z
This suggests bulk ingestion has already run.
Running again will re-process entries newer than the checkpoint.

Do you want to continue? (yes/no):
```

### Memory Usage

**Collection Phase:**
- Loads all new entries into memory before processing
- Typical: 600k entries × ~100 bytes = ~60 MB
- Recommended: 2-4 GB total memory allocation

**If memory is constrained:**
- Process in batches by manually setting intermediate checkpoints
- Or increase memory allocation

### Error Handling

**SQS Publish Failures:**
- Logged but processing continues
- Failed entries are **not retried** in this run
- Incremental poller will pick up any missed entries later

**GCS Read Failures:**
- Task exits with error
- Checkpoint preserved
- Restart task to retry

**SSM Checkpoint Failures:**
- Logged for incremental checkpoints
- Fatal error for final checkpoint
- May cause re-processing on restart

---

## Monitoring

### CloudWatch Logs

**Key log entries to monitor:**

```
Starting:
{"level":"info","msg":"starting OSV bulk ingestion"}
{"level":"info","msg":"loaded checkpoint","checkpoint":"..."}

Progress:
{"level":"debug","msg":"saved incremental checkpoint","checkpoint":"...","count":100}
{"level":"debug","msg":"saved incremental checkpoint","checkpoint":"...","count":200}

Completion:
{"level":"info","msg":"processed entries","count":654321,"duration":"2h15m30s"}
{"level":"info","msg":"bulk ingestion completed successfully"}
```

**Error indicators:**
```
{"level":"info","msg":"failed to publish to SQS","id":"...","error":"..."}
```

### Metrics to Track

| Metric | Expected Value | Alert On |
|--------|---------------|----------|
| **Duration** | 2-3 hours | > 5 hours |
| **Processed Count** | ~600k-700k | < 500k (incomplete) |
| **SQS Publish Failures** | < 0.1% | > 1% |
| **Average Rate** | 50-100 entries/sec | < 25 entries/sec |

---

## Post-Completion

### Verify Successful Completion

1. **Check final checkpoint:**
   ```bash
   aws ssm get-parameter --name /aviary/osv-dev/checkpoint
   ```
   Expected: Recent timestamp (e.g., `2024-12-01T00:00:00Z`)

2. **Verify SQS messages:**
   ```bash
   aws sqs get-queue-attributes \
     --queue-url https://sqs.us-east-1.amazonaws.com/123456789012/osv-dev-queue \
     --attribute-names ApproximateNumberOfMessages
   ```
   Expected: ~600k+ messages (or being drained by downstream consumers)

3. **Check CloudWatch logs** for completion message

### Enable Incremental Poller

Once bulk ingestion completes successfully:

1. Verify checkpoint is initialized (not `1970-01-01T00:00:00Z`)
2. Enable the osv-poller Lambda function
3. Set up EventBridge schedule (every minute)
4. Monitor Lambda executions

The osv-poller will now detect and process new entries incrementally.

---

## Troubleshooting

### "Checkpoint is not at default value"

**Cause:** Bulk ingestion may have already run

**Solution:**
- Verify with team if bulk load was already completed
- Check checkpoint timestamp to see how recent it is
- If intentionally re-running, type "yes" at prompt
- Consider consequences of re-processing (duplicate SQS messages)

### "failed to create GCS client"

**Cause:** Network connectivity issue

**Solution:**
- Verify internet access (for ECS, ensure public IP or NAT gateway)
- Check security group allows outbound HTTPS (port 443)
- Test GCS access: `curl -I https://storage.googleapis.com/osv-vulnerabilities/modified_id.csv`

### "failed to publish to SQS"

**Cause:** IAM permission or SQS throttling

**Solution:**
- Verify task role has `sqs:SendMessage` permission
- Check SQS queue URL is correct
- Check CloudWatch logs for specific error
- Consider increasing SQS throughput if throttling

### Slow processing (< 25 entries/second)

**Cause:** Network latency or insufficient CPU

**Solution:**
- Increase CPU allocation (ECS/Batch)
- Check network latency to SQS
- Verify not running in constrained environment
- Consider batch SQS publishing (future enhancement)

### Out of memory error

**Cause:** Too many entries collected into memory

**Solution:**
- Increase memory allocation to 4-8 GB
- Or process in batches by setting intermediate checkpoints manually

---

## Comparison with osv-poller Lambda

| Feature | bulk-ingest-osv | osv-poller Lambda |
|---------|----------------|-------------------|
| **Purpose** | Initial bulk load | Incremental updates |
| **Trigger** | Manual (one-time) | Scheduled (every minute) |
| **Runtime** | Hours (2-3h typical) | Seconds (< 5s typical) |
| **Entries** | All (~600k) | Few (0-10 per run) |
| **Checkpoint Interval** | Every 100 entries | Every 10 entries |
| **Timeout** | None | 1 minute |
| **Concurrency** | Single execution | Multiple (throttled to 1) |
| **Resumability** | Yes (checkpoint every 100) | Yes (checkpoint every 10) |
| **Platform** | ECS/Batch/Local | Lambda |

---

## Architecture & Code Sharing

### Shared Components

Both `bulk-ingest-osv` and `osv-poller` use the **same shared logic**:

**`internal/osvprocessor`** package:
- `CollectNewEntries()` - Streams CSV from GCS
- `ProcessEntries()` - Publishes to SQS with checkpointing
- `CollectAndProcess()` - Convenience method combining both

**Benefits:**
- ✅ Single source of truth for processing logic
- ✅ Bug fixes apply to both applications
- ✅ Consistent behavior between bulk and incremental
- ✅ Easier testing and maintenance

**Differences:**
- Checkpoint interval (100 vs 10)
- Bulk ingestion has user confirmation prompt
- Lambda has bulk load prerequisite check

---

## Future Enhancements

- [ ] Batch SQS publishing (10 messages per API call) for faster processing
- [ ] Parallel processing of collected entries
- [ ] Resume from specific timestamp (command-line flag)
- [ ] Dry-run mode (collect but don't publish)
- [ ] Progress bar for local execution
- [ ] Filter by ecosystem (e.g., only PyPI entries)
- [ ] Export collected entries to file (for inspection)

---

## References

- [OSV Poller Lambda Function](../functions/osv-poller/README.md)
- [OSV.dev Documentation](https://osv.dev/)
- [OSV GCS Bucket](https://console.cloud.google.com/storage/browser/osv-vulnerabilities)
- [Aviary Project Documentation](../../../../README.md)
