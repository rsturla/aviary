package log

import (
  "io"
  "log/slog"
  "os"
  "testing"
)

// setupBenchLogger configures logger to discard output for benchmarking
func setupBenchLogger() func() {
  oldLogger := logger
  handler := slog.NewJSONHandler(io.Discard, &slog.HandlerOptions{
    Level: slog.LevelDebug,
  })
  logger = slog.New(handler)

  return func() {
    logger = oldLogger
  }
}

// BenchmarkLogLevels benchmarks different log levels with varying arguments
func BenchmarkLogLevels(b *testing.B) {
  tests := []struct {
    name string
    fn   func(string, ...any)
    msg  string
    args []any
  }{
    {
      name: "Debug/NoArgs",
      fn:   Debug,
      msg:  "benchmark message",
      args: nil,
    },
    {
      name: "Debug/SingleKeyValue",
      fn:   Debug,
      msg:  "benchmark message",
      args: []any{"key", "value"},
    },
    {
      name: "Debug/MultipleKeyValues",
      fn:   Debug,
      msg:  "benchmark message",
      args: []any{"user_id", "12345", "action", "login", "ip", "192.168.1.1", "timestamp", 1234567890},
    },
    {
      name: "Info/NoArgs",
      fn:   Info,
      msg:  "benchmark message",
      args: nil,
    },
    {
      name: "Info/SingleKeyValue",
      fn:   Info,
      msg:  "benchmark message",
      args: []any{"key", "value"},
    },
    {
      name: "Info/MultipleKeyValues",
      fn:   Info,
      msg:  "benchmark message",
      args: []any{"method", "GET", "path", "/api/users", "status", 200, "duration_ms", 42},
    },
  }

  for _, tt := range tests {
    b.Run(tt.name, func(b *testing.B) {
      cleanup := setupBenchLogger()
      defer cleanup()

      b.ResetTimer()
      for i := 0; i < b.N; i++ {
        tt.fn(tt.msg, tt.args...)
      }
    })
  }
}

// BenchmarkKeyValuePairs benchmarks Debug with varying numbers of key-value pairs
func BenchmarkKeyValuePairs(b *testing.B) {
  tests := []struct {
    name string
    args []any
  }{
    {
      name: "2_pairs",
      args: []any{"k1", "v1"},
    },
    {
      name: "4_pairs",
      args: []any{"k1", "v1", "k2", "v2"},
    },
    {
      name: "8_pairs",
      args: []any{"k1", "v1", "k2", "v2", "k3", "v3", "k4", "v4"},
    },
    {
      name: "16_pairs",
      args: []any{"k1", "v1", "k2", "v2", "k3", "v3", "k4", "v4", "k5", "v5", "k6", "v6", "k7", "v7", "k8", "v8"},
    },
  }

  for _, tt := range tests {
    b.Run(tt.name, func(b *testing.B) {
      cleanup := setupBenchLogger()
      defer cleanup()

      b.ResetTimer()
      for i := 0; i < b.N; i++ {
        Debug("message", tt.args...)
      }
    })
  }
}

// BenchmarkDataTypes benchmarks Debug with different value types
func BenchmarkDataTypes(b *testing.B) {
  tests := []struct {
    name string
    args []any
  }{
    {
      name: "AllStrings",
      args: []any{"k1", "v1", "k2", "v2", "k3", "v3", "k4", "v4"},
    },
    {
      name: "AllInts",
      args: []any{"k1", 1, "k2", 2, "k3", 3, "k4", 4},
    },
    {
      name: "MixedTypes",
      args: []any{"string", "value", "int", 42, "float", 3.14, "bool", true},
    },
  }

  for _, tt := range tests {
    b.Run(tt.name, func(b *testing.B) {
      cleanup := setupBenchLogger()
      defer cleanup()

      b.ResetTimer()
      for i := 0; i < b.N; i++ {
        Debug("message", tt.args...)
      }
    })
  }
}

// BenchmarkParallel benchmarks concurrent logging
func BenchmarkParallel(b *testing.B) {
  tests := []struct {
    name string
    fn   func(string, ...any)
    msg  string
    args []any
  }{
    {
      name: "Debug",
      fn:   Debug,
      msg:  "parallel message",
      args: []any{"worker_id", 1},
    },
    {
      name: "Info",
      fn:   Info,
      msg:  "parallel message",
      args: []any{"worker_id", 1},
    },
  }

  for _, tt := range tests {
    b.Run(tt.name, func(b *testing.B) {
      cleanup := setupBenchLogger()
      defer cleanup()

      b.ResetTimer()
      b.RunParallel(func(pb *testing.PB) {
        for pb.Next() {
          tt.fn(tt.msg, tt.args...)
        }
      })
    })
  }
}

// BenchmarkLoggerInit benchmarks logger initialization
func BenchmarkLoggerInit(b *testing.B) {
  b.ResetTimer()
  for i := 0; i < b.N; i++ {
    handler := slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
      Level: slog.LevelDebug,
    })
    _ = slog.New(handler)
  }
}
