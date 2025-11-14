package main

type Config struct {
	OSVDevCheckpointSSMParam string `env:"OSV_DEV_CHECKPOINT_SSM_PARAM,required"`
	OSVDevSQSQueueURL        string `env:"OSV_DEV_SQS_QUEUE_URL,required"`
	AWSRegion                string `env:"AWS_REGION" envDefault:"us-east-1"`
}
