package value

import (
	"fmt"
	"math"
	"strings"
)

type ValueType uint8

const (
	ValNil ValueType = iota
	ValInt
	ValFloat
	ValBool
	ValString
	ValNull
	ValList
	ValMap
	ValFunction
	ValRepeat
)

func (vt ValueType) String() string {
	switch vt {
	case ValNil:
		return "nil"
	case ValInt:
		return "int"
	case ValFloat:
		return "float"
	case ValBool:
		return "bool"
	case ValString:
		return "string"
	case ValNull:
		return "null"
	case ValList:
		return "list"
	case ValMap:
		return "map"
	case ValFunction:
		return "function"
	case ValRepeat:
		return "repeat"
	default:
		return "unknown"
	}
}

type Value struct {
	Type ValueType
	Bits uint64
}

type stringPool struct {
	strings []string
	index   map[string]uint32
}

var strPool = &stringPool{
	index: make(map[string]uint32, 256),
}

func Intern(s string) uint32 {
	if id, ok := strPool.index[s]; ok {
		return id
	}
	id := uint32(len(strPool.strings))
	strPool.strings = append(strPool.strings, s)
	strPool.index[s] = id
	return id
}

func lookupString(id uint32) string {
	if int(id) >= len(strPool.strings) {
		return ""
	}
	return strPool.strings[id]
}

type Object interface {
	objectMarker()
}

type ListObject struct {
	Elements []Value
}

func (*ListObject) objectMarker() {}

func (lo *ListObject) Inspect() string {
	var out strings.Builder
	out.WriteString("[")
	for i, el := range lo.Elements {
		if i > 0 {
			out.WriteString(", ")
		}
		out.WriteString(el.String())
	}
	out.WriteString("]")
	return out.String()
}

type MapObject struct {
	Elements map[Value]Value
}

func (*MapObject) objectMarker() {}

func (mo *MapObject) Inspect() string {
	var out strings.Builder
	out.WriteString("{")
	i := 0
	for key, val := range mo.Elements {
		if i > 0 {
			out.WriteString(", ")
		}
		out.WriteString(key.String())
		out.WriteString(" :: ")
		out.WriteString(val.String())
		i++
	}
	out.WriteString("}")
	return out.String()
}

type FunctionObject struct {
	Parameters []uint16
	NumParams  int
	NumLocals  int
	ProtoID    uint32
	NativeFn   func([]Value) Value
	Body       interface{}
	Env        interface{}
}

func (*FunctionObject) objectMarker() {}

type RepeatObject struct {
	Value Value
	Count int64
}

func (*RepeatObject) objectMarker() {}

func (ro *RepeatObject) Inspect() string {
	return fmt.Sprintf("repeat(%v, %d)", ro.Value, ro.Count)
}

func (ro *RepeatObject) Get(index int64) Value {
	if index >= 0 && index < ro.Count {
		return ro.Value
	}
	return NewNilValue()
}

func (ro *RepeatObject) Len() int64 { return ro.Count }

type objectPool struct {
	objects []Object
}

var objPool = &objectPool{}

func AllocObject(o Object) uint32 {
	id := uint32(len(objPool.objects))
	objPool.objects = append(objPool.objects, o)
	return id
}

func NewIntValue(v int64) Value {
	return Value{Type: ValInt, Bits: uint64(v)}
}

func NewFloatValue(v float64) Value {
	if v == 0 {
		return Value{Type: ValFloat, Bits: 0}
	}
	if math.IsNaN(v) {
		return Value{Type: ValFloat, Bits: math.Float64bits(math.NaN())}
	}
	return Value{Type: ValFloat, Bits: math.Float64bits(v)}
}

func NewBoolValue(v bool) Value {
	if v {
		return Value{Type: ValBool, Bits: 1}
	}
	return Value{Type: ValBool}
}

func NewStringValue(s string) Value {
	return Value{Type: ValString, Bits: uint64(Intern(s))}
}

func NewListValue(v *ListObject) Value {
	return Value{Type: ValList, Bits: uint64(AllocObject(v))}
}

func NewMapValue(v *MapObject) Value {
	return Value{Type: ValMap, Bits: uint64(AllocObject(v))}
}

func NewFunctionValue(v *FunctionObject) Value {
	return Value{Type: ValFunction, Bits: uint64(AllocObject(v))}
}

func NewRepeatValue(v Value, count int64) Value {
	return Value{Type: ValRepeat, Bits: uint64(AllocObject(&RepeatObject{Value: v, Count: count}))}
}

func NewNullValue() Value {
	return Value{Type: ValNull}
}

func NewNilValue() Value {
	return Value{Type: ValNil}
}

func Null() Value {
	return Value{Type: ValNull}
}

