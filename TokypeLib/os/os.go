package oslib

import "os"

func Getenv(key string) string { return os.Getenv(key) }

func Setenv(key, value string) bool {
	err := os.Setenv(key, value)
	return err == nil
}

func Exit(code int64)                       { os.Exit(int(code)) }
func Hostname() string                      { h, _ := os.Hostname(); return h }
func Getwd() string                         { d, _ := os.Getwd(); return d }
func Mkdir(path string, perm int64) bool    { return os.Mkdir(path, os.FileMode(perm)) == nil }
func MkdirAll(path string, perm int64) bool { return os.MkdirAll(path, os.FileMode(perm)) == nil }
func RemoveAll(path string) bool            { return os.RemoveAll(path) == nil }
func Rename(old, new string) bool           { return os.Rename(old, new) == nil }
