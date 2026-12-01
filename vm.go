package vm

import (
	"Tokype/bytecode"
	"Tokype/diagnostic"
	"Tokype/ffi"
	"Tokype/value"
	"bufio"
	"fmt"
	"math"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type VM struct {
	regs    []value.Value
	globals map[string]value.Value
	protos  []*bytecode.FunctionProto
	fnPool  []*value.FunctionObject
	libs    map[string]map[string]interface{}

	ffiLibs    map[string]*ffi.Library
	currentFFI *ffi.Library
	ffiFns     map[string]uintptr

	stepLimit  int64
	stepsTaken int64

	memLimit int64
	memCheck int64

	maxDepth int
	depth    int

	filename    string
	diagnostics *diagnostic.List
}

var vmStartTime = time.Now()
var vmReader = bufio.NewReader(os.Stdin)

func NewVM(protos []*bytecode.FunctionProto, libs map[string]map[string]interface{}, stepLimit int64, memLimit int64) *VM {
	return &VM{
		regs:      make([]value.Value, 1024),
		globals:   make(map[string]value.Value),
		protos:    protos,
		fnPool:    make([]*value.FunctionObject, 0, 64),
		libs:      libs,
		ffiLibs:   make(map[string]*ffi.Library),
		ffiFns:    make(map[string]uintptr),
		stepLimit: stepLimit,
		memLimit:  memLimit,
		memCheck:  0,
		maxDepth:  10000,
		depth:     0,
	}
}

func (vm *VM) SetFilename(name string)           { vm.filename = name }
func (vm *VM) SetDiagnostics(d *diagnostic.List) { vm.diagnostics = d }

func (vm *VM) Globals() map[string]value.Value {
	return vm.globals
}

func (vm *VM) Run(proto *bytecode.FunctionProto, args []value.Value) (result value.Value) {
	defer func() {
		if r := recover(); r != nil {
			if rtErr, ok := r.(*value.RuntimeError); ok {
				fmt.Printf("Runtime error: %s\n", rtErr.Error())
				result = value.NewNilValue()
				os.Exit(1)
				return
			}
			panic(r)
		}
	}()
	base := 0
	for base+proto.MaxReg > len(vm.regs) {
		vm.regs = append(vm.regs, value.NewNilValue())
	}
	for i := 0; i < proto.NumParams && i < len(args); i++ {
		vm.regs[base+i] = args[i]
	}
	for i := proto.NumParams; i < proto.NumLocals; i++ {
		vm.regs[base+i] = value.NewNilValue()
	}
	return vm.run(proto, base)
}

func (vm *VM) run(proto *bytecode.FunctionProto, base int) (result value.Value) {
	code := proto.Code
	pc := 0

	for {
		if pc < 0 || pc >= len(code) {
			panic(value.NewRuntimeError(
				fmt.Sprintf("pc out of bounds: %d (code len %d, proto %q)", pc, len(code), proto.Name), 0, 0))
		}
		ins := code[pc]
		pc++

		if vm.stepLimit > 0 {
			vm.stepsTaken++
			if vm.stepsTaken > vm.stepLimit {
				panic(value.NewRuntimeError("instruction limit exceeded", 0, 0))
			}
		}

		if vm.memLimit > 0 {
			vm.memCheck++
			if vm.memCheck >= 100000 {
				vm.memCheck = 0
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				if int64(m.HeapAlloc) > vm.memLimit {
					panic(value.NewRuntimeError(
						fmt.Sprintf("memory limit exceeded: %d MB > %d MB", m.HeapAlloc/1024/1024, vm.memLimit/1024/1024), 0, 0))
				}
				if int64(m.HeapAlloc) > vm.memLimit*8/10 {
					runtime.GC()
				}
			}
		}

		switch ins.Op {
		case bytecode.OpLoadInt:
			vm.regs[base+int(ins.A)] = value.NewIntValue(ins.Imm)

		case bytecode.OpLoadConst:
			vm.regs[base+int(ins.A)] = constToValue(proto.Constants[ins.K])

		case bytecode.OpLoadLocal:
			vm.regs[base+int(ins.A)] = vm.regs[base+int(ins.B)]

		case bytecode.OpStoreLocal:
			vm.regs[base+int(ins.A)] = vm.regs[base+int(ins.B)]

		case bytecode.OpLoadGlobal:
			name := proto.Constants[ins.K].Str
			if v, ok := vm.globals[name]; ok {
				vm.regs[base+int(ins.A)] = v
				break
			}
			if idx := strings.IndexByte(name, '_'); idx > 0 {
				ns := name[:idx]
				short := name[idx+1:]
				if lib, ok := vm.libs[ns]; ok {
					if val, ok := lib[short]; ok {
						if v := convertLibValue(val); !v.IsNil() {
							vm.regs[base+int(ins.A)] = v
							break
						}
					}
				}
			}
			vm.regs[base+int(ins.A)] = value.NewNilValue()

		case bytecode.OpStoreGlobal:
			name := proto.Constants[ins.K].Str
			vm.globals[name] = vm.regs[base+int(ins.A)]

		case bytecode.OpMove:
			vm.regs[base+int(ins.A)] = vm.regs[base+int(ins.B)]

		case bytecode.OpAdd:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewIntValue(l.Int() + r.Int())
			} else {
				vm.regs[base+int(ins.A)] = binOp(l, r, "+")
			}

		case bytecode.OpSub:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewIntValue(l.Int() - r.Int())
			} else {
				vm.regs[base+int(ins.A)] = binOp(l, r, "-")
			}

		case bytecode.OpMul:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewIntValue(l.Int() * r.Int())
			} else {
				vm.regs[base+int(ins.A)] = binOp(l, r, "*")
			}

		case bytecode.OpDiv:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			vm.regs[base+int(ins.A)] = binOp(l, r, "/")

		case bytecode.OpMod:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			vm.regs[base+int(ins.A)] = binOp(l, r, "%")

		case bytecode.OpNeg:
			r := vm.regs[base+int(ins.B)]
			switch r.Type {
			case value.ValInt:
				vm.regs[base+int(ins.A)] = value.NewIntValue(-r.Int())
			case value.ValFloat:
				vm.regs[base+int(ins.A)] = value.NewFloatValue(-r.Float())
			default:
				panic(value.NewRuntimeError("unknown operator: -"+r.Type.String(), 0, 0))
			}

		case bytecode.OpNot:
			r := vm.regs[base+int(ins.B)]
			if r.Type == value.ValBool {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(!r.Bool())
			} else {
				panic(value.NewRuntimeError("!"+r.Type.String()+" is not supported", 0, 0))
			}

		case bytecode.OpEq:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() == r.Int())
			} else if l.IsNumber() && r.IsNumber() {
				lf, _ := l.ToFloat64()
				rf, _ := r.ToFloat64()
				vm.regs[base+int(ins.A)] = value.NewBoolValue(lf == rf)
			} else {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(value.Equal(l, r))
			}

		case bytecode.OpNeq:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() != r.Int())
			} else if l.IsNumber() && r.IsNumber() {
				lf, _ := l.ToFloat64()
				rf, _ := r.ToFloat64()
				vm.regs[base+int(ins.A)] = value.NewBoolValue(lf != rf)
			} else {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(!value.Equal(l, r))
			}

		case bytecode.OpLt:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() < r.Int())
			} else {
				vm.regs[base+int(ins.A)] = cmpOp(l, r, "<")
			}

		case bytecode.OpGt:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() > r.Int())
			} else {
				vm.regs[base+int(ins.A)] = cmpOp(l, r, ">")
			}

		case bytecode.OpLte:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() <= r.Int())
			} else {
				vm.regs[base+int(ins.A)] = cmpOp(l, r, "<=")
			}

		case bytecode.OpGte:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() >= r.Int())
			} else {
				vm.regs[base+int(ins.A)] = cmpOp(l, r, ">=")
			}

		case bytecode.OpJump:
			pc = int(ins.Imm)

		case bytecode.OpJumpIfFalse:
			if !isTruthy(vm.regs[base+int(ins.A)]) {
				pc = int(ins.Imm)
			}

		case bytecode.OpJumpIfTrue:
			if isTruthy(vm.regs[base+int(ins.A)]) {
				pc = int(ins.Imm)
			}

		case bytecode.OpCall:
			fnName := proto.Constants[ins.K].Str
			if idx := strings.IndexByte(fnName, '.'); idx >= 0 {
				ns := fnName[:idx]
				fnShort := fnName[idx+1:]

				if lib, ok := vm.libs[ns]; ok {
					if fn, ok := lib[fnShort]; ok {
						argsStart := base + int(ins.B)
						nargs := int(ins.C)
						args := vm.regs[argsStart : argsStart+nargs]
						result := callGoFunc(fn, args)
						vm.regs[base+int(ins.A)] = result
						break
					}
				}

				prefixed := ns + "_" + fnShort
				if v, ok := vm.globals[prefixed]; ok && v.Type == value.ValFunction {
					argsStart := base + int(ins.B)
					nargs := int(ins.C)
					newBase := base + proto.MaxReg
					result := vm.callFunctionAt(v.Function(), argsStart, nargs, newBase)
					vm.regs[base+int(ins.A)] = result
					break
				}
			}
			fnVal, ok := vm.globals[fnName]
			if !ok || fnVal.Type != value.ValFunction {
				panic(value.NewRuntimeError(fmt.Sprintf("function '%s' not found", fnName), 0, 0))
			}
			fnObj := fnVal.Function()
			argsStart := base + int(ins.B)
			nargs := int(ins.C)
			newBase := base + proto.MaxReg
			result := vm.callFunctionAt(fnObj, argsStart, nargs, newBase)
			vm.regs[base+int(ins.A)] = result

		case bytecode.OpCallSelf:
			argsStart := base + int(ins.B)
			nargs := int(ins.C)
			newBase := base + proto.MaxReg
			for newBase+proto.MaxReg > len(vm.regs) {
				vm.regs = append(vm.regs, value.NewNilValue())
			}
			for i := 0; i < proto.NumParams && i < nargs; i++ {
				vm.regs[newBase+i] = vm.regs[argsStart+i]
			}
			for i := proto.NumParams; i < proto.NumLocals; i++ {
				vm.regs[newBase+i] = value.NewNilValue()
			}
			vm.depth++
			if vm.depth > vm.maxDepth {
				vm.depth--
				panic(value.NewRuntimeError(
					fmt.Sprintf("stack overflow: recursion depth exceeded (%d)", vm.maxDepth), 0, 0))
			}
			result := vm.run(proto, newBase)
			vm.depth--
			vm.regs[base+int(ins.A)] = result

		case bytecode.OpCallValue:
			argsStart := base + int(ins.B)
			nargs := int(ins.C)
			fnReg := base + int(ins.Imm)

			fnVal := vm.regs[fnReg]
			if fnVal.Type != value.ValFunction {
				panic(value.NewRuntimeError("cannot call non-function value", 0, 0))
			}
			fnObj := fnVal.Function()
			if fnObj == nil {
				panic(value.NewRuntimeError("invalid function object", 0, 0))
			}
			newBase := base + proto.MaxReg
			result := vm.callFunctionAt(fnObj, argsStart, nargs, newBase)
			vm.regs[base+int(ins.A)] = result

		case bytecode.OpCallNative:
			argsStart := base + int(ins.B)
			nargs := int(ins.C)
			vm.regs[base+int(ins.A)] = vm.callNative(int(ins.K), argsStart, nargs)

		case bytecode.OpCallFFI:
			fnName := proto.Constants[ins.K].Str
			if vm.currentFFI == nil {
				panic(value.NewRuntimeError("ffi: no library loaded (call ffi.load first)", 0, 0))
			}
			fn, ok := vm.ffiFns[fnName]
			if !ok {
				var err error
				fn, err = vm.currentFFI.GetSymbol(fnName)
				if err != nil {
					panic(value.NewRuntimeError("ffi: symbol not found: "+fnName, 0, 0))
				}
				vm.ffiFns[fnName] = fn
			}
			argsStart := base + int(ins.B)
			nargs := int(ins.C)
			uargs := make([]uintptr, nargs)
			for i := 0; i < nargs; i++ {
				a := vm.regs[argsStart+i]
				switch a.Type {
				case value.ValInt:
					uargs[i] = uintptr(a.Int())
				case value.ValBool:
					if a.Bool() {
						uargs[i] = 1
					} else {
						uargs[i] = 0
					}
				default:
					panic(value.NewRuntimeError("ffi: unsupported argument type "+a.Type.String(), 0, 0))
				}
			}
			res, err := ffi.CallInt(fn, uargs...)
			if err != nil {
				panic(value.NewRuntimeError("ffi: "+err.Error(), 0, 0))
			}
			vm.regs[base+int(ins.A)] = value.NewIntValue(int64(res))

		case bytecode.OpReturn:
			return vm.regs[base+int(ins.A)]

		case bytecode.OpNewList:
			start := base + int(ins.B)
			n := int(ins.C)
			elements := make([]value.Value, n)
			copy(elements, vm.regs[start:start+n])
			vm.regs[base+int(ins.A)] = value.NewListValue(&value.ListObject{Elements: elements})

		case bytecode.OpNewMap:
			start := base + int(ins.B)
			n := int(ins.C)
			m := make(map[value.Value]value.Value, n)
			for i := 0; i < n; i++ {
				k := vm.regs[start+i*2]
				v := vm.regs[start+i*2+1]
				m[k] = v
			}
			vm.regs[base+int(ins.A)] = value.NewMapValue(&value.MapObject{Elements: m})

		case bytecode.OpIndexGet:
			l := vm.regs[base+int(ins.B)]
			idx := vm.regs[base+int(ins.C)]
			vm.regs[base+int(ins.A)] = indexGet(l, idx)

		case bytecode.OpIndexSet:
			l := vm.regs[base+int(ins.A)]
			idx := vm.regs[base+int(ins.B)]
			val := vm.regs[base+int(ins.C)]
			switch l.Type {
			case value.ValMap:
				m := l.Map()
				if m == nil {
					panic(value.NewRuntimeError("invalid map object", 0, 0))
				}
				m.Elements[idx] = val
			case value.ValList:
				list := l.List()
				if list == nil {
					panic(value.NewRuntimeError("invalid list object", 0, 0))
				}
				i, ok := idx.ToInt64()
				if !ok {
					panic(value.NewRuntimeError("index must be a number", 0, 0))
				}
				if i < 0 || i >= int64(len(list.Elements)) {
					panic(value.NewRuntimeError(fmt.Sprintf("index %d out of bounds", i), 0, 0))
				}
				list.Elements[i] = val
			default:
				indexSet(l, idx, val)
			}

		case bytecode.OpMakeClosure:
			fnIdx := proto.Constants[ins.K].FnIdx
			fnObj := &value.FunctionObject{
				ProtoID:   fnIdx,
				NumParams: vm.protos[fnIdx].NumParams,
				NumLocals: vm.protos[fnIdx].NumLocals,
			}
			vm.regs[base+int(ins.A)] = value.NewFunctionValue(fnObj)

		case bytecode.OpSlice:
			list := vm.regs[base+int(ins.B)]
			if list.Type == value.ValRepeat {
				ro := list.Repeat()
				if ro == nil {
					panic(value.NewRuntimeError("invalid repeat object", 0, 0))
				}
				start, _ := vm.regs[base+int(ins.C)].ToInt64()
				var end int64
				if ins.Imm == -1 {
					end = ro.Count
				} else {
					end, _ = vm.regs[base+int(ins.Imm)].ToInt64()
				}
				if start < 0 {
					start = 0
				}
				if end > ro.Count {
					end = ro.Count
				}
				if start > end {
					start = end
				}
				out := make([]value.Value, 0, end-start)
				for i := start; i < end; i++ {
					out = append(out, ro.Value)
				}
				vm.regs[base+int(ins.A)] = value.NewListValue(&value.ListObject{Elements: out})
				break
			}
			if list.Type != value.ValList {
				panic(value.NewRuntimeError("slicing works only with lists; got "+list.Type.String(), 0, 0))
			}
			lo := list.List()
			if lo == nil {
				panic(value.NewRuntimeError("invalid list object", 0, 0))
			}
			start, _ := vm.regs[base+int(ins.C)].ToInt64()
			var end int64
			if ins.Imm == -1 {
				end = int64(len(lo.Elements))
			} else {
				end, _ = vm.regs[base+int(ins.Imm)].ToInt64()
			}
			if start < 0 {
				start = 0
			}
			if end > int64(len(lo.Elements)) {
				end = int64(len(lo.Elements))
			}
			if start > end {
				vm.regs[base+int(ins.A)] = value.NewListValue(&value.ListObject{Elements: []value.Value{}})
				break
			}
			vm.regs[base+int(ins.A)] = value.NewListValue(&value.ListObject{
				Elements: lo.Elements[start:end],
			})

		case bytecode.OpHalt:
			return value.NewNilValue()

		case bytecode.OpAddLI:
			l := vm.regs[base+int(ins.B)]
			if l.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewIntValue(l.Int() + ins.Imm)
			} else {
				vm.regs[base+int(ins.A)] = binOp(l, value.NewIntValue(ins.Imm), "+")
			}

		case bytecode.OpSubLI:
			l := vm.regs[base+int(ins.B)]
			if l.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewIntValue(l.Int() - ins.Imm)
			} else {
				vm.regs[base+int(ins.A)] = binOp(l, value.NewIntValue(ins.Imm), "-")
			}

		case bytecode.OpMulLI:
			l := vm.regs[base+int(ins.B)]
			if l.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewIntValue(l.Int() * ins.Imm)
			} else {
				vm.regs[base+int(ins.A)] = binOp(l, value.NewIntValue(ins.Imm), "*")
			}

		case bytecode.OpLtLI:
			l := vm.regs[base+int(ins.B)]
			if l.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() < ins.Imm)
			} else {
				vm.regs[base+int(ins.A)] = cmpOp(l, value.NewIntValue(ins.Imm), "<")
			}

		case bytecode.OpGtLI:
			l := vm.regs[base+int(ins.B)]
			if l.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() > ins.Imm)
			} else {
				vm.regs[base+int(ins.A)] = cmpOp(l, value.NewIntValue(ins.Imm), ">")
			}

		case bytecode.OpLteLI:
			l := vm.regs[base+int(ins.B)]
			if l.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() <= ins.Imm)
			} else {
				vm.regs[base+int(ins.A)] = cmpOp(l, value.NewIntValue(ins.Imm), "<=")
			}

		case bytecode.OpGteLI:
			l := vm.regs[base+int(ins.B)]
			if l.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() >= ins.Imm)
			} else {
				vm.regs[base+int(ins.A)] = cmpOp(l, value.NewIntValue(ins.Imm), ">=")
			}

		case bytecode.OpEqLI:
			l := vm.regs[base+int(ins.B)]
			if l.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() == ins.Imm)
			} else {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(value.Equal(l, value.NewIntValue(ins.Imm)))
			}

		case bytecode.OpNeqLI:
			l := vm.regs[base+int(ins.B)]
			if l.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() != ins.Imm)
			} else {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(!value.Equal(l, value.NewIntValue(ins.Imm)))
			}

		case bytecode.OpAddLL:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewIntValue(l.Int() + r.Int())
			} else {
				vm.regs[base+int(ins.A)] = binOp(l, r, "+")
			}

		case bytecode.OpSubLL:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewIntValue(l.Int() - r.Int())
			} else {
				vm.regs[base+int(ins.A)] = binOp(l, r, "-")
			}

		case bytecode.OpMulLL:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewIntValue(l.Int() * r.Int())
			} else {
				vm.regs[base+int(ins.A)] = binOp(l, r, "*")
			}

		case bytecode.OpLtLL:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() < r.Int())
			} else {
				vm.regs[base+int(ins.A)] = cmpOp(l, r, "<")
			}

		case bytecode.OpGtLL:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() > r.Int())
			} else {
				vm.regs[base+int(ins.A)] = cmpOp(l, r, ">")
			}

		case bytecode.OpLteLL:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() <= r.Int())
			} else {
				vm.regs[base+int(ins.A)] = cmpOp(l, r, "<=")
			}

		case bytecode.OpGteLL:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() >= r.Int())
			} else {
				vm.regs[base+int(ins.A)] = cmpOp(l, r, ">=")
			}

		case bytecode.OpEqLL:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() == r.Int())
			} else if l.IsNumber() && r.IsNumber() {
				lf, _ := l.ToFloat64()
				rf, _ := r.ToFloat64()
				vm.regs[base+int(ins.A)] = value.NewBoolValue(lf == rf)
			} else {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(value.Equal(l, r))
			}

		case bytecode.OpNeqLL:
			l := vm.regs[base+int(ins.B)]
			r := vm.regs[base+int(ins.C)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(l.Int() != r.Int())
			} else if l.IsNumber() && r.IsNumber() {
				lf, _ := l.ToFloat64()
				rf, _ := r.ToFloat64()
				vm.regs[base+int(ins.A)] = value.NewBoolValue(lf != rf)
			} else {
				vm.regs[base+int(ins.A)] = value.NewBoolValue(!value.Equal(l, r))
			}

		case bytecode.OpAddStoreLL:
			l := vm.regs[base+int(ins.A)]
			r := vm.regs[base+int(ins.B)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewIntValue(l.Int() + r.Int())
			} else {
				vm.regs[base+int(ins.A)] = binOp(l, r, "+")
			}

		case bytecode.OpSubStoreLL:
			l := vm.regs[base+int(ins.A)]
			r := vm.regs[base+int(ins.B)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewIntValue(l.Int() - r.Int())
			} else {
				vm.regs[base+int(ins.A)] = binOp(l, r, "-")
			}

		case bytecode.OpMulStoreLL:
			l := vm.regs[base+int(ins.A)]
			r := vm.regs[base+int(ins.B)]
			if l.Type == value.ValInt && r.Type == value.ValInt {
				vm.regs[base+int(ins.A)] = value.NewIntValue(l.Int() * r.Int())
			} else {
				vm.regs[base+int(ins.A)] = binOp(l, r, "*")
			}
		}
	}
}

