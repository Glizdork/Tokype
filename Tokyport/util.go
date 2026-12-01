package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func computeDirHash(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Name() == "manifest.json" {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	h := sha256.New()
	for _, name := range names {
		full := filepath.Join(dir, name)
		info, err := os.Stat(full)
		if err != nil {
			continue
		}
		if info.IsDir() {
			io.WriteString(h, name+"/")
			sub := computeDirHash(full)
			io.WriteString(h, sub)
			continue
		}
		io.WriteString(h, name)
		f, err := os.Open(full)
		if err != nil {
			continue
		}
		io.Copy(h, f)
		f.Close()
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}

func NativeLib(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".dll") ||
		strings.HasSuffix(lower, ".so") ||
		strings.HasSuffix(lower, ".dylib")
}
