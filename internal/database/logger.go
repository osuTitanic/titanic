package database

import (
	"context"
	"errors"
	"log/slog"
	"time"

	gormLogger "gorm.io/gorm/logger"
)

type GormLogger struct {
	gormLogger.Interface
	logger *slog.Logger
}

func NewGormLogger() *GormLogger {
	return &GormLogger{
		logger: slog.Default().With("component", "database"),
	}
}

func (l *GormLogger) LogMode(level gormLogger.LogLevel) gormLogger.Interface {
	return l
}

func (l *GormLogger) Info(ctx context.Context, msg string, data ...any) {
	l.logger.Info(msg, data...)
}

func (l *GormLogger) Warn(ctx context.Context, msg string, data ...any) {
	l.logger.Warn(msg, data...)
}

func (l *GormLogger) Error(ctx context.Context, msg string, data ...any) {
	l.logger.Error(msg, data...)
}

func (l *GormLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	level := slog.LevelDebug
	if err != nil && !errors.Is(err, gormLogger.ErrRecordNotFound) {
		level = slog.LevelError
	}

	if !l.logger.Enabled(ctx, level) {
		return
	}

	elapsed := time.Since(begin)
	sql, rows := fc()

	attrs := []slog.Attr{
		slog.Duration("elapsed", elapsed),
		slog.Int64("rows", rows),
		slog.String("sql", sql),
	}

	if err != nil {
		attrs = append(attrs, slog.Any("error", err))
	}

	l.logger.LogAttrs(ctx, level, "Trace", attrs...)
}
