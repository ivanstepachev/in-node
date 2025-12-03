package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"innode/internal/collectors"
	"innode/internal/config"
	"innode/internal/util"
)

const (
	httpTimeout         = 5 * time.Second
	postWarningDuration = 100 * time.Millisecond
	retryDelay          = 500 * time.Millisecond
	maxRetries          = 3
)

// MetricsPayload matches the backend contract.
type MetricsPayload struct {
	ServerID     string  `json:"server_id"`
	ServerIP     string  `json:"server_ip"`
	CPUIdle      float64 `json:"cpu_idle"`
	BandwidthIn  float64 `json:"bw_in_mbps"`
	BandwidthOut float64 `json:"bw_out_mbps"`
	SoftIRQLoad  float64 `json:"softirq_load"`
	Timestamp    int64   `json:"timestamp"`
}

// Agent orchestrates collectors and metric delivery.
type Agent struct {
	cfg      config.Config
	logger   *slog.Logger
	cpu      *collectors.CPUCollector
	network  *collectors.NetworkCollector
	softirq  *collectors.SoftIRQCollector
	client   *http.Client
	endpoint string
	interval time.Duration
	serverIP string
}

func New(cfg config.Config, logger *slog.Logger, serverIP string) *Agent {
	baseURL := strings.TrimSuffix(cfg.BackendURL, "/")
	endpoint := baseURL + "/agent/metrics"

	return &Agent{
		cfg:      cfg,
		logger:   logger,
		cpu:      collectors.NewCPUCollector(logger),
		network:  collectors.NewNetworkCollector(logger, cfg.Network.CollectBandwidth, cfg.Network.SkipInterfaces),
		softirq:  collectors.NewSoftIRQCollector(logger),
		client:   &http.Client{Timeout: httpTimeout},
		endpoint: endpoint,
		interval: cfg.Interval,
		serverIP: serverIP,
	}
}

// Run starts the metric collection loop until the context is cancelled.
func (a *Agent) Run(ctx context.Context) error {
	a.logger.Debug("Agent started", "interval", a.interval)
	ticker := time.NewTicker(a.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			a.logger.Debug("Agent stopped")
			return nil
		case <-ticker.C:
			a.runOnce(ctx)
		}
	}
}

func (a *Agent) runOnce(ctx context.Context) {
	payload, ready, err := a.collectMetrics()
	if err != nil {
		if errors.Is(err, collectors.ErrNotReady) {
			a.logger.Debug("collector warming up")
			return
		}
		a.logger.Error("metrics collection failed", "error", err)
		return
	}
	if !ready {
		return
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		a.logger.Error("marshal payload", "error", err)
		return
	}

	if err := a.sendWithRetry(ctx, payloadBytes); err != nil {
		a.logger.Error("metrics delivery failed", "error", err)
	}
}

func (a *Agent) collectMetrics() (MetricsPayload, bool, error) {
	var payload MetricsPayload

	cpuIdle, err := a.cpu.Sample()
	if err != nil {
		return payload, false, err
	}

	bwIn, bwOut, err := a.network.Sample(a.interval)
	if err != nil {
		return payload, false, err
	}

	softirqLoad, err := a.softirq.Sample(a.interval)
	if err != nil {
		return payload, false, err
	}

	cpuIdle = util.Round(cpuIdle, 1)
	bwIn = util.Round(bwIn, 2)
	bwOut = util.Round(bwOut, 2)
	softirqLoad = util.Round(softirqLoad, 1)

	payload = MetricsPayload{
		ServerID:     a.cfg.ServerID,
		ServerIP:     a.serverIP,
		CPUIdle:      cpuIdle,
		BandwidthIn:  bwIn,
		BandwidthOut: bwOut,
		SoftIRQLoad:  softirqLoad,
		Timestamp:    time.Now().UTC().Unix(),
	}
	return payload, true, nil
}

func (a *Agent) sendWithRetry(ctx context.Context, payload []byte) error {
	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint, bytes.NewReader(payload))
		if err != nil {
			return fmt.Errorf("build request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")

		start := time.Now()
		resp, err := a.client.Do(req)
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}

		if err == nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if duration := time.Since(start); duration > postWarningDuration {
				a.logger.Debug("slow metrics POST", "duration", duration)
			} else {
				a.logger.Debug("metrics sent", "attempt", attempt)
			}
			return nil
		}

		if err == nil {
			err = fmt.Errorf("unexpected status %d", resp.StatusCode)
		}
		lastErr = err
		a.logger.Debug("metrics POST attempt failed", "attempt", attempt, "error", err)

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retryDelay):
		}
	}
	return lastErr
}
