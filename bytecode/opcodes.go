package bytecode

import "fmt"

type Opcode byte

const (
	OpNop Opcode = iota
	OpLoadInt
	OpLoadConst
	OpLoadLocal
	OpStoreLocal
	OpLoadGlobal
	OpStoreGlobal
	OpMove
	OpAdd
	OpSub
	OpMul
	OpDiv
	OpMod
	OpNeg
	OpNot
	OpEq
	OpNeq
	OpLt
	OpGt
	OpLte
	OpGte
	OpJump
	OpJumpIfFalse
	OpJumpIfTrue
	OpCall
	OpCallValue
	OpCallNative
	OpReturn
	OpNewList
	OpNewMap
	OpIndexGet
	OpIndexSet
	OpSlice
	OpMakeClosure
	OpRepeat
	OpReserve
	OpHalt
	OpAddLI
	OpSubLI
	OpMulLI
	OpLtLI
	OpGtLI
	OpLteLI
	OpGteLI
	OpEqLI
	OpNeqLI
	OpAddLL
	OpSubLL
	OpMulLL
	OpLtLL
	OpGtLL
	OpLteLL
	OpGteLL
	OpEqLL
	OpNeqLL
	OpAddStoreLL
	OpSubStoreLL
	OpMulStoreLL
	OpCallSelf
	OpCallFFI
)

type Instruction struct {
	Op      Opcode
	A, B, C uint16
	Imm     int64
	K       uint32
}

func (op Opcode) String() string {
	switch op {
	case OpNop:
		return "Nop"
	case OpLoadInt:
		return "LoadInt"
	case OpLoadConst:
		return "LoadConst"
	case OpLoadLocal:
		return "LoadLocal"
	case OpStoreLocal:
		return "StoreLocal"
	case OpLoadGlobal:
		return "LoadGlobal"
	case OpStoreGlobal:
		return "StoreGlobal"
	case OpMove:
		return "Move"
	case OpAdd:
		return "Add"
	case OpSub:
		return "Sub"
	case OpMul:
		return "Mul"
	case OpDiv:
		return "Div"
	case OpMod:
		return "Mod"
	case OpNeg:
		return "Neg"
	case OpNot:
		return "Not"
	case OpEq:
		return "Eq"
	case OpNeq:
		return "Neq"
	case OpLt:
		return "Lt"
	case OpGt:
		return "Gt"
	case OpLte:
		return "Lte"
	case OpGte:
		return "Gte"
	case OpJump:
		return "Jump"
	case OpJumpIfFalse:
		return "JumpIfFalse"
	case OpJumpIfTrue:
		return "JumpIfTrue"
	case OpCall:
		return "Call"
	case OpCallValue:
		return "CallValue"
	case OpCallNative:
		return "CallNative"
	case OpReturn:
		return "Return"
	case OpNewList:
		return "NewList"
	case OpNewMap:
		return "NewMap"
	case OpIndexGet:
		return "IndexGet"
	case OpIndexSet:
		return "IndexSet"
	case OpSlice:
		return "Slice"
	case OpMakeClosure:
		return "MakeClosure"
	case OpRepeat:
		return "Repeat"
	case OpReserve:
		return "Reserve"
	case OpHalt:
		return "Halt"
	case OpAddLI:
		return "AddLI"
	case OpSubLI:
		return "SubLI"
	case OpMulLI:
		return "MulLI"
	case OpLtLI:
		return "LtLI"
	case OpGtLI:
		return "GtLI"
	case OpLteLI:
		return "LteLI"
	case OpGteLI:
		return "GteLI"
	case OpEqLI:
		return "EqLI"
	case OpNeqLI:
		return "NeqLI"
	case OpAddLL:
		return "AddLL"
	case OpSubLL:
		return "SubLL"
	case OpMulLL:
		return "MulLL"
	case OpLtLL:
		return "LtLL"
	case OpGtLL:
		return "GtLL"
	case OpLteLL:
		return "LteLL"
	case OpGteLL:
		return "GteLL"
	case OpEqLL:
		return "EqLL"
	case OpNeqLL:
		return "NeqLL"
	case OpAddStoreLL:
		return "AddStoreLL"
	case OpSubStoreLL:
		return "SubStoreLL"
	case OpMulStoreLL:
		return "MulStoreLL"
	case OpCallSelf:
		return "CallSelf"
	case OpCallFFI:
		return "CallFFI"
	}
	return fmt.Sprintf("Op(%d)", byte(op))
}

type ConstantKind uint8

const (
	ConstInt ConstantKind = iota
	ConstFloat
	ConstString
	ConstBool
	ConstNull
	ConstNil
	ConstFunction
)

type Constant struct {
	Kind  ConstantKind
	Int   int64
	Float float64
	Str   string
	Bool  bool
	FnIdx uint32
}

type DebugInfo struct {
	Line   int
	Column int
}

type FunctionProto struct {
	Name        string
	NumParams   int
	NumLocals   int
	MaxReg      int
	Code        []Instruction
	Constants   []Constant
	LocalNames  map[string]uint16
	Resolved    []interface{}
	ResolvedFns []uint32
	Debug       []DebugInfo
}
