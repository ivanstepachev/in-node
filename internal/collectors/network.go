package collectors

import (
	"bufio"
	"bytes"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"innode/internal/util"
)

// NetworkCollector estimates inbound/outbound bandwidth in Mbps using deltas
// from /proc/net/dev.
type NetworkCollector struct {
	logger      *slog.Logger
	collect     bool
	mu          sync.Mutex
	prevRXBytes uint64
	prevTXBytes uint64
	prevSample  time.Time
	ready       bool
	skipRules   []string
}

func NewNetworkCollector(logger *slog.Logger, collect bool, skip []string) *NetworkCollector {
	return &NetworkCollector{
		logger:    logger,
		collect:   collect,
		skipRules: skip,
	}
}

// Sample returns inbound/outbound bandwidth in Mbps.
func (n *NetworkCollector) Sample(interval time.Duration) (float64, float64, error) {
	if !n.collect {
		return 0, 0, nil
	}

	n.mu.Lock()
	defer n.mu.Unlock()

	data, err := util.ReadFileWithWarning("/proc/net/dev", n.logger)
	if err != nil {
		return 0, 0, fmt.Errorf("read /proc/net/dev: %w", err)
	}

	rx, tx, err := parseNetDev(data, n.skipRules)
	if err != nil {
		return 0, 0, err
	}

	now := time.Now()
	if !n.ready {
		n.prevRXBytes = rx
		n.prevTXBytes = tx
		n.prevSample = now
		n.ready = true
		return 0, 0, ErrNotReady
	}

	elapsed := now.Sub(n.prevSample).Seconds()
	if elapsed <= 0 {
		elapsed = interval.Seconds()
	}

	rxDelta := rx - n.prevRXBytes
	txDelta := tx - n.prevTXBytes

	n.prevRXBytes = rx
	n.prevTXBytes = tx
	n.prevSample = now

	bwIn := bytesToMbps(rxDelta, elapsed)
	bwOut := bytesToMbps(txDelta, elapsed)

	return bwIn, bwOut, nil
}

func parseNetDev(data []byte, skip []string) (uint64, uint64, error) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	lineIndex := 0
	var totalRX, totalTX uint64
	for scanner.Scan() {
		lineIndex++
		line := scanner.Text()
		// Skip the two header lines.
		if lineIndex <= 2 {
			continue
		}

		parts := strings.Split(line, ":")
		if len(parts) != 2 {
			continue
		}
		iface := strings.TrimSpace(parts[0])
		if shouldSkipInterface(iface, skip) {
			continue
		}

		fields := strings.Fields(parts[1])
		if len(fields) < 16 {
			return 0, 0, fmt.Errorf("unexpected /proc/net/dev format for %s", iface)
		}

		rxBytes, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return 0, 0, fmt.Errorf("parse rx bytes: %w", err)
		}
		txBytes, err := strconv.ParseUint(fields[8], 10, 64)
		if err != nil {
			return 0, 0, fmt.Errorf("parse tx bytes: %w", err)
		}

		totalRX += rxBytes
		totalTX += txBytes
	}

	if err := scanner.Err(); err != nil {
		return 0, 0, fmt.Errorf("scan /proc/net/dev: %w", err)
	}
	return totalRX, totalTX, nil
}

func shouldSkipInterface(name string, skip []string) bool {
	lower := strings.ToLower(name)
	for _, rule := range skip {
		rule = strings.ToLower(rule)
		if strings.HasSuffix(rule, "*") {
			rule = strings.TrimSuffix(rule, "*")
			if strings.HasPrefix(lower, rule) {
				return true
			}
			continue
		}
		if lower == rule || strings.HasPrefix(lower, rule) {
			return true
		}
	}
	return false
}

func bytesToMbps(delta uint64, elapsedSeconds float64) float64 {
	if elapsedSeconds <= 0 {
		return 0
	}
	// bytes -> bits -> megabits
	return (float64(delta) * 8) / (elapsedSeconds * 1_000_000)
}
