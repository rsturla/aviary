package main

import (
	"context"
	"fmt"

	"github.com/rsturla/aviary/common/log"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/rsturla/aviary/common/awsclient"
	"github.com/rsturla/aviary/common/lambdaconfig"
)

var cfg *config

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
}

func main() {
	lambda.Start(handler)
}

func handler(ctx context.Context, event events.EventBridgeEvent) error {
	fmt.Printf("Hello, world!")
	return nil
}
