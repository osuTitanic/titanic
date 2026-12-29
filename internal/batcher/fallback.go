package batcher

import (
	"log/slog"
)

func ErrorFallback[T any](singleWrite func(item T) error, logger *slog.Logger) func(batch []T, err error) {
	return func(batch []T, err error) {
		logger.Warn(
			"Batch insert failed, falling back to single inserts",
			"count", len(batch), "error", err,
		)
		for _, msg := range batch {
			if err := singleWrite(msg); err != nil {
				logger.Warn("Failed to store item", "error", err)
			}
		}
	}
}
