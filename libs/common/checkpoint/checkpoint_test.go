package checkpoint

import (
  "testing"
)

func TestNewManager(t *testing.T) {
  tests := []struct {
    name          string
    parameterName string
    defaultValue  string
  }{
    {
      name:          "creates manager with valid parameters",
      parameterName: "/test/checkpoint",
      defaultValue:  "1970-01-01T00:00:00Z",
    },
  }

  for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
      mgr := NewManager(nil, tt.parameterName, tt.defaultValue)
      if mgr == nil {
        t.Fatal("expected non-nil manager")
      }
      if mgr.parameterName != tt.parameterName {
        t.Errorf("expected parameterName %s, got %s", tt.parameterName, mgr.parameterName)
      }
      if mgr.defaultValue != tt.defaultValue {
        t.Errorf("expected defaultValue %s, got %s", tt.defaultValue, mgr.defaultValue)
      }
    })
  }
}
