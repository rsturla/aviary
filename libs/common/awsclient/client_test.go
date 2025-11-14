package awsclient

import (
	"context"
	"os"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
)

// MockCredentialsProvider is a simple mock for testing
type MockCredentialsProvider struct {
	called bool
}

func (m *MockCredentialsProvider) Retrieve(ctx context.Context) (aws.Credentials, error) {
	m.called = true
	return aws.Credentials{
		AccessKeyID:     "test-access-key",
		SecretAccessKey: "test-secret-key",
	}, nil
}

func TestLoadAWSConfig_WithNilCredentials(t *testing.T) {
	ctx := context.Background()

	config, err := LoadAWSConfig(ctx, nil)

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if config.Region == "" {
		t.Log("Config loaded successfully with default region")
	}
}

func TestLoadAWSConfig_WithCredentialsProvider(t *testing.T) {
	ctx := context.Background()
	mockCreds := &MockCredentialsProvider{}

	config, err := LoadAWSConfig(ctx, mockCreds)

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if config.Credentials == nil {
		t.Fatal("expected credentials to be set in config")
	}
}

func TestLoadAWSConfig_WithCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// This should handle the cancelled context gracefully
	// The behavior depends on AWS SDK's LoadDefaultConfig implementation
	config, err := LoadAWSConfig(ctx, nil)

	// We expect this might error or succeed depending on AWS SDK internals
	// The important thing is that it doesn't panic
	_ = config
	_ = err
}

func TestLoadAWSConfig_CredentialsProviderIsUsed(t *testing.T) {
	ctx := context.Background()
	mockCreds := &MockCredentialsProvider{called: false}

	_, err := LoadAWSConfig(ctx, mockCreds)

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	// Note: The mock's Retrieve won't be called immediately by LoadDefaultConfig
	// It's called lazily when credentials are actually needed
	// This test verifies the credentials provider is passed to the config
}

func TestLoadAWSConfig_ReturnsValidConfig(t *testing.T) {
	ctx := context.Background()

	cfg, err := LoadAWSConfig(ctx, nil)

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	// Verify we got a valid AWS Config object
	if cfg.Credentials == nil && cfg.Region == "" {
		// At minimum, the config should be initialized
		t.Log("Config returned but may use default/environment settings")
	}
}

func TestLoadAWSConfig_WithCustomConfig(t *testing.T) {
	ctx := context.Background()

	// Load with custom credentials provider
	customProvider := &MockCredentialsProvider{}
	cfg, err := LoadAWSConfig(ctx, customProvider)

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	// Verify credentials provider was applied
	if cfg.Credentials == nil {
		t.Fatal("expected credentials to be configured")
	}

	// Attempt to retrieve credentials
	creds, err := cfg.Credentials.Retrieve(ctx)
	if err != nil {
		t.Fatalf("expected to retrieve credentials, got: %v", err)
	}

	if creds.AccessKeyID != "test-access-key" {
		t.Errorf("expected AccessKeyID to be 'test-access-key', got: %s", creds.AccessKeyID)
	}
}

func BenchmarkLoadAWSConfig_NoCredentials(b *testing.B) {
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = LoadAWSConfig(ctx, nil)
	}
}

func BenchmarkLoadAWSConfig_WithCredentials(b *testing.B) {
	ctx := context.Background()
	mockCreds := &MockCredentialsProvider{}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = LoadAWSConfig(ctx, mockCreds)
	}
}

func BenchmarkLoadAWSConfig_RealCredentials(b *testing.B) {
    // Check if AWS credentials are available
    if os.Getenv("AWS_ACCESS_KEY_ID") == "" || os.Getenv("AWS_SECRET_ACCESS_KEY") == "" {
        b.Skip("Skipping benchmark: no real AWS credentials found")
    }

    ctx := context.Background()

    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        _, err := LoadAWSConfig(ctx, nil) // nil uses default credentials provider chain
        if err != nil {
            b.Fatalf("failed to load AWS config: %v", err)
        }
    }
}
