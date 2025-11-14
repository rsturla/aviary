package log

import (
  "log/slog"
  "os"
)

var logger *slog.Logger

func init() {
  // Initialize with a default JSON handler
  handler := slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
    Level: slog.LevelDebug,
  })
  logger = slog.New(handler)
}

// Debug logs a debug message with key-value pairs
func Debug(msg string, args ...any) {
  logger.Debug(msg, args...)
}

// Info logs an info message with key-value pairs
func Info(msg string, args ...any) {
  logger.Info(msg, args...)
}

// Fatal logs a fatal message with key-value pairs and exits
func Fatal(msg string, args ...any) {
  logger.Error(msg, args...)
  os.Exit(1)
}
