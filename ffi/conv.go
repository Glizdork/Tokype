package ffi

import (
	"Tokype/value"
	"fmt"
	"math"
)

func ConvFuncs() map[string]interface{} {
	return map[string]interface{}{
		"to_i8":  func(v value.Value) value.Value { return toIntRange(v, math.MinInt8, math.MaxInt8, "i8") },
		"to_i16": func(v value.Value) value.Value { return toIntRange(v, math.MinInt16, math.MaxInt16, "i16") },
		"to_i32": func(v value.Value) value.Value { return toIntRange(v, math.MinInt32, math.MaxInt32, "i32") },
		"to_i64": func(v value.Value) value.Value { return value.NewIntValue(v.Int()) },
		"to_u8":  func(v value.Value) value.Value { return toIntRange(v, 0, math.MaxUint8, "u8") },
		"to_u16": func(v value.Value) value.Value { return toIntRange(v, 0, math.MaxUint16, "u16") },
		"to_u32": func(v value.Value) value.Value { return toIntRange(v, 0, math.MaxUint32, "u32") },
		"to_u64": func(v value.Value) value.Value {
			if v.Int() < 0 {
				panic(value.NewRuntimeError("u64 overflow", 0, 0))
			}
			return value.NewIntValue(v.Int())
		},
		"to_f32": func(v value.Value) value.Value {
			f, _ := v.ToFloat64()
			if math.IsInf(f, 0) || math.IsNaN(f) {
				return value.NewFloatValue(f)
			}
			if f != float64(float32(f)) {
				panic(value.NewRuntimeError("float32 precision loss", 0, 0))
			}
			return value.NewFloatValue(f)
		},
		"to_f64": func(v value.Value) value.Value {
			f, _ := v.ToFloat64()
			return value.NewFloatValue(f)
		},
		"to_bool": func(v value.Value) value.Value {
			if v.Bool() {
				return value.NewIntValue(1)
			}
			return value.NewIntValue(0)
		},
		"to_string": func(v value.Value) value.Value {
			ptr, err := WriteString(v.Str())
			if err != nil {
				panic(value.NewRuntimeError(err.Error(), 0, 0))
			}
			return value.NewIntValue(int64(ptr))
		},

		"from_i8":  func(v value.Value) value.Value { return value.NewIntValue(int64(int8(uint8(v.Int())))) },
		"from_i16": func(v value.Value) value.Value { return value.NewIntValue(int64(int16(uint16(v.Int())))) },
		"from_i32": func(v value.Value) value.Value { return value.NewIntValue(int64(int32(uint32(v.Int())))) },
		"from_i64": func(v value.Value) value.Value { return value.NewIntValue(v.Int()) },
		"from_u8":  func(v value.Value) value.Value { return value.NewIntValue(int64(uint8(v.Int()))) },
		"from_u16": func(v value.Value) value.Value { return value.NewIntValue(int64(uint16(v.Int()))) },
		"from_u32": func(v value.Value) value.Value { return value.NewIntValue(int64(uint32(v.Int()))) },
		"from_u64": func(v value.Value) value.Value { return value.NewIntValue(v.Int()) },
		"from_f32": func(v value.Value) value.Value {
			return value.NewFloatValue(float64(math.Float32frombits(uint32(v.Int()))))
		},
		"from_f64": func(v value.Value) value.Value {
			return value.NewFloatValue(math.Float64frombits(uint64(v.Int())))
		},
		"from_bool": func(v value.Value) value.Value {
			return value.NewBoolValue(v.Int() != 0)
		},
		"from_string": func(v value.Value) value.Value {
			ptr := uintptr(v.Int())
			if ptr == 0 {
				return value.NewNilValue()
			}
			s := ReadString(ptr)
			if lib := CurrentLib(); lib != nil {
				if freeFn, err := lib.GetSymbol("free_string"); err == nil {
					CallVoid(freeFn, ptr)
				}
			}
			return value.NewStringValue(s)
		},

		"free_string": func(v value.Value) value.Value {
			FreeString(uintptr(v.Int()))
			return value.NewNilValue()
		},
	}
}

func toIntRange(v value.Value, min, max int64, name string) value.Value {
	n := v.Int()
	if n < min || n > max {
		panic(value.NewRuntimeError(fmt.Sprintf("%s overflow: %d", name, n), 0, 0))
	}
	return value.NewIntValue(n)
}

var currentLib *Library

func SetCurrentLib(l *Library) { currentLib = l }

func CurrentLib() *Library { return currentLib }
