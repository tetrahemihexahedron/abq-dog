package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigRequiresPaths(t *testing.T) {
	for _, tt := range []struct {
		name    string
		envName string
		unset   bool
	}{
		{"database path unset", "DATABASE_PATH", true},
		{"database path empty", "DATABASE_PATH", false},
		{"data directory unset", "DATA_DIR", true},
		{"data directory empty", "DATA_DIR", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_PATH", "abqdog.sqlite")
			t.Setenv("DATA_DIR", "data")
			t.Setenv(tt.envName, "")
			if tt.unset {
				if err := os.Unsetenv(tt.envName); err != nil {
					t.Fatal(err)
				}
			}

			if _, err := loadConfig(); err == nil {
				t.Fatalf("expected an error for missing %s", tt.envName)
			}
		})
	}
}

func TestLoadConfig(t *testing.T) {
	workingDir := t.TempDir()
	t.Chdir(workingDir)
	absoluteDatabasePath := filepath.Join(t.TempDir(), "abqdog.sqlite")
	absoluteDataDir := t.TempDir()

	for _, tt := range []struct {
		name             string
		databasePath     string
		dataDir          string
		wantDatabasePath string
		wantDataDir      string
	}{
		{
			name:             "relative",
			databasePath:     "other/dogs.sqlite",
			dataDir:          "photos",
			wantDatabasePath: filepath.Join(workingDir, "other", "dogs.sqlite"),
			wantDataDir:      filepath.Join(workingDir, "photos"),
		},
		{
			name:             "absolute",
			databasePath:     absoluteDatabasePath,
			dataDir:          absoluteDataDir,
			wantDatabasePath: absoluteDatabasePath,
			wantDataDir:      absoluteDataDir,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_PATH", tt.databasePath)
			t.Setenv("DATA_DIR", tt.dataDir)

			cfg, err := loadConfig()
			if err != nil {
				t.Fatalf("loading config: %v", err)
			}
			if cfg.databasePath != tt.wantDatabasePath {
				t.Errorf("database path = %q, want %q", cfg.databasePath, tt.wantDatabasePath)
			}
			if cfg.dataDir != tt.wantDataDir {
				t.Errorf("data directory = %q, want %q", cfg.dataDir, tt.wantDataDir)
			}
		})
	}
}