func isTruthy(v value.Value) bool {
	if v.Type == value.ValBool {
		return v.Bool()
	}
	if v.IsNil() || v.IsNull() {
		return false
	}
	return true
}

func constToValue(c bytecode.Constant) value.Value {
	switch c.Kind {
	case bytecode.ConstInt:
		return value.NewIntValue(c.Int)
	case bytecode.ConstFloat:
		return value.NewFloatValue(c.Float)
	case bytecode.ConstString:
		return value.NewStringValue(c.Str)
	case bytecode.ConstBool:
		return value.NewBoolValue(c.Bool)
	case bytecode.ConstNull:
		return value.NewNullValue()
	case bytecode.ConstNil:
		return value.NewNilValue()
	}
	return value.NewNilValue()
}

func binOp(l, r value.Value, op string) value.Value {
	if l.IsNumber() && r.IsNumber() {
		if l.Type == value.ValInt && r.Type == value.ValInt {
			a, b := l.Int(), r.Int()
			switch op {
			case "+":
				return value.NewIntValue(a + b)
			case "-":
				return value.NewIntValue(a - b)
			case "*":
				return value.NewIntValue(a * b)
			case "/":
				if b == 0 {
					panic(value.NewRuntimeError("division by zero", 0, 0))
				}
				if a%b == 0 {
					return value.NewIntValue(a / b)
				}
				return value.NewFloatValue(float64(a) / float64(b))
			case "%":
				if b == 0 {
					panic(value.NewRuntimeError("modulo by zero", 0, 0))
				}
				return value.NewIntValue(a % b)
			}
		}
		lf, _ := l.ToFloat64()
		rf, _ := r.ToFloat64()
		switch op {
		case "+":
			return value.NewFloatValue(lf + rf)
		case "-":
			return value.NewFloatValue(lf - rf)
		case "*":
			return value.NewFloatValue(lf * rf)
		case "/":
			if rf == 0 {
				panic(value.NewRuntimeError("division by zero", 0, 0))
			}
			return value.NewFloatValue(lf / rf)
		}
	}

	if op == "+" && (l.Type == value.ValString || r.Type == value.ValString) {
		return value.NewStringValue(l.String() + r.String())
	}

	if op == "-" && l.Type == value.ValString && r.Type == value.ValString {
		result := l.Str()
		for _, ch := range r.Str() {
			result = strings.ReplaceAll(result, string(ch), "")
		}
		return value.NewStringValue(result)
	}

	if op == "-" && l.Type == value.ValList && r.Type == value.ValList {
		leftList := l.List()
		rightList := r.List()
		if leftList == nil || rightList == nil {
			return value.NewNilValue()
		}
		newElements := []value.Value{}
		for _, el := range leftList.Elements {
			found := false
			for _, rem := range rightList.Elements {
				if value.Equal(el, rem) {
					found = true
					break
				}
			}
			if !found {
				newElements = append(newElements, el)
			}
		}
		return value.NewListValue(&value.ListObject{Elements: newElements})
	}

	if op == "-" && l.Type == value.ValList && r.Type != value.ValList {
		list := l.List()
		if list == nil {
			return value.NewNilValue()
		}
		newElements := []value.Value{}
		for _, el := range list.Elements {
			if !value.Equal(el, r) {
				newElements = append(newElements, el)
			}
		}
		return value.NewListValue(&value.ListObject{Elements: newElements})
	}

	if op == "*" && l.Type == value.ValString && r.Type == value.ValInt {
		n := r.Int()
		if n <= 0 {
			return value.NewStringValue("")
		}

		if int64(len(l.Str()))*n > 100_000_000 {
			panic(value.NewRuntimeError("string repeat too large", 0, 0))
		}
		return value.NewStringValue(strings.Repeat(l.Str(), int(n)))
	}

	if op == "*" && l.Type == value.ValList && r.Type == value.ValInt {
		list := l.List()
		if list == nil {
			return value.NewNilValue()
		}
		n := r.Int()
		if n <= 0 {
			return value.NewListValue(&value.ListObject{Elements: []value.Value{}})
		}
		// защита от OOM
		if int64(len(list.Elements))*n > 100_000_000 {
			panic(value.NewRuntimeError("list repeat too large", 0, 0))
		}
		out := make([]value.Value, 0, int64(len(list.Elements))*n)
		for i := int64(0); i < n; i++ {
			out = append(out, list.Elements...)
		}
		return value.NewListValue(&value.ListObject{Elements: out})
	}

	if op == "+" || op == "-" || op == "*" || op == "/" || op == "%" {
		panic(value.NewRuntimeError(
			fmt.Sprintf("unsupported operand types: %s %s %s", l.Type, op, r.Type), 0, 0))
	}
	return value.NewNilValue()
}

