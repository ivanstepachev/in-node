package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"

	"innode/internal/agent"
	"innode/internal/config"
)

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", "agent.yml", "Path to agent configuration file")
	flag.Parse()

	logger := newLogger("info")
	defer func() {
		recoverAndLog(logger)
	}()

	cfg, usedDefault, err := config.Load(configPath)
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	if usedDefault {
		logger.Warn("config file not found, using defaults", "path", configPath)
	}

	if lvl := cfg.Logging.Level; lvl != "" {
		logger = newLogger(lvl)
	}
	logger = logger.With("server_id", cfg.ServerID)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ag := agent.New(cfg, logger)
	if err := ag.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("agent stopped with error", "error", err)
		os.Exit(1)
	}
}

func newLogger(level string) *slog.Logger {
	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: parseLevel(level),
	})
	return slog.New(handler)
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(level) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func recoverAndLog(logger *slog.Logger) {
	if r := recover(); r != nil {
		logger.Error("panic recovered", "panic", r, "stack", string(debug.Stack()))
	}
}
