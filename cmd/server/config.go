package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type config struct {
	databasePath string
	dataDir      string
}

func loadConfig() (config, error) {
	databasePath := os.Getenv("DATABASE_PATH")
	if databasePath == "" {
		return config{}, errors.New("DATABASE_PATH is required")
	}

	databasePath, err := filepath.Abs(databasePath)
	if err != nil {
		return config{}, fmt.Errorf("resolving database path: %w", err)
	}

	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		return config{}, errors.New("DATA_DIR is required")
	}

	dataDir, err = filepath.Abs(dataDir)
	if err != nil {
		return config{}, fmt.Errorf("resolving data directory: %w", err)
	}

	return config{
		databasePath: databasePath,
		dataDir:      dataDir,
	}, nil
}
