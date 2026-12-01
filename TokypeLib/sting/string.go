package stringslib

import "strings"

func Upper(s string) string { return strings.ToUpper(s) }
func Lower(s string) string { return strings.ToLower(s) }
func Trim(s string) string  { return strings.TrimSpace(s) }

func Contains(s, substr string) bool  { return strings.Contains(s, substr) }
func HasPrefix(s, prefix string) bool { return strings.HasPrefix(s, prefix) }
func HasSuffix(s, suffix string) bool { return strings.HasSuffix(s, suffix) }

func Replace(s, old, new string) string  { return strings.ReplaceAll(s, old, new) }
func Index(s, substr string) int64       { return int64(strings.Index(s, substr)) }
func LastIndex(s, substr string) int64   { return int64(strings.LastIndex(s, substr)) }
func Count(s, substr string) int64       { return int64(strings.Count(s, substr)) }
func Repeat(s string, n int64) string    { return strings.Repeat(s, int(n)) }
func ToTitle(s string) string            { return strings.ToTitle(s) }
func TrimLeft(s, cutset string) string   { return strings.TrimLeft(s, cutset) }
func TrimRight(s, cutset string) string  { return strings.TrimRight(s, cutset) }
func TrimPrefix(s, prefix string) string { return strings.TrimPrefix(s, prefix) }
func TrimSuffix(s, suffix string) string { return strings.TrimSuffix(s, suffix) }