func (v Value) IsNil() bool      { return v.Type == ValNil }
func (v Value) IsNull() bool     { return v.Type == ValNull }
func (v Value) IsInt() bool      { return v.Type == ValInt }
func (v Value) IsFloat() bool    { return v.Type == ValFloat }
func (v Value) IsBool() bool     { return v.Type == ValBool }
func (v Value) IsString() bool   { return v.Type == ValString }
func (v Value) IsList() bool     { return v.Type == ValList }
func (v Value) IsMap() bool      { return v.Type == ValMap }
func (v Value) IsFunction() bool { return v.Type == ValFunction }
func (v Value) IsRepeat() bool   { return v.Type == ValRepeat }
func (v Value) IsNumber() bool   { return v.Type == ValInt || v.Type == ValFloat }

func (v Value) Int() int64     { return int64(v.Bits) }
func (v Value) Float() float64 { return math.Float64frombits(v.Bits) }
func (v Value) Bool() bool     { return v.Bits != 0 }
func (v Value) Str() string    { return lookupString(uint32(v.Bits)) }

func (v Value) List() *ListObject {
	if v.Type != ValList {
		return nil
	}
	return objPool.objects[v.Bits].(*ListObject)
}

func (v Value) Map() *MapObject {
	if v.Type != ValMap {
		return nil
	}
	return objPool.objects[v.Bits].(*MapObject)
}

func (v Value) Function() *FunctionObject {
	if v.Type != ValFunction {
		return nil
	}
	return objPool.objects[v.Bits].(*FunctionObject)
}

func (v Value) Repeat() *RepeatObject {
	if v.Type != ValRepeat {
		return nil
	}
	return objPool.objects[v.Bits].(*RepeatObject)
}

func (v Value) Obj() Object {
	switch v.Type {
	case ValList, ValMap, ValFunction, ValRepeat:
		return objPool.objects[v.Bits]
	}
	return nil
}

func (v Value) ToFloat64() (float64, bool) {
	switch v.Type {
	case ValInt:
		return float64(int64(v.Bits)), true
	case ValFloat:
		return math.Float64frombits(v.Bits), true
	default:
		return 0, false
	}
}

func (v Value) ToInt64() (int64, bool) {
	switch v.Type {
	case ValInt:
		return int64(v.Bits), true
	case ValFloat:
		return int64(math.Float64frombits(v.Bits)), true
	default:
		return 0, false
	}
}

func Equal(a, b Value) bool {
	if a.Type != b.Type {
		return false
	}
	switch a.Type {
	case ValNil, ValNull:
		return true
	case ValInt, ValBool, ValString:
		return a.Bits == b.Bits
	case ValFloat:
		fa := math.Float64frombits(a.Bits)
		fb := math.Float64frombits(b.Bits)
		return fa == fb
	case ValList:
		la := a.List()
		lb := b.List()
		if la == nil || lb == nil {
			return false
		}
		if len(la.Elements) != len(lb.Elements) {
			return false
		}
		for i := range la.Elements {
			if !Equal(la.Elements[i], lb.Elements[i]) {
				return false
			}
		}
		return true
	case ValMap:
		ma := a.Map()
		mb := b.Map()
		if ma == nil || mb == nil {
			return false
		}
		if len(ma.Elements) != len(mb.Elements) {
			return false
		}
		for k, va := range ma.Elements {
			vb, ok := mb.Elements[k]
			if !ok {
				return false
			}
			if !Equal(va, vb) {
				return false
			}
		}
		return true
	case ValFunction:
		return a.Bits == b.Bits
	case ValRepeat:
		ra := a.Repeat()
		rb := b.Repeat()
		if ra == nil || rb == nil {
			return false
		}
		return ra.Count == rb.Count && Equal(ra.Value, rb.Value)
	default:
		return false
	}
}

func (v Value) String() string {
	switch v.Type {
	case ValNil:
		return "nil"
	case ValInt:
		return fmt.Sprintf("%d", int64(v.Bits))
	case ValFloat:
		return fmt.Sprintf("%g", math.Float64frombits(v.Bits))
	case ValBool:
		if v.Bits != 0 {
			return "true"
		}
		return "false"
	case ValString:
		return lookupString(uint32(v.Bits))
	case ValNull:
		return "null"
	case ValList:
		if int(v.Bits) < len(objPool.objects) {
			if lo, ok := objPool.objects[v.Bits].(*ListObject); ok {
				return lo.Inspect()
			}
		}
		return "[...]"
	case ValMap:
		if int(v.Bits) < len(objPool.objects) {
			if mo, ok := objPool.objects[v.Bits].(*MapObject); ok {
				return mo.Inspect()
			}
		}
		return "{...}"
	case ValFunction:
		return "function"
	case ValRepeat:
		if int(v.Bits) < len(objPool.objects) {
			if ro, ok := objPool.objects[v.Bits].(*RepeatObject); ok {
				return ro.Inspect()
			}
		}
		return "repeat(...)"
	default:
		return "unknown"
	}
}