func cmpOp(l, r value.Value, op string) value.Value {
	if !l.IsNumber() || !r.IsNumber() {
		return value.NewNilValue()
	}
	lf, _ := l.ToFloat64()
	rf, _ := r.ToFloat64()
	switch op {
	case "<":
		return value.NewBoolValue(lf < rf)
	case ">":
		return value.NewBoolValue(lf > rf)
	case "<=":
		return value.NewBoolValue(lf <= rf)
	case ">=":
		return value.NewBoolValue(lf >= rf)
	}
	return value.NewNilValue()
}

func indexGet(l, idx value.Value) value.Value {
	switch l.Type {
	case value.ValList:
		list := l.List()
		if list == nil {
			panic(value.NewRuntimeError("invalid list object", 0, 0))
		}
		i, ok := idx.ToInt64()
		if !ok {
			panic(value.NewRuntimeError("index must be a number", 0, 0))
		}
		if i < 0 || i >= int64(len(list.Elements)) {
			panic(value.NewRuntimeError(
				fmt.Sprintf("index %d out of bounds (length: %d)", i, len(list.Elements)), 0, 0))
		}
		return list.Elements[i]
	case value.ValMap:
		m := l.Map()
		if m == nil {
			panic(value.NewRuntimeError("invalid map object", 0, 0))
		}
		if v, ok := m.Elements[idx]; ok {
			return v
		}
		panic(value.NewRuntimeError(
			fmt.Sprintf("key %v not found in the dictionary", idx), 0, 0))
	case value.ValRepeat:
		ro := l.Repeat()
		if ro == nil {
			panic(value.NewRuntimeError("invalid repeat object", 0, 0))
		}
		i, ok := idx.ToInt64()
		if !ok {
			panic(value.NewRuntimeError("index must be a number", 0, 0))
		}
		if i < 0 || i >= ro.Count {
			panic(value.NewRuntimeError(
				fmt.Sprintf("index %d out of bounds (length: %d)", i, ro.Count), 0, 0))
		}
		return ro.Value
	}
	panic(value.NewRuntimeError(
		fmt.Sprintf("indexing is not supported for the type %s", l.Type.String()), 0, 0))
}

