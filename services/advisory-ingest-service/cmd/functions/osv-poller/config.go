package main

type Config struct {
	OSVDevTableName          string `env:"OSV_DEV_TABLE_NAME,required"`
	OSVDevCheckpointSSMParam string `env:"OSV_DEV_CHECKPOINT_SSM_PARAM,required"`
	OSVDevApiQueryURL        string `env:"OSV_DEV_API_QUERY_URL,required"`
	OSVDevSQSQueueURL        string `env:"OSV_DEV_SQS_QUEUE_URL,required"`
}
