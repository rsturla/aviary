package checkpoint

import (
  "context"
  "fmt"

  "github.com/aws/aws-sdk-go-v2/service/ssm"
)

// Manager handles checkpoint storage and retrieval using SSM Parameter Store
type Manager struct {
  client        *ssm.Client
  parameterName string
  defaultValue  string
}

// NewManager creates a new checkpoint manager
func NewManager(client *ssm.Client, parameterName, defaultValue string) *Manager {
  return &Manager{
    client:        client,
    parameterName: parameterName,
    defaultValue:  defaultValue,
  }
}

// Get retrieves the current checkpoint value from SSM Parameter Store
// If the parameter doesn't exist or is nil, returns the default value
func (m *Manager) Get(ctx context.Context) (string, error) {
  input := &ssm.GetParameterInput{
    Name: &m.parameterName,
  }

  result, err := m.client.GetParameter(ctx, input)
  if err != nil {
    // If parameter doesn't exist, return default checkpoint
    return m.defaultValue, nil
  }

  if result.Parameter == nil || result.Parameter.Value == nil {
    return m.defaultValue, nil
  }

  return *result.Parameter.Value, nil
}

// Set updates the checkpoint value in SSM Parameter Store
func (m *Manager) Set(ctx context.Context, value string) error {
  overwrite := true
  input := &ssm.PutParameterInput{
    Name:      &m.parameterName,
    Value:     &value,
    Overwrite: &overwrite,
  }

  _, err := m.client.PutParameter(ctx, input)
  if err != nil {
    return fmt.Errorf("failed to put parameter: %w", err)
  }

  return nil
}
