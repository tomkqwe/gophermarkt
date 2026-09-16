// Package config loads application settings from flags and environment variables.
package config

import (
	"errors"
	"flag"
	"io"
	"os"
	"strings"
)

const (
	// DefaultRunAddress is used when neither -a nor RUN_ADDRESS is set.
	DefaultRunAddress = "localhost:8080"

	// EnvTokenSecret is the environment variable for the token signing secret.
	EnvTokenSecret = "TOKEN_SECRET"

	// EnvRunAddress is the environment variable for the HTTP server address.
	EnvRunAddress = "RUN_ADDRESS"
	// EnvDatabaseURI is the environment variable for the PostgreSQL connection URI.
	EnvDatabaseURI = "DATABASE_URI"
	// EnvAccrualSystemAddress is the environment variable for the accrual service address.
	EnvAccrualSystemAddress = "ACCRUAL_SYSTEM_ADDRESS"
)

// Config contains runtime settings for the gophermart service.
type Config struct {
	TokenSecret          string
	RunAddress           string
	DatabaseURI          string
	AccrualSystemAddress string
}

// Load parses command-line flags and applies environment variable overrides.
func Load(args []string) (Config, error) {
	cfg := Config{
		RunAddress: DefaultRunAddress,
	}

	fs := flag.NewFlagSet("gophermart", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&cfg.RunAddress, "a", cfg.RunAddress, "HTTP server run address")
	fs.StringVar(&cfg.DatabaseURI, "d", cfg.DatabaseURI, "PostgreSQL connection URI")
	fs.StringVar(&cfg.AccrualSystemAddress, "r", cfg.AccrualSystemAddress, "accrual system address")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	applyEnvOverrides(&cfg)
	if strings.TrimSpace(cfg.TokenSecret) == "" {
		return Config{}, errors.New("TOKEN_SECRET is required")
	}

	return cfg, nil
}

func applyEnvOverrides(cfg *Config) {
	cfg.TokenSecret = os.Getenv(EnvTokenSecret)
	if value, ok := os.LookupEnv(EnvRunAddress); ok {
		cfg.RunAddress = value
	}
	if value, ok := os.LookupEnv(EnvDatabaseURI); ok {
		cfg.DatabaseURI = value
	}
	if value, ok := os.LookupEnv(EnvAccrualSystemAddress); ok {
		cfg.AccrualSystemAddress = value
	}
}
