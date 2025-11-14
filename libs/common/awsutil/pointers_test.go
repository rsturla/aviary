package awsutil

import "testing"

func TestStringPtr(t *testing.T) {
  tests := []struct {
    name  string
    input string
  }{
    {name: "empty string", input: ""},
    {name: "non-empty string", input: "test"},
  }

  for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
      result := StringPtr(tt.input)
      if result == nil {
        t.Fatal("expected non-nil pointer")
      }
      if *result != tt.input {
        t.Errorf("expected %s, got %s", tt.input, *result)
      }
    })
  }
}

func TestBoolPtr(t *testing.T) {
  tests := []struct {
    name  string
    input bool
  }{
    {name: "true", input: true},
    {name: "false", input: false},
  }

  for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
      result := BoolPtr(tt.input)
      if result == nil {
        t.Fatal("expected non-nil pointer")
      }
      if *result != tt.input {
        t.Errorf("expected %v, got %v", tt.input, *result)
      }
    })
  }
}

func TestInt32Ptr(t *testing.T) {
  tests := []struct {
    name  string
    input int32
  }{
    {name: "zero", input: 0},
    {name: "positive", input: 42},
    {name: "negative", input: -42},
  }

  for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
      result := Int32Ptr(tt.input)
      if result == nil {
        t.Fatal("expected non-nil pointer")
      }
      if *result != tt.input {
        t.Errorf("expected %d, got %d", tt.input, *result)
      }
    })
  }
}

func TestInt64Ptr(t *testing.T) {
  tests := []struct {
    name  string
    input int64
  }{
    {name: "zero", input: 0},
    {name: "positive", input: 42},
    {name: "negative", input: -42},
  }

  for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
      result := Int64Ptr(tt.input)
      if result == nil {
        t.Fatal("expected non-nil pointer")
      }
      if *result != tt.input {
        t.Errorf("expected %d, got %d", tt.input, *result)
      }
    })
  }
}
