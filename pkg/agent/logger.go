package agent

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"gopkg.in/natefinch/lumberjack.v2"
)

// LogConfig 日志配置
type LogConfig struct {
	Level      string
	File       string
	MaxSize    int
	MaxBackups int
	MaxAge     int
	Compress   bool
}

// multiHandler 将日志同时分发到多个 slog.Handler（例如全量写文件 + Warn/Error 同步写 stderr 到 journald）
type multiHandler struct {
	handlers []slog.Handler
}

func (m *multiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, h := range m.handlers {
		if h.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (m *multiHandler) Handle(ctx context.Context, r slog.Record) error {
	var firstErr error
	for _, h := range m.handlers {
		if h.Enabled(ctx, r.Level) {
			if err := h.Handle(ctx, r.Clone()); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (m *multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		next[i] = h.WithAttrs(attrs)
	}
	return &multiHandler{handlers: next}
}

func (m *multiHandler) WithGroup(name string) slog.Handler {
	next := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		next[i] = h.WithGroup(name)
	}
	return &multiHandler{handlers: next}
}

// InitLogger 初始化日志系统
func InitLogger(cfg *LogConfig) {
	var level slog.Level
	switch strings.ToLower(cfg.Level) {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	replaceTime := func(groups []string, a slog.Attr) slog.Attr {
		// 格式化时间为更易读的格式
		if a.Key == slog.TimeKey {
			return slog.String(slog.TimeKey, a.Value.Time().Format("2006-01-02 15:04:05.000"))
		}
		return a
	}

	var handler slog.Handler

	// 如果配置了日志文件，全量日志写入滚动文件，同时将 Warn 及以上同步输出到 stderr（便于 journalctl 直接观测异常）
	if cfg.File != "" {
		fileWriter := &lumberjack.Logger{
			Filename:   cfg.File,
			MaxSize:    cfg.MaxSize,    // MB
			MaxBackups: cfg.MaxBackups, // 保留的旧日志文件数
			MaxAge:     cfg.MaxAge,     // 天数
			Compress:   cfg.Compress,   // 是否压缩
		}
		fileHandler := slog.NewTextHandler(fileWriter, &slog.HandlerOptions{
			Level:       level,
			ReplaceAttr: replaceTime,
		})
		stderrLevel := slog.LevelWarn
		if level > stderrLevel {
			stderrLevel = level
		}
		stderrHandler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
			Level:       stderrLevel,
			ReplaceAttr: replaceTime,
		})
		handler = &multiHandler{handlers: []slog.Handler{fileHandler, stderrHandler}}
	} else {
		handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level:       level,
			ReplaceAttr: replaceTime,
		})
	}

	logger := slog.New(handler)
	slog.SetDefault(logger)
}
