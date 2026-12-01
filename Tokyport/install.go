package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func installRepo(ownerRepo, nameOverride string) error {
	parts := strings.SplitN(ownerRepo, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("invalid repo format: %s (expected owner/repo)", ownerRepo)
	}

	manifestURL := rawURL(ownerRepo, "main", "manifest.json")
	manifestData, err := downloadString(manifestURL)
	if err != nil {
		manifestURL = rawURL(ownerRepo, "master", "manifest.json")
		manifestData, err = downloadString(manifestURL)
		if err != nil {
			return fmt.Errorf("manifest.json not found in %s", ownerRepo)
		}
	}

	var manifest LibManifest
	if err := json.Unmarshal([]byte(manifestData), &manifest); err != nil {
		return fmt.Errorf("invalid manifest.json: %w", err)
	}
	if manifest.Name == "" {
		return fmt.Errorf("manifest.json missing 'name'")
	}
	if nameOverride != "" {
		manifest.Name = nameOverride
	}
	if err := validateName(manifest.Name); err != nil {
		return err
	}
	if len(manifest.Files) == 0 {
		return fmt.Errorf("manifest.json has no 'files'")
	}
	if manifest.Main == "" {
		manifest.Main = manifest.Name + ".tp"
	}

	libDir := filepath.Join(cacheDir(), manifest.Name)
	if err := os.MkdirAll(libDir, 0755); err != nil {
		return err
	}

	for _, file := range manifest.Files {
		if err := validateRelPath(file); err != nil {
			return fmt.Errorf("manifest.json: unsafe path %q: %w", file, err)
		}
		dstPath := filepath.Join(libDir, file)

		u := rawURL(ownerRepo, "main", file)
		var dlErr error
		if NativeLib(file) {
			dlErr = downloadFile(u, dstPath)
			if dlErr != nil {
				u = rawURL(ownerRepo, "master", file)
				dlErr = downloadFile(u, dstPath)
			}
		} else {
			var data string
			data, dlErr = downloadString(u)
			if dlErr != nil {
				u = rawURL(ownerRepo, "master", file)
				data, dlErr = downloadString(u)
			}
			if dlErr == nil {
				if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
					return err
				}
				if err := os.WriteFile(dstPath, []byte(data), 0644); err != nil {
					return err
				}
			}
		}
		if dlErr != nil {
			return fmt.Errorf("cannot download %s: %w", file, dlErr)
		}
	}

	manifest.FullName = ownerRepo
	manifest.URL = "https://github.com/" + ownerRepo
	if manifest.Version == "" {
		manifest.Version = "1.0.0"
	}
	manifest.Hash = computeDirHash(libDir)

	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(libDir, "manifest.json"), data, 0644); err != nil {
		return err
	}

	if err := addToHelperConfig(manifest.Name); err != nil {
		return err
	}

	fmt.Printf("✓ Installed '%s' v%s\n", manifest.Name, manifest.Version)
	return nil
}

func promptSelect(repos []Repo, name string) (Repo, error) {
	fmt.Printf("\nMultiple libraries named '%s' found:\n\n", name)
	for i, r := range repos {
		fmt.Printf("  [%d] %s  (★ %d)\n", i+1, r.FullName, r.StargazersCount)
		if r.Description != "" {
			fmt.Printf("      %s\n", truncate(r.Description, 100))
		}
	}
	fmt.Print("Enter number or owner: ")

	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)

	if n, err := strconv.Atoi(input); err == nil {
		if n >= 1 && n <= len(repos) {
			return repos[n-1], nil
		}
		return Repo{}, fmt.Errorf("invalid number: %d", n)
	}

	for _, r := range repos {
		owner := strings.SplitN(r.FullName, "/", 2)[0]
		if strings.EqualFold(owner, input) {
			return r, nil
		}
	}
	return Repo{}, fmt.Errorf("no library found for '%s'", input)
}

func validateName(name string) error {
	if name == "" || name == "." || name == ".." {
		return fmt.Errorf("invalid library name %q", name)
	}
	if strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("library name %q must not contain path separators", name)
	}
	return nil
}

func validateRelPath(p string) error {
	if p == "" {
		return fmt.Errorf("empty path")
	}
	if filepath.IsAbs(p) {
		return fmt.Errorf("absolute paths are not allowed")
	}
	clean := filepath.Clean(p)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path escapes library directory")
	}
	return nil
}
