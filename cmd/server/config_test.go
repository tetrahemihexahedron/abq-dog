package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigRequiresDatabasePath(t *testing.T) {
	for _, tt := range []struct {
		name  string
		unset bool
	}{
		{"unset", true},
		{"empty", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_PATH", "")
			if tt.unset {
				if err := os.Unsetenv("DATABASE_PATH"); err != nil {
					t.Fatal(err)
				}
			}

			if _, err := loadConfig(); err == nil {
				t.Fatal("expected an error for a missing database path")
			}
		})
	}
}

func TestLoadConfig(t *testing.T) {
	workingDir := t.TempDir()
	t.Chdir(workingDir)
	absolutePath := filepath.Join(t.TempDir(), "abqdog.sqlite")

	for _, tt := range []struct {
		name string
		path string
		want string
	}{
		{"relative", "other/dogs.sqlite", filepath.Join(workingDir, "other", "dogs.sqlite")},
		{"absolute", absolutePath, absolutePath},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_PATH", tt.path)

			cfg, err := loadConfig()
			if err != nil {
				t.Fatalf("loading config: %v", err)
			}
			if cfg.databasePath != tt.want {
				t.Errorf("database path = %q, want %q", cfg.databasePath, tt.want)
			}
		})
	}
}
