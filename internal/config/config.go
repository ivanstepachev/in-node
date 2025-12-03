package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	defaultIntervalSeconds = 5
)

// Config describes the agent configuration parsed from agent.yml.
type Config struct {
	ServerID       string        `yaml:"server_id"`
	BackendURL     string        `yaml:"backend_url"`
	Interval       time.Duration `yaml:"-"`
	IntervalRaw    int           `yaml:"interval_seconds"`
	Network        NetworkConfig `yaml:"network"`
	Logging        LoggingConfig `yaml:"logging"`
	ConfigFilePath string        `yaml:"-"`
}

// NetworkConfig controls optional network bandwidth collection.
type NetworkConfig struct {
	CollectBandwidth bool     `yaml:"collect_bandwidth"`
	SkipInterfaces   []string `yaml:"skip_interfaces"`
}

// LoggingConfig defines the logger verbosity.
type LoggingConfig struct {
	Level string `yaml:"level"`
}

// Default produces a Config populated with safe defaults.
func Default() Config {
	return Config{
		ServerID:    "local",
		BackendURL:  "http://127.0.0.1:9000",
		Interval:    time.Duration(defaultIntervalSeconds) * time.Second,
		IntervalRaw: defaultIntervalSeconds,
		Network: NetworkConfig{
			CollectBandwidth: true,
			SkipInterfaces: []string{
				"lo",
				"docker",
				"veth",
				"br-",
				"virbr",
				"tap",
				"tun",
				"wg",
				"zt",
			},
		},
		Logging: LoggingConfig{
			Level: "error",
		},
	}
}

// Load attempts to read configuration from the provided path. It returns the
// effective configuration, a boolean indicating whether the default
// configuration was used (due to a missing file), and any error encountered.
func Load(path string) (Config, bool, error) {
	cfg := Default()
	cfg.ConfigFilePath = path
	if path == "" {
		return cfg, true, nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, true, nil
		}
		return Config{}, false, fmt.Errorf("read config: %w", err)
	}

	if len(strings.TrimSpace(string(raw))) == 0 {
		return Config{}, false, errors.New("config is empty")
	}

	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return Config{}, false, fmt.Errorf("parse config: %w", err)
	}

	if err := normalize(&cfg); err != nil {
		return Config{}, false, err
	}

	return cfg, false, nil
}

func normalize(cfg *Config) error {
	if cfg.IntervalRaw <= 0 {
		cfg.IntervalRaw = defaultIntervalSeconds
	}
	cfg.Interval = time.Duration(cfg.IntervalRaw) * time.Second

	if cfg.BackendURL == "" {
		return errors.New("backend_url is required")
	}
	if cfg.ServerID == "" {
		return errors.New("server_id is required")
	}

	if len(cfg.Network.SkipInterfaces) == 0 {
		cfg.Network.SkipInterfaces = Default().Network.SkipInterfaces
	}

	cfg.Logging.Level = strings.ToLower(strings.TrimSpace(cfg.Logging.Level))
	if cfg.Logging.Level == "" {
		cfg.Logging.Level = "info"
	}
	return nil
}