func indexSet(l, idx, val value.Value) {
	switch l.Type {
	case value.ValList:
		list := l.List()
		if list == nil {
			panic(value.NewRuntimeError("invalid list object", 0, 0))
		}
		i, ok := idx.ToInt64()
		if !ok {
			panic(value.NewRuntimeError("index must be a number", 0, 0))
		}
		if i < 0 || i >= int64(len(list.Elements)) {
			panic(value.NewRuntimeError(fmt.Sprintf("index %d out of bounds", i), 0, 0))
		}
		list.Elements[i] = val
	case value.ValMap:
		m := l.Map()
		if m == nil {
			panic(value.NewRuntimeError("invalid map object", 0, 0))
		}
		m.Elements[idx] = val
	default:
		panic(value.NewRuntimeError(
			fmt.Sprintf("index assignment not supported for %s", l.Type.String()), 0, 0))
	}
}

func (vm *VM) callNative(idx, argsStart, nargs int) value.Value {
	args := vm.regs[argsStart : argsStart+nargs]
	switch idx {
	case 0:
		for i, a := range args {
			if i > 0 {
				fmt.Print(" ")
			}
			if !a.IsNil() {
				fmt.Print(a.String())
			}
		}
		fmt.Println()
		return value.NewNilValue()

	case 1:
		if len(args) > 0 {
			fmt.Print(args[0].String())
		}
		line, _ := vmReader.ReadString('\n')
		line = strings.TrimSpace(line)
		if num, err := strconv.ParseFloat(line, 64); err == nil {
			if num == float64(int64(num)) {
				return value.NewIntValue(int64(num))
			}
			return value.NewFloatValue(num)
		}
		if num, err := strconv.ParseInt(line, 10, 64); err == nil {
			return value.NewIntValue(num)
		}
		return value.NewStringValue(line)

	case 2:
		if len(args) != 0 {
			panic(value.NewRuntimeError("arguments cannot be passed", 0, 0))
		}
		return value.NewFloatValue(time.Since(vmStartTime).Seconds())

	case 3:
		if len(args) != 1 {
			panic(value.NewRuntimeError("len requires 1 argument", 0, 0))
		}
		a := args[0]
		switch a.Type {
		case value.ValList:
			if l := a.List(); l != nil {
				return value.NewIntValue(int64(len(l.Elements)))
			}
		case value.ValString:
			return value.NewIntValue(int64(len(a.Str())))
		case value.ValMap:
			if m := a.Map(); m != nil {
				return value.NewIntValue(int64(len(m.Elements)))
			}
		case value.ValRepeat:
			if ro := a.Repeat(); ro != nil {
				return value.NewIntValue(ro.Count)
			}
		}
		panic(value.NewRuntimeError(
			fmt.Sprintf("len() is not supported for the type %s", a.Type.String()), 0, 0))

	case 4:
		if nargs != 2 {
			panic(value.NewRuntimeError("push() requires 2 arguments (a list and an element)", 0, 0))
		}
		if l := args[0].List(); l != nil {
			l.Elements = append(l.Elements, args[1])
			return args[0]
		}
		panic(value.NewRuntimeError("push() works only with lists", 0, 0))

	case 5:
		if nargs != 1 {
			panic(value.NewRuntimeError("pop() requires 1 argument (a list)", 0, 0))
		}
		listArg := args[0]
		if listArg.Type != value.ValList {
			panic(value.NewRuntimeError("pop() works only with lists", 0, 0))
		}
		list := listArg.List()
		if list == nil || len(list.Elements) == 0 {
			panic(value.NewRuntimeError("pop() on an empty list", 0, 0))
		}
		newList := &value.ListObject{
			Elements: list.Elements[:len(list.Elements)-1],
		}
		return value.NewListValue(newList)

	case 6:
		if nargs != 1 {
			panic(value.NewRuntimeError("first() requires 1 argument (a list)", 0, 0))
		}
		listArg := args[0]
		if listArg.Type != value.ValList {
			panic(value.NewRuntimeError("first() works only with lists", 0, 0))
		}
		list := listArg.List()
		if list == nil || len(list.Elements) == 0 {
			return value.NewNilValue()
		}
		return list.Elements[0]

	case 7:
		if nargs != 1 {
			panic(value.NewRuntimeError("rest() requires 1 argument (a list)", 0, 0))
		}
		listArg := args[0]
		if listArg.Type != value.ValList {
			panic(value.NewRuntimeError("rest() works only with lists", 0, 0))
		}
		list := listArg.List()
		if list == nil {
			panic(value.NewRuntimeError("invalid list object", 0, 0))
		}
		if len(list.Elements) == 0 {
			return value.NewListValue(&value.ListObject{Elements: []value.Value{}})
		}
		return value.NewListValue(&value.ListObject{Elements: list.Elements[1:]})

	case 8:
		if nargs != 2 {
			panic(value.NewRuntimeError("contains() requires 2 arguments (list and element)", 0, 0))
		}
		listArg := args[0]
		elemArg := args[1]
		if listArg.Type != value.ValList {
			panic(value.NewRuntimeError("contains() works only with lists", 0, 0))
		}
		list := listArg.List()
		if list == nil {
			panic(value.NewRuntimeError("invalid list object", 0, 0))
		}
		for _, el := range list.Elements {
			if el == elemArg {
				return value.NewBoolValue(true)
			}
		}
		return value.NewBoolValue(false)

	case 9:
		if len(args) != 1 {
			panic(value.NewRuntimeError("negate() requires exactly 1 argument", 0, 0))
		}
		a := args[0]
		if a.Type == value.ValInt {
			return value.NewIntValue(-a.Int())
		}
		if a.Type == value.ValFloat {
			return value.NewFloatValue(-a.Float())
		}
		panic(value.NewRuntimeError(
			fmt.Sprintf("negate() works only with numbers, got %s", a.Type.String()), 0, 0))

	case 10:
		if len(args) != 2 {
			panic(value.NewRuntimeError("repeat() requires 2 arguments (value, count)", 0, 0))
		}
		count, ok := args[1].ToInt64()
		if !ok {
			panic(value.NewRuntimeError("count must be a number", 0, 0))
		}
		if count < 0 || count > 1000000000 {
			panic(value.NewRuntimeError(
				fmt.Sprintf("count %d is too large (max 1,000,000,000)", count), 0, 0))
		}
		if count <= 100000 {
			elements := make([]value.Value, count)
			for i := int64(0); i < count; i++ {
				elements[i] = args[0]
			}
			return value.NewListValue(&value.ListObject{Elements: elements})
		}
		if vm.memLimit > 0 && count*16 > vm.memLimit {
			panic(value.NewRuntimeError(
				fmt.Sprintf("repeat too large: %d elements (%d MB) > %d MB",
					count, count*16/1024/1024, vm.memLimit/1024/1024), 0, 0))
		}
		return value.NewRepeatValue(args[0], count)

	case 11:
		if nargs != 2 {
			panic(value.NewRuntimeError("reserve() requires 2 arguments (list, capacity)", 0, 0))
		}
		capacity, ok := args[1].ToInt64()
		if !ok {
			panic(value.NewRuntimeError("capacity must be a number", 0, 0))
		}
		if capacity < 0 {
			panic(value.NewRuntimeError("capacity cannot be negative", 0, 0))
		}
		if capacity > 100000000 {
			panic(value.NewRuntimeError(
				fmt.Sprintf("capacity %d is too large (max 100,000,000)", capacity), 0, 0))
		}

		if vm.memLimit > 0 && capacity*16 > vm.memLimit {
			panic(value.NewRuntimeError(
				fmt.Sprintf("reserve too large: %d elements (%d MB) > %d MB",
					capacity, capacity*16/1024/1024, vm.memLimit/1024/1024), 0, 0))
		}

		newList := &value.ListObject{Elements: make([]value.Value, 0, capacity)}
		if l := args[0].List(); l != nil {
			newList.Elements = append(newList.Elements, l.Elements...)
		}
		return value.NewListValue(newList)

	case 12:
		if nargs != 1 {
			panic(value.NewRuntimeError("ffi.load requires 1 argument", 0, 0))
		}
		path := args[0].Str()
		lib, err := ffi.LoadLibrary(path)
		if err != nil {
			panic(value.NewRuntimeError("ffi.load: "+err.Error(), 0, 0))
		}
		vm.ffiLibs[path] = lib
		vm.currentFFI = lib
		ffi.SetCurrentLib(lib)
		return value.NewBoolValue(true)

	case 13:
		if nargs != 1 {
			panic(value.NewRuntimeError("ffi.readString requires 1 argument", 0, 0))
		}
		ptr := uintptr(args[0].Int())
		return value.NewStringValue(ffi.ReadString(ptr))

	case 14:
		if nargs != 1 {
			panic(value.NewRuntimeError("ffi.writeString requires 1 argument", 0, 0))
		}
		s := args[0].Str()
		ptr, err := ffi.WriteString(s)
		if err != nil {
			panic(value.NewRuntimeError("ffi.writeString: "+err.Error(), 0, 0))
		}
		return value.NewIntValue(int64(ptr))

	case 15:
		if nargs != 1 {
			panic(value.NewRuntimeError("ffi.freeString requires 1 argument", 0, 0))
		}
		ptr := uintptr(args[0].Int())
		ffi.FreeString(ptr)
		return value.NewNilValue()

	case 16:
		if nargs != 1 {
			panic(value.NewRuntimeError("ffi.asInt32 requires 1 argument", 0, 0))
		}
		x := args[0].Int()
		return value.NewIntValue(int64(int32(uint32(x))))
	case 17:
		if nargs != 1 {
			panic(value.NewRuntimeError("ffi.asBool requires 1 argument", 0, 0))
		}
		return value.NewBoolValue(args[0].Int() != 0)

	case 18:
		if nargs < 1 {
			panic(value.NewRuntimeError("ffi.call_int requires at least 1 arg", 0, 0))
		}
		fnName := args[0].Str()
		if vm.currentFFI == nil {
			panic(value.NewRuntimeError("ffi.call_int: no library loaded", 0, 0))
		}
		fn, err := vm.currentFFI.GetSymbol(fnName)
		if err != nil {
			panic(value.NewRuntimeError("ffi.call_int: symbol not found: "+fnName, 0, 0))
		}
		uargs := make([]uintptr, nargs-1)
		for i := 1; i < nargs; i++ {
			uargs[i-1] = uintptr(args[i].Int())
		}
		res, err := ffi.CallInt(fn, uargs...)
		if err != nil {
			panic(value.NewRuntimeError("ffi.call_int: "+err.Error(), 0, 0))
		}
		return value.NewIntValue(int64(res))

	case 19:
		if nargs < 1 {
			panic(value.NewRuntimeError("ffi.call_string requires at least 1 arg", 0, 0))
		}
		fnName := args[0].Str()
		if vm.currentFFI == nil {
			panic(value.NewRuntimeError("ffi.call_string: no library loaded", 0, 0))
		}
		fn, err := vm.currentFFI.GetSymbol(fnName)
		if err != nil {
			panic(value.NewRuntimeError("ffi.call_string: symbol not found: "+fnName, 0, 0))
		}
		uargs := make([]uintptr, nargs-1)
		var goPtrs []uintptr
		for i := 1; i < nargs; i++ {
			ptr, err := ffi.WriteString(args[i].Str())
			if err != nil {
				panic(value.NewRuntimeError("ffi.call_string: "+err.Error(), 0, 0))
			}
			uargs[i-1] = ptr
			goPtrs = append(goPtrs, ptr)
		}
		defer func() {
			for _, p := range goPtrs {
				ffi.FreeString(p)
			}
		}()
		res, err := ffi.CallInt(fn, uargs...)
		if err != nil {
			panic(value.NewRuntimeError("ffi.call_string: "+err.Error(), 0, 0))
		}
		s := ffi.ReadString(res)
		if lib := ffi.CurrentLib(); lib != nil {
			if freeFn, err := lib.GetSymbol("free_string"); err == nil {
				ffi.CallVoid(freeFn, res)
			}
		}
		return value.NewStringValue(s)

	case 20:
		if nargs < 1 {
			panic(value.NewRuntimeError("ffi.call_float requires at least 1 arg", 0, 0))
		}
		fnName := args[0].Str()
		if vm.currentFFI == nil {
			panic(value.NewRuntimeError("ffi.call_float: no library loaded", 0, 0))
		}
		fn, err := vm.currentFFI.GetSymbol(fnName)
		if err != nil {
			panic(value.NewRuntimeError("ffi.call_float: symbol not found: "+fnName, 0, 0))
		}
		uargs := make([]uintptr, nargs-1)
		for i := 1; i < nargs; i++ {
			f, _ := args[i].ToFloat64()
			uargs[i-1] = uintptr(math.Float64bits(f))
		}
		res, err := ffi.CallInt(fn, uargs...)
		if err != nil {
			panic(value.NewRuntimeError("ffi.call_float: "+err.Error(), 0, 0))
		}
		return value.NewFloatValue(math.Float64frombits(uint64(res)))

	case 21:
		if nargs < 1 {
			panic(value.NewRuntimeError("ffi.call_raw requires at least 1 arg", 0, 0))
		}
		fnName := args[0].Str()
		if vm.currentFFI == nil {
			panic(value.NewRuntimeError("ffi.call_raw: no library loaded", 0, 0))
		}
		fn, err := vm.currentFFI.GetSymbol(fnName)
		if err != nil {
			panic(value.NewRuntimeError("ffi.call_raw: symbol not found: "+fnName, 0, 0))
		}
		uargs := make([]uintptr, nargs-1)
		for i := 1; i < nargs; i++ {
			uargs[i-1] = uintptr(args[i].Int())
		}
		res, err := ffi.CallInt(fn, uargs...)
		if err != nil {
			panic(value.NewRuntimeError("ffi.call_raw: "+err.Error(), 0, 0))
		}
		return value.NewIntValue(int64(res))
	}
	panic(value.NewRuntimeError("unknown native function", 0, 0))
}

