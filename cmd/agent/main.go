package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"innode/internal/agent"
	"innode/internal/config"
)

const (
	defaultConfigName = "config.yaml"
	publicIPEndpoint  = "https://api.ipify.org"
	publicIPTimeout   = 5 * time.Second
)

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", defaultConfigName, "Path to agent configuration file")
	flag.Parse()

	logger := newLogger("error")
	defer func() {
		recoverAndLog(logger)
	}()

	cfg, usedDefault, err := config.Load(configPath)
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	if usedDefault {
		logger.Error("config file not found, using defaults", "path", configPath)
	}

	if lvl := cfg.Logging.Level; lvl != "" {
		logger = newLogger(lvl)
	}
	serverIP := detectServerIP(logger)
	attrs := []any{"server_id", cfg.ServerID}
	if serverIP != "" {
		attrs = append(attrs, "server_ip", serverIP)
	}
	logger = logger.With(attrs...)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ag := agent.New(cfg, logger, serverIP)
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

func detectServerIP(logger *slog.Logger) string {
	client := &http.Client{Timeout: publicIPTimeout}
	resp, err := client.Get(publicIPEndpoint)
	if err != nil {
		logger.Error("failed to determine public IP", "error", err)
		return ""
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		logger.Error("failed to read public IP response", "error", err)
		return ""
	}

	ip := strings.TrimSpace(string(body))
	if ip == "" {
		logger.Error("public IP response empty")
		return ""
	}
	if net.ParseIP(ip) == nil {
		logger.Error("invalid public IP response", "response", ip)
		return ""
	}
	logger.Debug("detected public IP", "server_ip", ip)
	return ip
}
