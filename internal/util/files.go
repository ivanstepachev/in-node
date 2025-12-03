package util

import (
	"fmt"
	"log/slog"
	"os"
	"time"
)

// ReadFileWithWarning reads a file and logs a warning when the IO takes
// longer than one second. The caller is expected to log the returned error.
func ReadFileWithWarning(path string, logger *slog.Logger) ([]byte, error) {
	start := time.Now()
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		logger.Warn("slow procfs read", "path", path, "duration", fmt.Sprintf("%s", elapsed))
	}
	return data, nil
}
