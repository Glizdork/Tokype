package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type HelperConfig struct {
	Limit    int64    `json:"limit"`
	Mem      int64    `json:"mem"`
	MaxDepth int      `json:"max_depth"`
	Libs     []string `json:"libs"`
}

func loadHelperConfig(dir string) (HelperConfig, error) {
	cfg := HelperConfig{Limit: 50000000, Libs: []string{}, MaxDepth: 10000}
	path := filepath.Join(dir, "TokypeHelper.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("cannot read TokypeHelper.json: %w", err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("invalid TokypeHelper.json: %w", err)
	}
	if cfg.Libs == nil {
		cfg.Libs = []string{}
	}
	return cfg, nil
}

func saveHelperConfig(dir string, cfg HelperConfig) error {
	if cfg.Libs == nil {
		cfg.Libs = []string{}
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	path := filepath.Join(dir, "TokypeHelper.json")
	tmp, err := os.CreateTemp(dir, "TokypeHelper.json.tmp.*")
	if err != nil {
		return fmt.Errorf("cannot create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("cannot write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("cannot sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("cannot close temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("cannot replace TokypeHelper.json: %w", err)
	}
	return nil
}

func addToHelperConfig(name string) error {
	dir, cfg, err := findHelperConfig(".")
	if err != nil {
		dir = "."
		cfg, err = loadHelperConfig(dir)
		if err != nil {
			return err
		}
	}
	for _, l := range cfg.Libs {
		if l == name {
			return nil
		}
	}
	cfg.Libs = append(cfg.Libs, name)
	return saveHelperConfig(dir, cfg)
}
