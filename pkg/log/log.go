// Package log provides structured logging using Zap.
package log

import (
	"context"
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/Tencent/bk-env-governance/pkg/config"
)

// contextKey is a custom type for context keys to avoid collisions
type contextKey string

const (
	// loggerKey is the context key for logger
	loggerKey contextKey = "logger"
)

// Logger defines the logging interface
type Logger interface {
	Debug(msg string, fields ...zap.Field)
	Info(msg string, fields ...zap.Field)
	Warn(msg string, fields ...zap.Field)
	Error(msg string, fields ...zap.Field)
	Fatal(msg string, fields ...zap.Field)
	With(fields ...zap.Field) Logger
	Named(name string) Logger
	Sync() error
	// Underlying 返回底层 *zap.Logger，用于与仍直接依赖 zap 具体类型的组件对接。
	//
	// 项目日志存在两种用法：服务入口及部分 pkg 包接收 Logger 接口（便于测试与替换实现）；
	// 而大量内部组件（插件、client、handler 等）的构造函数参数仍为 *zap.Logger。
	// 在 main 等组装层注入依赖时，若目标组件不接受 Logger 接口，需通过 Underlying() 取出底层实例。
	// TODO: 考虑在未来某个版本能够统一抽象，移除 Underlying 这种“逃生舱口”设计
	Underlying() *zap.Logger
}

// zapLogger wraps zap.Logger to implement Logger interface
type zapLogger struct {
	logger *zap.Logger
}

// New creates a new Logger instance based on configuration
func New(cfg *config.LogConfig) (Logger, error) {
	level, err := zapcore.ParseLevel(cfg.Level)
	if err != nil {
		level = zapcore.InfoLevel
	}

	encoderConfig := zapcore.EncoderConfig{
		TimeKey:        "timestamp",
		LevelKey:       "level",
		NameKey:        "logger",
		CallerKey:      "caller",
		FunctionKey:    zapcore.OmitKey,
		MessageKey:     "message",
		StacktraceKey:  "stacktrace",
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeLevel:    zapcore.LowercaseLevelEncoder,
		EncodeTime:     zapcore.ISO8601TimeEncoder,
		EncodeDuration: zapcore.SecondsDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder,
	}

	var encoder zapcore.Encoder
	if cfg.Format == "console" {
		encoder = zapcore.NewConsoleEncoder(encoderConfig)
	} else {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	}

	var writeSyncer zapcore.WriteSyncer
	if cfg.Output == "stdout" || cfg.Output == "" {
		writeSyncer = zapcore.AddSync(os.Stdout)
	} else {
		file, err := os.OpenFile(cfg.Output, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			return nil, err
		}
		writeSyncer = zapcore.AddSync(file)
	}

	core := zapcore.NewCore(encoder, writeSyncer, level)

	var opts []zap.Option
	if cfg.EnableCaller {
		opts = append(opts, zap.AddCaller(), zap.AddCallerSkip(1))
	}
	if cfg.EnableStacktrace {
		opts = append(opts, zap.AddStacktrace(zapcore.ErrorLevel))
	}

	logger := zap.New(core, opts...)

	return &zapLogger{logger: logger}, nil
}

// NewDevelopment creates a development logger with console output
func NewDevelopment() (Logger, error) {
	logger, err := zap.NewDevelopment()
	if err != nil {
		return nil, err
	}
	return &zapLogger{logger: logger}, nil
}

// NewProduction creates a production logger with JSON output
func NewProduction() (Logger, error) {
	logger, err := zap.NewProduction()
	if err != nil {
		return nil, err
	}
	return &zapLogger{logger: logger}, nil
}

// NewNop creates a no-op logger for testing
func NewNop() Logger {
	return &zapLogger{logger: zap.NewNop()}
}

// Debug logs a message at debug level
func (l *zapLogger) Debug(msg string, fields ...zap.Field) {
	l.logger.Debug(msg, fields...)
}

// Info logs a message at info level
func (l *zapLogger) Info(msg string, fields ...zap.Field) {
	l.logger.Info(msg, fields...)
}

// Warn logs a message at warn level
func (l *zapLogger) Warn(msg string, fields ...zap.Field) {
	l.logger.Warn(msg, fields...)
}

// Error logs a message at error level
func (l *zapLogger) Error(msg string, fields ...zap.Field) {
	l.logger.Error(msg, fields...)
}

// Fatal logs a message at fatal level
func (l *zapLogger) Fatal(msg string, fields ...zap.Field) {
	l.logger.Fatal(msg, fields...)
}

// With creates a child logger with additional fields
func (l *zapLogger) With(fields ...zap.Field) Logger {
	return &zapLogger{logger: l.logger.With(fields...)}
}

// Named creates a named logger
func (l *zapLogger) Named(name string) Logger {
	return &zapLogger{logger: l.logger.Named(name)}
}

// Sync flushes any buffered log entries
func (l *zapLogger) Sync() error {
	return l.logger.Sync()
}

// Underlying 见 Logger.Underlying 注释。
func (l *zapLogger) Underlying() *zap.Logger {
	return l.logger
}

// WithContext returns a context with the logger attached
func WithContext(ctx context.Context, logger Logger) context.Context {
	return context.WithValue(ctx, loggerKey, logger)
}

// FromContext retrieves a logger from the context
// Returns a no-op logger if none is found
func FromContext(ctx context.Context) Logger {
	if logger, ok := ctx.Value(loggerKey).(Logger); ok {
		return logger
	}
	return NewNop()
}

// Field helper functions for common field types
var (
	// String constructs a field with the given key and value
	String = zap.String

	// Int constructs a field with the given key and value
	Int = zap.Int

	// Int64 constructs a field with the given key and value
	Int64 = zap.Int64

	// Uint constructs a field with the given key and value
	Uint = zap.Uint

	// Uint64 constructs a field with the given key and value
	Uint64 = zap.Uint64

	// Float64 constructs a field with the given key and value
	Float64 = zap.Float64

	// Bool constructs a field with the given key and value
	Bool = zap.Bool

	// Error constructs a field with the error
	Error = zap.Error

	// Duration constructs a field with the given key and duration value
	Duration = zap.Duration

	// Time constructs a field with the given key and time value
	Time = zap.Time

	// Any constructs a field with the given key and arbitrary value
	Any = zap.Any
)
