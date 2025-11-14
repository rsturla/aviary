# OSV Poller Lambda Function

## Overview

The OSV Poller is a Lambda function that continuously polls the [OSV (Open Source Vulnerabilities)](https://osv.dev) database for new vulnerability entries. It reads from the public GCS bucket (`gs://osv-vulnerabilities/modified_id.csv`), identifies new entries since the last run, and publishes them to an SQS queue for downstream processing.

## Purpose

- **Near Real-Time Updates**: Designed to run every minute to detect and process new vulnerability entries quickly
- **Efficient Processing**: Streams only new entries from GCS, minimizing bandwidth and memory usage
- **Resumable**: Uses frequent checkpointing to resume processing if Lambda times out with many new entries
- **Decoupled Architecture**: Publishes to SQS for asynchronous downstream processing

## How It Works

### High-Level Flow

```
┌─────────────────┐
│  EventBridge    │  Triggers every minute
│   Schedule      │
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│  OSV Poller     │  1. Load checkpoint from SSM
│   Lambda        │  2. Stream CSV from GCS
│                 │  3. Collect new entries
└────────┬────────┘  4. Process oldest→newest
         │          5. Publish to SQS
         ├──────────────────────────┐
         ▼                          ▼
┌─────────────────┐        ┌─────────────────┐
│  SQS Queue      │        │  SSM Parameter  │
│  (OSV Entries)  │        │  (Checkpoint)   │
└─────────────────┘        └─────────────────┘
```

### Detailed Algorithm

#### 1. **Load Checkpoint**

- Retrieves the last processed timestamp from SSM Parameter Store
- Checkpoint represents: _"All entries up to and including this timestamp have been fully processed"_
- Example: `2024-01-01T00:00:00Z`

#### 2. **Validate Prerequisites**

- Errors if checkpoint is still at default value (`1970-01-01T00:00:00Z`)
- Ensures bulk ingestion has completed before running incremental updates

#### 3. **Stream & Collect New Entries**

```
GCS File (gs://osv-vulnerabilities/modified_id.csv):
┌────────────────────────────────────────────┐
│ 2024-01-05T...,PyPI/PYSEC-2024-005  ← NEW  │
│ 2024-01-04T...,Go/GO-2024-001       ← NEW  │
│ 2024-01-03T...,npm/NPM-2024-123     ← NEW  │
│ 2024-01-01T...,Maven/...  ← CHECKPOINT     │
│ 2023-12-31T...,PyPI/...   ← SKIP           │
└────────────────────────────────────────────┘
         │
         ▼
   Collect entries > checkpoint
   Stop when hitting checkpoint
```

- Opens streaming reader to GCS bucket (public, no auth needed)
- Reads CSV line-by-line from top (newest entries first)
- For each entry:
  - Parse timestamp
  - If timestamp > checkpoint → collect into memory
  - If timestamp ≤ checkpoint → **STOP streaming** (caught up)
- Memory-efficient: Only loads NEW entries, not entire file

#### 4. **Reverse Entries (Oldest-First)**

```
Collected:  [2024-01-05, 2024-01-04, 2024-01-03]  (newest→oldest)
            ↓
Reversed:   [2024-01-03, 2024-01-04, 2024-01-05]  (oldest→newest)
```

- Reverses in-memory slice so oldest entry is first
- Enables chronological checkpoint progression

#### 5. **Process & Publish to SQS**

```go
For each entry (oldest→newest):
  1. Publish JSON to SQS: {"timestamp":"...", "id":"..."}
  2. Update checkpoint to current timestamp
  3. Every 10 entries: Save checkpoint to SSM
```

**Incremental Checkpointing:**

- Saves progress every 10 entries
- If Lambda times out → resumes from last saved checkpoint
- Prevents re-processing entries
- Frequent checkpoints ensure minimal loss on timeout (max 10 entries re-processed)

#### 6. **Final Checkpoint Update**

- Saves final checkpoint to SSM
- Next run will start from this point

---

## Message Format

Each SQS message contains a JSON-encoded OSV entry:

```json
{
  "timestamp": "2024-01-05T00:00:00Z",
  "id": "PyPI/PYSEC-2024-005"
}
```

**Fields:**

- `timestamp`: ISO 8601 timestamp when the vulnerability was last modified
- `id`: OSV vulnerability identifier in format `<ecosystem>/<id>` (e.g., `PyPI/PYSEC-2024-005`)

---

## Configuration

### Environment Variables

| Variable                       | Description                               | Required | Example                                                          |
| ------------------------------ | ----------------------------------------- | -------- | ---------------------------------------------------------------- |
| `OSV_DEV_CHECKPOINT_SSM_PARAM` | SSM parameter name for storing checkpoint | Yes      | `/aviary/osv-dev/checkpoint`                                     |
| `OSV_DEV_SQS_QUEUE_URL`        | SQS queue URL for publishing entries      | Yes      | `https://sqs.us-east-1.amazonaws.com/123456789012/osv-dev-queue` |
| `OSV_DEV_TABLE_NAME`           | DynamoDB table name (future use)          | Yes      | `osv-dev-vulnerabilities`                                        |
| `OSV_DEV_API_QUERY_URL`        | OSV API query URL (future use)            | Yes      | `https://api.osv.dev/v1/query`                                   |

### IAM Permissions

The Lambda execution role requires:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": ["ssm:GetParameter", "ssm:PutParameter"],
      "Resource": "arn:aws:ssm:*:*:parameter/aviary/osv-dev/checkpoint"
    },
    {
      "Effect": "Allow",
      "Action": ["sqs:SendMessage"],
      "Resource": "arn:aws:sqs:*:*:osv-dev-queue"
    }
  ]
}
```

**Note:** No AWS credentials needed for GCS access (public bucket)

---

## Prerequisites

### Bulk Ingestion Required

This function is designed for **incremental updates only**. Before enabling this Lambda:

1. **Run bulk ingestion task** to:

   - Process all historical OSV entries
   - Initialize the SSM checkpoint to a valid timestamp

2. **Verify checkpoint**: Ensure SSM parameter is NOT `1970-01-01T00:00:00Z`

If bulk load hasn't run, the Lambda will error with:

```
bulk load has not been completed: checkpoint is still at default value 1970-01-01T00:00:00Z.
Please run the bulk ingestion task first
```

---

## Deployment

### Build

```bash
cd /workspaces/aviary/feat/ingest-service/services/advisory-ingest-service
go build -o bootstrap ./cmd/functions/osv-poller
zip osv-poller.zip bootstrap
```

### Lambda Configuration Recommendations

| Setting                  | Recommended Value    | Notes                                         |
| ------------------------ | -------------------- | --------------------------------------------- |
| **Memory**               | 512 MB - 1024 MB     | Higher memory = faster processing             |
| **Timeout**              | 1 minute             | Quick execution for near real-time processing |
| **Trigger**              | EventBridge Schedule | Run every minute                              |
| **Architecture**         | arm64                | Cost-effective for this workload              |
| **Runtime**              | provided.al2023      | Custom Go runtime                             |
| **Reserved Concurrency** | 1                    | Prevents overlapping executions               |

### Trigger Setup

**EventBridge Rule (Every Minute):**

```json
{
  "ScheduleExpression": "rate(1 minute)",
  "State": "ENABLED",
  "Targets": [
    {
      "Arn": "arn:aws:lambda:us-east-1:123456789012:function:osv-poller",
      "Id": "osv-poller-every-minute"
    }
  ]
}
```

**Note on Concurrency:**

- Set Reserved Concurrency to 1 to prevent overlapping executions
- If an invocation runs longer than 1 minute, the next scheduled invocation will be throttled
- This is intentional: we want sequential processing to maintain checkpoint integrity

---

## Operational Considerations

### Normal Operation

**Typical minute-based run:**

- New entries: 0-10 per minute (most runs will find 0)
- Execution time: < 2 seconds (when no new entries), < 5 seconds (with new entries)
- Memory usage: < 100 MB
- Cost: ~43,200 invocations/month × minimal duration = still within reasonable limits

**Logs to expect (no new entries):**

```json
{"level":"info","msg":"starting OSV poller"}
{"level":"info","msg":"loaded checkpoint","checkpoint":"2024-01-05T12:30:00Z"}
{"level":"info","msg":"collected new entries","count":0}
{"level":"info","msg":"no new entries to process"}
```

**Logs to expect (with new entries):**

```json
{"level":"info","msg":"starting OSV poller"}
{"level":"info","msg":"loaded checkpoint","checkpoint":"2024-01-05T12:30:00Z"}
{"level":"info","msg":"collected new entries","count":3}
{"level":"info","msg":"OSV entry published","timestamp":"2024-01-05T12:31:00Z","id":"PyPI/PYSEC-2024-100"}
{"level":"info","msg":"OSV entry published","timestamp":"2024-01-05T12:32:00Z","id":"Go/GO-2024-050"}
{"level":"info","msg":"OSV entry published","timestamp":"2024-01-05T12:33:00Z","id":"npm/NPM-2024-200"}
{"level":"info","msg":"processed entries","count":3,"newCheckpoint":"2024-01-05T12:33:00Z"}
{"level":"info","msg":"updated checkpoint","checkpoint":"2024-01-05T12:33:00Z"}
```

### Large Backlog Scenario

**If OSV adds many entries (e.g., 1,000+):**

With 1-minute timeout and frequent checkpointing, the function handles backlogs gracefully:

1. **Minute 1:**

   - Collects all 1,000 new entries into memory
   - Processes first ~100-200 entries (depends on SQS latency)
   - Saves checkpoint at entries 10, 20, 30... 190
   - Times out at 1 minute → checkpoint saved to entry 190

2. **Minute 2:**

   - Loads checkpoint (entry 190)
   - Streams from GCS top, skips first 190 entries
   - Collects remaining 810 entries
   - Processes next ~100-200 entries
   - Times out → checkpoint saved to entry 380

3. **Continues until complete** (5-10 minutes total for 1,000 entries)

**Key benefits of minute-based + frequent checkpoints:**

- ✅ Low latency: New entries appear in SQS within 1-2 minutes
- ✅ Resilient: Max 10 entries re-processed on timeout
- ✅ Predictable: Each run processes a bounded number of entries
- ✅ No manual intervention needed

**Memory considerations:**

- If 10,000+ new entries → collection phase may use significant memory
- Worst case: 10k entries × 100 bytes = ~1 MB (well within limits)
- If 100,000+ entries → consider increasing memory or running bulk ingestion

### Error Handling

**SQS Publish Failures:**

- Logged but processing continues
- Entry checkpoint still advances
- Failed entries are **not retried** (improves resilience)
- Consider implementing DLQ monitoring

**GCS Read Failures:**

- Function errors out
- Checkpoint remains unchanged
- Next invocation will retry from same point

**SSM Checkpoint Failures:**

- Incremental saves: Logged, processing continues
- Final save: Function errors out
- Risk of re-processing entries on next invocation

---

## Monitoring & Alerts

### Key Metrics

| Metric                                 | Alert Threshold      | Meaning                                                  |
| -------------------------------------- | -------------------- | -------------------------------------------------------- |
| **Duration**                           | > 50 seconds         | Approaching timeout, large backlog                       |
| **Errors**                             | > 5 per hour         | Configuration or permission issue                        |
| **Invocations**                        | < 50 per hour        | Trigger not firing correctly                             |
| **Throttles**                          | > 10 per hour        | Previous execution still running (expected occasionally) |
| **ProcessedCount** (custom log metric) | > 100 per invocation | Unusually large backlog                                  |

### CloudWatch Logs Insights Queries

**Count processed entries per hour:**

```sql
fields @timestamp, processedCount
| filter msg = "processed entries"
| stats sum(processedCount) as total by bin(@timestamp, 1h)
```

**See runs with no new entries (verify polling is working):**

```sql
fields @timestamp
| filter msg = "no new entries to process"
| stats count() by bin(@timestamp, 1h)
```

**Find SQS publish failures:**

```sql
fields @timestamp, id, error
| filter msg = "failed to publish to SQS"
| sort @timestamp desc
```

---

## Architecture & Design Decisions

### Why Collect Then Reverse?

**Alternative considered:** Process newest-first directly

- **Problem:** Checkpoint would move backward chronologically
- **Impact:** Can't resume on timeout (would re-process all entries)

**Chosen approach:** Collect → reverse → process oldest-first

- ✅ Checkpoint moves forward chronologically
- ✅ Resumable on timeout
- ✅ Clear semantics: "everything ≤ checkpoint is done"
- ⚠️ Requires loading new entries into memory

### Why Not Use Line Offsets?

**Alternative:** Track line number instead of timestamp

- **Problem:** File is constantly updated, line numbers change
- **Impact:** Offset becomes invalid after OSV adds new entries

**Chosen approach:** Timestamp-based checkpointing

- ✅ Timestamps never change
- ✅ Works with dynamic file updates
- ✅ Human-readable checkpoint value

### Why Incremental-Only?

**Alternative:** Support both bulk and incremental in same function

- **Problem:** Bulk load with 600k+ entries would require many sequential invocations
- **Impact:** Re-processing overhead, complex resume logic, high cost

**Chosen approach:** Separate bulk ingestion task

- ✅ Bulk load: One-time ECS/Batch job (no timeout, parallel processing)
- ✅ Incremental: Minute-based Lambda (near real-time, cost-effective)
- ✅ Clear separation of concerns

### Why Every Minute?

**Alternative:** Run less frequently (hourly, daily)

- **Problem:** Higher latency for vulnerability detection
- **Impact:** Delayed security response

**Chosen approach:** Every minute

- ✅ Near real-time: Vulnerabilities detected within 1-2 minutes
- ✅ Small batches: Most runs process 0-10 entries (fast, cheap)
- ✅ Graceful backlog handling: Large spikes processed over several minutes
- ⚠️ Higher invocation count, but duration is minimal when no new entries

### Why Checkpoint Every 10 Entries?

**Alternative:** Checkpoint every 100 or 1000 entries

- **Problem:** More re-processing on timeout
- **Impact:** Wasted SQS publishes, higher cost

**Alternative:** Checkpoint every entry

- **Problem:** Excessive SSM API calls
- **Impact:** Higher latency, SSM throttling risk, higher cost

**Chosen approach:** Every 10 entries

- ✅ Balance: Minimal re-processing (max 10 entries) vs API calls
- ✅ Fast recovery: Resume quickly after timeout
- ✅ Cost-effective: ~1 SSM write per 10 entries processed

---

## Dependencies

### External Dependencies

- **`cloud.google.com/go/storage`** - GCS client for reading CSV
- **`github.com/aws/aws-sdk-go-v2/service/sqs`** - AWS SQS SDK
- **`github.com/aws/aws-sdk-go-v2/service/ssm`** - AWS SSM SDK
- **`github.com/aws/aws-lambda-go`** - Lambda runtime

---

## Troubleshooting

### "bulk load has not been completed"

**Cause:** SSM checkpoint is at default value `1970-01-01T00:00:00Z`

**Solution:**

1. Run the bulk ingestion task first
2. Verify SSM parameter contains valid timestamp:
   ```bash
   aws ssm get-parameter --name /aviary/osv-dev/checkpoint
   ```

### "failed to open CSV file"

**Cause:** Network issue or GCS bucket access problem

**Solution:**

1. Verify Lambda has internet access (VPC configuration)
2. Check GCS bucket is accessible: `gs://osv-vulnerabilities/modified_id.csv`
3. Check Lambda logs for detailed error

### High memory usage

**Cause:** Large number of new entries being collected

**Solution:**

1. Increase Lambda memory allocation
2. Run more frequently to reduce backlog size
3. Consider running one-time bulk ingestion for large backlogs

### Entries being re-processed

**Cause:** Checkpoint not being saved properly

**Solution:**

1. Verify Lambda has `ssm:PutParameter` permission
2. Check CloudWatch logs for checkpoint save errors
3. Verify SSM parameter allows overwrites

---

## Future Enhancements

- [ ] Add CloudWatch custom metrics for processed entry count
- [ ] Implement SQS batch publishing (reduce API calls)
- [ ] Add DynamoDB tracking for processed entry IDs (deduplication)
- [ ] Support for filtering by ecosystem (e.g., only PyPI entries)
- [ ] Parallel processing of collected entries
- [ ] Integration with OSV API for fetching full vulnerability details

---

## References

- [OSV.dev Documentation](https://osv.dev/)
- [OSV Schema](https://ossf.github.io/osv-schema/)
- [OSV GCS Bucket](https://console.cloud.google.com/storage/browser/osv-vulnerabilities)
- [Aviary Project Documentation](../../../../README.md)
