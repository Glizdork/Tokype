package randomlib

import (
	"math/rand"
	"time"
)

func init() { rand.Seed(time.Now().UnixNano()) }

func Int(n int64) int64 {
	if n <= 0 {
		return 0
	}
	return rand.Int63n(n)
}

func IntRange(min, max int64) int64 {
	if max <= min {
		return min
	}
	return min + rand.Int63n(max-min+1)
}

func Float() float64 { return rand.Float64() }