func (vm *VM) callFunctionAt(fnObj *value.FunctionObject, argsStart, nargs, newBase int) value.Value {
	vm.depth++
	if vm.depth > vm.maxDepth {
		vm.depth--
		panic(value.NewRuntimeError(
			fmt.Sprintf("stack overflow: recursion depth exceeded (%d)", vm.maxDepth), 0, 0))
	}
	proto := vm.protos[fnObj.ProtoID]
	need := newBase + proto.MaxReg
	for need > len(vm.regs) {
		vm.regs = append(vm.regs, value.NewNilValue())
	}
	for i := 0; i < proto.NumParams && i < nargs; i++ {
		vm.regs[newBase+i] = vm.regs[argsStart+i]
	}
	for i := proto.NumParams; i < proto.NumLocals; i++ {
		vm.regs[newBase+i] = value.NewNilValue()
	}
	result := vm.run(proto, newBase)
	vm.depth--
	return result
}

func callGoFunc(fn interface{}, args []value.Value) value.Value {
	rv := reflect.ValueOf(fn)
	rt := rv.Type()

	if rt.NumIn() != len(args) {
		panic(value.NewRuntimeError(
			fmt.Sprintf("lib: expected %d args, got %d", rt.NumIn(), len(args)), 0, 0))
	}

	in := make([]reflect.Value, len(args))
	for i, a := range args {
		in[i] = valueToReflect(a, rt.In(i))
	}

	out := rv.Call(in)

	if len(out) == 0 {
		return value.NewNilValue()
	}
	return reflectToValue(out[0])
}

