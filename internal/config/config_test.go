package config

import (
	"os"
	"testing"
)

func TestLoadDefaultConfig(t *testing.T) {
	clearConfigEnv(t)

	cfg, err := Load(nil)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.RunAddress != DefaultRunAddress {
		t.Fatalf("RunAddress = %q, want %q", cfg.RunAddress, DefaultRunAddress)
	}
	if cfg.DatabaseURI != "" {
		t.Fatalf("DatabaseURI = %q, want empty", cfg.DatabaseURI)
	}
	if cfg.AccrualSystemAddress != "" {
		t.Fatalf("AccrualSystemAddress = %q, want empty", cfg.AccrualSystemAddress)
	}
}

func TestLoadFlags(t *testing.T) {
	clearConfigEnv(t)

	cfg, err := Load([]string{
		"-a", "localhost:9090",
		"-d", "postgres://user:pass@localhost:5432/gophermart",
		"-r", "http://localhost:8081",
	})
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.RunAddress != "localhost:9090" {
		t.Fatalf("RunAddress = %q, want localhost:9090", cfg.RunAddress)
	}
	if cfg.DatabaseURI != "postgres://user:pass@localhost:5432/gophermart" {
		t.Fatalf("DatabaseURI = %q, want flag value", cfg.DatabaseURI)
	}
	if cfg.AccrualSystemAddress != "http://localhost:8081" {
		t.Fatalf("AccrualSystemAddress = %q, want http://localhost:8081", cfg.AccrualSystemAddress)
	}
}

func TestLoadEnvOverridesFlags(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv(EnvRunAddress, "localhost:7070")
	t.Setenv(EnvDatabaseURI, "postgres://env")
	t.Setenv(EnvAccrualSystemAddress, "http://env-accrual")

	cfg, err := Load([]string{
		"-a", "localhost:9090",
		"-d", "postgres://flag",
		"-r", "http://flag-accrual",
	})
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.RunAddress != "localhost:7070" {
		t.Fatalf("RunAddress = %q, want env value", cfg.RunAddress)
	}
	if cfg.DatabaseURI != "postgres://env" {
		t.Fatalf("DatabaseURI = %q, want env value", cfg.DatabaseURI)
	}
	if cfg.AccrualSystemAddress != "http://env-accrual" {
		t.Fatalf("AccrualSystemAddress = %q, want env value", cfg.AccrualSystemAddress)
	}
}

func TestLoadUnknownFlag(t *testing.T) {
	clearConfigEnv(t)

	if _, err := Load([]string{"-unknown"}); err == nil {
		t.Fatal("Load returned nil error for unknown flag")
	}
}

func clearConfigEnv(t *testing.T) {
	t.Helper()

	t.Setenv(EnvTokenSecret, "test-secret")
	unsetEnv(t, EnvRunAddress)
	unsetEnv(t, EnvDatabaseURI)
	unsetEnv(t, EnvAccrualSystemAddress)
}

func unsetEnv(t *testing.T, key string) {
	t.Helper()

	value, ok := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unset %s: %v", key, err)
	}

	t.Cleanup(func() {
		if !ok {
			if err := os.Unsetenv(key); err != nil {
				t.Fatalf("restore %s: %v", key, err)
			}
			return
		}

		if err := os.Setenv(key, value); err != nil {
			t.Fatalf("restore %s: %v", key, err)
		}
	})
}

func TestLoadTokenSecret(t *testing.T) {
	for _, secret := range []string{"", " \t\n", "explicit-secret"} {
		t.Run(secret, func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv(EnvTokenSecret, secret)
			cfg, err := Load(nil)
			if secret != "explicit-secret" {
				if err == nil {
					t.Fatal("Load accepted an empty secret")
				}
				return
			}
			if err != nil || cfg.TokenSecret != secret {
				t.Fatalf("Load = %v, %v", cfg, err)
			}
		})
	}
	t.Run("unset", func(t *testing.T) {
		clearConfigEnv(t)
		unsetEnv(t, EnvTokenSecret)
		if _, err := Load(nil); err == nil {
			t.Fatal("Load accepted missing secret")
		}
	})
}
