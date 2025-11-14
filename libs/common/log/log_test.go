package log

import (
  "bytes"
  "encoding/json"
  "fmt"
  "io"
  "log/slog"
  "os"
  "os/exec"
  "strings"
  "testing"
)

// captureOutput redirects stderr to capture log output
func captureOutput(f func()) string {
  // Save the original stderr
  old := os.Stderr
  r, w, _ := os.Pipe()
  os.Stderr = w

  // Also redirect the logger to the new stderr
  handler := slog.NewJSONHandler(w, &slog.HandlerOptions{
    Level: slog.LevelDebug,
  })
  logger = slog.New(handler)

  // Execute the function
  f()

  // Close writer and restore stderr
  w.Close()
  os.Stderr = old

  // Read captured output
  var buf bytes.Buffer
  io.Copy(&buf, r)

  // Reinitialize logger with original stderr
  handler = slog.NewJSONHandler(old, &slog.HandlerOptions{
    Level: slog.LevelDebug,
  })
  logger = slog.New(handler)

  return buf.String()
}

func TestDebug(t *testing.T) {
  tests := []struct {
    name     string
    msg      string
    args     []any
    wantMsg  string
    wantKeys map[string]string
  }{
    {
      name:     "simple debug message",
      msg:      "debug message",
      args:     nil,
      wantMsg:  "debug message",
      wantKeys: map[string]string{},
    },
    {
      name:    "debug with key-value pairs",
      msg:     "user action",
      args:    []any{"user_id", "123", "action", "login"},
      wantMsg: "user action",
      wantKeys: map[string]string{
        "user_id": "123",
        "action":  "login",
      },
    },
    {
      name:    "debug with mixed types",
      msg:     "processing complete",
      args:    []any{"count", 42, "success", true},
      wantMsg: "processing complete",
      wantKeys: map[string]string{
        "count":   "42",
        "success": "true",
      },
    },
  }

  for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
      output := captureOutput(func() {
        Debug(tt.msg, tt.args...)
      })

      if output == "" {
        t.Fatal("expected output but got none")
      }

      var logEntry map[string]interface{}
      if err := json.Unmarshal([]byte(output), &logEntry); err != nil {
        t.Fatalf("failed to parse JSON output: %v\nOutput: %s", err, output)
      }

      if level, ok := logEntry["level"].(string); !ok || level != "DEBUG" {
        t.Errorf("expected level=DEBUG, got %v", logEntry["level"])
      }

      if msg, ok := logEntry["msg"].(string); !ok || msg != tt.wantMsg {
        t.Errorf("expected msg=%q, got %v", tt.wantMsg, logEntry["msg"])
      }

      for key, wantVal := range tt.wantKeys {
        gotVal, ok := logEntry[key]
        if !ok {
          t.Errorf("missing key %q in log output", key)
          continue
        }
        // Convert to string for comparison
        gotStr := fmt.Sprintf("%v", gotVal)
        if gotStr != wantVal {
          t.Errorf("for key %q: expected %q, got %q", key, wantVal, gotStr)
        }
      }
    })
  }
}

func TestInfo(t *testing.T) {
  tests := []struct {
    name     string
    msg      string
    args     []any
    wantMsg  string
    wantKeys map[string]interface{}
  }{
    {
      name:     "simple info message",
      msg:      "application started",
      args:     nil,
      wantMsg:  "application started",
      wantKeys: map[string]interface{}{},
    },
    {
      name:    "info with context",
      msg:     "request processed",
      args:    []any{"method", "GET", "path", "/api/users", "status", 200},
      wantMsg: "request processed",
      wantKeys: map[string]interface{}{
        "method": "GET",
        "path":   "/api/users",
        "status": float64(200),
      },
    },
  }

  for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
      output := captureOutput(func() {
        Info(tt.msg, tt.args...)
      })

      if output == "" {
        t.Fatal("expected output but got none")
      }

      var logEntry map[string]interface{}
      if err := json.Unmarshal([]byte(output), &logEntry); err != nil {
        t.Fatalf("failed to parse JSON output: %v", err)
      }

      if level, ok := logEntry["level"].(string); !ok || level != "INFO" {
        t.Errorf("expected level=INFO, got %v", logEntry["level"])
      }

      if msg, ok := logEntry["msg"].(string); !ok || msg != tt.wantMsg {
        t.Errorf("expected msg=%q, got %v", tt.wantMsg, logEntry["msg"])
      }

      for key, wantVal := range tt.wantKeys {
        gotVal, ok := logEntry[key]
        if !ok {
          t.Errorf("missing key %q in log output", key)
          continue
        }
        if gotVal != wantVal {
          t.Errorf("for key %q: expected %v, got %v", key, wantVal, gotVal)
        }
      }
    })
  }
}