func valueToReflect(v value.Value, t reflect.Type) reflect.Value {
	if t == reflect.TypeOf(value.Value{}) {
		return reflect.ValueOf(v)
	}
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return reflect.ValueOf(v.Int()).Convert(t)
	case reflect.Float32, reflect.Float64:
		f, _ := v.ToFloat64()
		return reflect.ValueOf(f).Convert(t)
	case reflect.String:
		return reflect.ValueOf(v.Str()).Convert(t)
	case reflect.Bool:
		return reflect.ValueOf(v.Bool()).Convert(t)
	default:
		panic(value.NewRuntimeError("lib: unsupported arg type "+t.String(), 0, 0))
	}
}

func reflectToValue(rv reflect.Value) value.Value {
	if rv.Type() == reflect.TypeOf(value.Value{}) {
		return rv.Interface().(value.Value)
	}
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return value.NewIntValue(rv.Int())
	case reflect.Float32, reflect.Float64:
		return value.NewFloatValue(rv.Float())
	case reflect.String:
		return value.NewStringValue(rv.String())
	case reflect.Bool:
		return value.NewBoolValue(rv.Bool())
	default:
		return value.NewNilValue()
	}
}

func (vm *VM) AutoLoadFFI(path string) {
	lib, err := ffi.LoadLibrary(path)
	if err != nil {
		return
	}
	vm.ffiLibs[path] = lib
	vm.currentFFI = lib
	ffi.SetCurrentLib(lib)
}

func (vm *VM) SetMaxDepth(n int) {
	if n > 0 {
		vm.maxDepth = n
	}
}

func convertLibValue(v interface{}) value.Value {
	switch x := v.(type) {
	case float64:
		return value.NewFloatValue(x)
	case float32:
		return value.NewFloatValue(float64(x))
	case int:
		return value.NewIntValue(int64(x))
	case int64:
		return value.NewIntValue(x)
	case string:
		return value.NewStringValue(x)
	case bool:
		return value.NewBoolValue(x)
	}
	return value.NewNilValue()
}
