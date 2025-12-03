package collectors

import (
	"bufio"
	"bytes"
	"fmt"
	"log/slog"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"innode/internal/util"
)

// SoftIRQCollector approximates system softirq load (0-100%).
type SoftIRQCollector struct {
	logger    *slog.Logger
	mu        sync.Mutex
	prevTotal uint64
	prevTime  time.Time
	ready     bool
	numCPU    int
}

func NewSoftIRQCollector(logger *slog.Logger) *SoftIRQCollector {
	return &SoftIRQCollector{
		logger: logger,
		numCPU: runtime.NumCPU(),
	}
}

// Sample returns the normalized softirq load in percent [0,100].
func (s *SoftIRQCollector) Sample(interval time.Duration) (float64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := util.ReadFileWithWarning("/proc/softirqs", s.logger)
	if err != nil {
		return 0, fmt.Errorf("read /proc/softirqs: %w", err)
	}

	total, err := parseSoftIRQ(data)
	if err != nil {
		return 0, err
	}

	now := time.Now()
	if !s.ready {
		s.prevTotal = total
		s.prevTime = now
		s.ready = true
		return 0, ErrNotReady
	}

	deltaCount := total - s.prevTotal
	elapsed := now.Sub(s.prevTime).Seconds()
	if elapsed <= 0 {
		elapsed = interval.Seconds()
	}

	s.prevTotal = total
	s.prevTime = now

	load := normalizeSoftIRQ(deltaCount, elapsed, s.numCPU)
	return load, nil
}

func parseSoftIRQ(data []byte) (uint64, error) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	lineIdx := 0
	var total uint64
	for scanner.Scan() {
		line := scanner.Text()
		lineIdx++
		if lineIdx == 1 {
			// Header with CPU columns, skip.
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		// Drop the label (e.g. "TIMER:")
		fields = fields[1:]
		for _, f := range fields {
			val, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("parse softirq value: %w", err)
			}
			total += val
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("scan /proc/softirqs: %w", err)
	}
	return total, nil
}

func normalizeSoftIRQ(delta uint64, elapsed float64, numCPU int) float64 {
	if elapsed <= 0 || numCPU <= 0 {
		return 0
	}
	// Empirical heuristic: assume that more than 25k softirqs/sec/core means 100% load.
	const maxSoftirqPerCorePerSec = 25_000
	ratePerCore := float64(delta) / (elapsed * float64(numCPU))
	load := (ratePerCore / maxSoftirqPerCorePerSec) * 100
	if load < 0 {
		return 0
	}
	if load > 100 {
		return 100
	}
	return load
}