func TestFatal(t *testing.T) {
  // Testing Fatal is tricky because it calls os.Exit(1)
  // We need to run it in a subprocess
  if os.Getenv("TEST_FATAL") == "1" {
    Fatal("fatal error occurred", "error_code", "E001")
    return
  }

  // Run the test in a subprocess
  cmd := exec.Command(os.Args[0], "-test.run=TestFatal")
  cmd.Env = append(os.Environ(), "TEST_FATAL=1")

  var stderr bytes.Buffer
  cmd.Stderr = &stderr

  err := cmd.Run()

  // Fatal should cause the process to exit with code 1
  if exitErr, ok := err.(*exec.ExitError); ok {
    if exitErr.ExitCode() != 1 {
      t.Errorf("expected exit code 1, got %d", exitErr.ExitCode())
    }
  } else {
    t.Errorf("expected process to exit with error, got: %v", err)
  }

  // Check that the error was logged
  output := stderr.String()
  if !strings.Contains(output, "fatal error occurred") {
    t.Errorf("expected log to contain 'fatal error occurred', got: %s", output)
  }

  if !strings.Contains(output, "ERROR") {
    t.Errorf("expected log level to be ERROR, got: %s", output)
  }
}

func TestLoggerInitialization(t *testing.T) {
  // Test that the logger is initialized and not nil
  if logger == nil {
    t.Fatal("logger should be initialized but is nil")
  }

  // Test that we can log without panicking
  defer func() {
    if r := recover(); r != nil {
      t.Fatalf("logging panicked: %v", r)
    }
  }()

  output := captureOutput(func() {
    Info("test message")
  })

  if output == "" {
    t.Error("expected logger to produce output")
  }
}

func TestStructuredLogging(t *testing.T) {
  output := captureOutput(func() {
    Info("structured log test",
      "string_field", "value",
      "int_field", 123,
      "bool_field", true,
      "float_field", 3.14,
    )
  })

  var logEntry map[string]interface{}
  if err := json.Unmarshal([]byte(output), &logEntry); err != nil {
    t.Fatalf("failed to parse JSON: %v", err)
  }

  tests := []struct {
    key      string
    wantType string
    wantVal  interface{}
  }{
    {"string_field", "string", "value"},
    {"int_field", "float64", float64(123)},
    {"bool_field", "bool", true},
    {"float_field", "float64", 3.14},
  }

  for _, tt := range tests {
    val, ok := logEntry[tt.key]
    if !ok {
      t.Errorf("missing key %q", tt.key)
      continue
    }

    switch tt.wantType {
    case "string":
      if v, ok := val.(string); !ok || v != tt.wantVal {
        t.Errorf("key %q: expected %v, got %v", tt.key, tt.wantVal, val)
      }
    case "float64":
      if v, ok := val.(float64); !ok || v != tt.wantVal {
        t.Errorf("key %q: expected %v, got %v", tt.key, tt.wantVal, val)
      }
    case "bool":
      if v, ok := val.(bool); !ok || v != tt.wantVal {
        t.Errorf("key %q: expected %v, got %v", tt.key, tt.wantVal, val)
      }
    }
  }
}
