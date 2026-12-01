package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		return
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "init":
		must(cmdInit())
	case "search":
		if len(args) < 1 {
			fmt.Println("Usage: tokyport search <query>")
			os.Exit(1)
		}
		must(cmdSearch(args[0]))
	case "install":
		if len(args) < 1 {
			fmt.Println("Usage: tokyport install <name> | <owner>/<repo>")
			os.Exit(1)
		}
		must(cmdInstall(args[0]))
	case "list":
		must(cmdList())
	case "update":
		must(cmdUpdate())
	case "remove":
		if len(args) < 1 {
			fmt.Println("Usage: tokyport remove <name>")
			os.Exit(1)
		}
		must(cmdRemove(args[0]))
	case "version":
		fmt.Println("tokyport 0.0.1")
	default:
		fmt.Printf("Unknown command: %s\n", cmd)
		os.Exit(1)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Usage: tokyport <command> [args]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  init                      - create TokypeHelper.json")
	fmt.Println("  search <query>            - search libraries on GitHub")
	fmt.Println("  install <name>            - install library by name")
	fmt.Println("  install <owner>/<repo>    - install specific repo")
	fmt.Println("  list                      - list installed libraries")
	fmt.Println("  update                    - update all installed libraries")
	fmt.Println("  remove <name>             - remove library")
	fmt.Println("  version                   - show version")
}

func cmdInit() error {
	cfgPath := "TokypeHelper.json"
	if _, err := os.Stat(cfgPath); err == nil {
		return fmt.Errorf("TokypeHelper.json already exists")
	}
	cfg := HelperConfig{
		Limit: 50000000,
		Mem:   0,
		Libs:  []string{},
	}
	if err := saveHelperConfig(".", cfg); err != nil {
		return err
	}
	fmt.Println("Created TokypeHelper.json")
	return nil
}

func cmdSearch(query string) error {
	fmt.Printf("Searching GitHub for '%s' (topics: tokyport, tokype, tokype-library)...\n", query)
	repos, err := searchAll(query)
	if err != nil {
		return err
	}
	if len(repos) == 0 {
		fmt.Println("No libraries found.")
		return nil
	}
	fmt.Printf("Found %d repositories:\n", len(repos))
	for i, r := range repos {
		fmt.Printf("❯ [%d] %s  (★ %d)\n", i+1, r.FullName, r.StargazersCount)
		if r.Description != "" {
			fmt.Printf("    %s\n", truncate(r.Description, 100))
		}
		fmt.Printf("    https://github.com/%s\n", r.FullName)
	}
	return nil
}

func cmdInstall(target string) error {
	if strings.Contains(target, "/") {
		return installRepo(target, "")
	}

	repos, err := searchAll(target)
	if err != nil {
		return err
	}

	var matches []Repo
	for _, r := range repos {
		if r.Name == target {
			matches = append(matches, r)
		}
	}

	if len(matches) == 0 {
		return fmt.Errorf("library '%s' not found", target)
	}

	if len(matches) == 1 {
		fmt.Printf("Installing '%s' from %s...\n", target, matches[0].FullName)
		return installRepo(matches[0].FullName, target)
	}

	selected, err := promptSelect(matches, target)
	if err != nil {
		return err
	}
	fmt.Printf("Installing '%s' from %s...\n", target, selected.FullName)
	return installRepo(selected.FullName, target)
}

func cmdList() error {
	_, cfg, err := findHelperConfig(".")
	if err != nil {
		return err
	}
	if len(cfg.Libs) == 0 {
		fmt.Println("No libraries installed.")
		return nil
	}
	fmt.Println("Installed libraries:")
	for _, name := range cfg.Libs {
		libDir := filepath.Join(cacheDir(), name)
		manifestPath := filepath.Join(libDir, "manifest.json")
		data, err := os.ReadFile(manifestPath)
		if err != nil {
			fmt.Printf("  %s (missing manifest)\n", name)
			continue
		}
		var m LibManifest
		if err := json.Unmarshal(data, &m); err != nil {
			fmt.Printf("  %s (invalid manifest)\n", name)
			continue
		}
		fmt.Printf("  %s v%s %s\n", m.Name, m.Version, m.URL)
	}
	return nil
}

func cmdUpdate() error {
	_, cfg, err := findHelperConfig(".")
	if err != nil {
		return err
	}
	if len(cfg.Libs) == 0 {
		fmt.Println("No libraries to update.")
		return nil
	}
	for _, name := range cfg.Libs {
		libDir := filepath.Join(cacheDir(), name)
		manifestPath := filepath.Join(libDir, "manifest.json")
		data, err := os.ReadFile(manifestPath)
		if err != nil {
			fmt.Printf("  %s: skip (no manifest)\n", name)
			continue
		}
		var m LibManifest
		if err := json.Unmarshal(data, &m); err != nil {
			fmt.Printf("  %s: skip (invalid manifest)\n", name)
			continue
		}
		if m.FullName == "" {
			fmt.Printf("  %s: skip (manifest missing full_name)\n", name)
			continue
		}
		fmt.Printf("  %s: updating from %s...\n", name, m.FullName)
		if err := installRepo(m.FullName, name); err != nil {
			fmt.Printf("  %s: error: %v\n", name, err)
			continue
		}
		fmt.Printf("  %s: ✓ updated\n", name)
	}
	return nil
}

func cmdRemove(name string) error {
	dir, cfg, err := findHelperConfig(".")
	if err != nil {
		return err
	}
	newLibs := []string{}
	found := false
	for _, l := range cfg.Libs {
		if l == name {
			found = true
			continue
		}
		newLibs = append(newLibs, l)
	}
	if !found {
		return fmt.Errorf("library '%s' not installed", name)
	}
	cfg.Libs = newLibs
	if err := saveHelperConfig(dir, cfg); err != nil {
		return err
	}
	libDir := filepath.Join(cacheDir(), name)
	if err := os.RemoveAll(libDir); err != nil {
		return fmt.Errorf("removed from config, but failed to delete files: %w", err)
	}
	fmt.Printf("Removed '%s'\n", name)
	return nil
}
