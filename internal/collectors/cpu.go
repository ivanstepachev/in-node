package collectors

import (
	"bufio"
	"bytes"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"innode/internal/util"
)

// CPUCollector calculates CPU idle percentage using /proc/stat deltas.
type CPUCollector struct {
	logger    *slog.Logger
	mu        sync.Mutex
	prevTotal uint64
	prevIdle  uint64
	ready     bool
}

func NewCPUCollector(logger *slog.Logger) *CPUCollector {
	return &CPUCollector{logger: logger}
}

// Sample returns the CPU idle percentage in the range [0,100].
func (c *CPUCollector) Sample() (float64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	data, err := util.ReadFileWithWarning("/proc/stat", c.logger)
	if err != nil {
		return 0, fmt.Errorf("read /proc/stat: %w", err)
	}

	total, idle, err := parseCPUStat(data)
	if err != nil {
		return 0, err
	}

	if !c.ready {
		c.prevTotal = total
		c.prevIdle = idle
		c.ready = true
		return 0, ErrNotReady
	}

	deltaTotal := total - c.prevTotal
	deltaIdle := idle - c.prevIdle

	if deltaTotal == 0 {
		return 0, fmt.Errorf("cpu total delta is zero")
	}

	c.prevTotal = total
	c.prevIdle = idle

	idlePercent := (float64(deltaIdle) / float64(deltaTotal)) * 100
	if idlePercent < 0 {
		idlePercent = 0
	}
	if idlePercent > 100 {
		idlePercent = 100
	}
	return idlePercent, nil
}

func parseCPUStat(data []byte) (uint64, uint64, error) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)[1:]
		if len(fields) < 5 {
			return 0, 0, fmt.Errorf("unexpected /proc/stat format")
		}

		var total uint64
		values := make([]uint64, len(fields))
		for i, f := range fields {
			v, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				return 0, 0, fmt.Errorf("parse cpu value: %w", err)
			}
			values[i] = v
			total += v
		}

		// idle + iowait
		var idle uint64
		idle = values[3]
		if len(values) > 4 {
			idle += values[4]
		}
		return total, idle, nil
	}
	if err := scanner.Err(); err != nil {
		return 0, 0, fmt.Errorf("scan /proc/stat: %w", err)
	}
	return 0, 0, fmt.Errorf("cpu line not found in /proc/stat")
}
