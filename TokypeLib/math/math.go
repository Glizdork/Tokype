package mathlib

import "math"

var Pi = math.Pi
var E = math.E
var Sqrt2 = math.Sqrt2

func Sin(x float64) float64      { return math.Sin(x) }
func Cos(x float64) float64      { return math.Cos(x) }
func Sqrt(x float64) float64     { return math.Sqrt(x) }
func Pow(x, y float64) float64   { return math.Pow(x, y) }
func Abs(x float64) float64      { return math.Abs(x) }
func Floor(x float64) float64    { return math.Floor(x) }
func Ceil(x float64) float64     { return math.Ceil(x) }
func Tan(x float64) float64      { return math.Tan(x) }
func Asin(x float64) float64     { return math.Asin(x) }
func Acos(x float64) float64     { return math.Acos(x) }
func Atan(x float64) float64     { return math.Atan(x) }
func Atan2(y, x float64) float64 { return math.Atan2(y, x) }
func Log(x float64) float64      { return math.Log(x) }
func Log2(x float64) float64     { return math.Log2(x) }
func Log10(x float64) float64    { return math.Log10(x) }
func Exp(x float64) float64      { return math.Exp(x) }
func Mod(x, y float64) float64   { return math.Mod(x, y) }
func Min(a, b float64) float64   { return math.Min(a, b) }
func Max(a, b float64) float64   { return math.Max(a, b) }
func Round(x float64) float64    { return math.Round(x) }
func Trunc(x float64) float64    { return math.Trunc(x) }

func Sign(x float64) float64 {
	if x > 0 {
		return 1
	}
	if x < 0 {
		return -1
	}
	return 0
}
func Clamp(x, min, max float64) float64 {
	if x < min {
		return min
	}
	if x > max {
		return max
	}
	return x
}

func Hypot(p, q float64) float64       { return math.Hypot(p, q) }
func Cbrt(x float64) float64           { return math.Cbrt(x) }
func Inf(sign int64) float64           { return math.Inf(int(sign)) }
func IsNaN(x float64) bool             { return math.IsNaN(x) }
func IsInf(x float64, sign int64) bool { return math.IsInf(x, int(sign)) }
