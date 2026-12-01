package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func cacheDir() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			return filepath.Join(la, "tokype", "libs")
		}
	case "darwin":
		if home != "" {
			return filepath.Join(home, "Library", "Caches", "tokype", "libs")
		}
	default:
		if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
			return filepath.Join(xdg, "tokype", "libs")
		}
		if home != "" {
			return filepath.Join(home, ".cache", "tokype", "libs")
		}
	}
	if home != "" {
		return filepath.Join(home, ".tokype", "libs")
	}
	return filepath.Join(".tokype", "libs")
}

func findHelperConfig(dir string) (string, HelperConfig, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", HelperConfig{}, err
	}
	for {
		candidate := filepath.Join(dir, "TokypeHelper.json")
		if _, err := os.Stat(candidate); err == nil {
			cfg, err := loadHelperConfig(dir)
			if err != nil {
				return "", HelperConfig{}, err
			}
			return dir, cfg, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", HelperConfig{Limit: 50000000, Libs: []string{}},
		fmt.Errorf("TokypeHelper.json not found in any parent directory")
}
