package filelib

import (
	"os"
	"path/filepath"
)

func Read(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func Write(path, content string) bool {
	err := os.WriteFile(path, []byte(content), 0644)
	return err == nil
}

func Append(path, content string) bool {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = f.WriteString(content)
	return err == nil
}

func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func Remove(path string) bool {
	err := os.Remove(path)
	return err == nil
}

func Size(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return -1
	}
	return info.Size()
}

func IsDir(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}

func Copy(src, dst string) bool {
	data, err := os.ReadFile(src)
	if err != nil {
		return false
	}
	return os.WriteFile(dst, data, 0644) == nil
}

func Move(src, dst string) bool   { return os.Rename(src, dst) == nil }
func Abs(path string) string      { a, _ := filepath.Abs(path); return a }
func Base(path string) string     { return filepath.Base(path) }
func Dir(path string) string      { return filepath.Dir(path) }
func Ext(path string) string      { return filepath.Ext(path) }
func Join(parts ...string) string { return filepath.Join(parts...) }
