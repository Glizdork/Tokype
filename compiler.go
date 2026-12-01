package compiler

import (
	"Tokype/ast"
	"Tokype/bytecode"
	"fmt"
	"path/filepath"
	"strings"
)

type Compiler struct {
	protos        []*bytecode.FunctionProto
	proto         *bytecode.FunctionProto
	regTop        uint16
	maxReg        uint16
	scope         map[string]uint16
	loops         []loopCtx
	currentFnName string
	curLine       int
	curCol        int
	libNamespaces map[string]bool
	globals       map[string]bool
	diagnostics   []string
}

func (c *Compiler) Diagnostics() []string { return c.diagnostics }

func (c *Compiler) AddError(format string, args ...interface{}) {
	c.diagnostics = append(c.diagnostics, fmt.Sprintf(format, args...))
}

type loopCtx struct {
	continueTarget int
	breakPatches   []int
}

func NewCompiler() *Compiler {
	return &Compiler{
		scope:         make(map[string]uint16),
		libNamespaces: make(map[string]bool),
	}
}

func (c *Compiler) Protos() []*bytecode.FunctionProto {
	return c.protos
}

func (c *Compiler) setPos(line, col int) {
	if line > 0 {
		c.curLine = line
		c.curCol = col
	}
}

func (c *Compiler) CompileProgram(program *ast.Program) *bytecode.FunctionProto {
	top := &bytecode.FunctionProto{
		Name:       "<main>",
		LocalNames: make(map[string]uint16),
	}
	c.protos = append(c.protos, top)
	c.proto = top
	c.scope = make(map[string]uint16)
	c.globals = make(map[string]bool)

	for _, stmt := range program.Statements {
		if inc, ok := stmt.(*ast.IncludeStatement); ok {
			if !strings.HasSuffix(inc.Path, ".tp") {
				ns := inc.Namespace
				if ns == "" {
					ns = filepath.Base(inc.Path)
				}
				c.libNamespaces[ns] = true
			}
		}
	}

	for _, stmt := range program.Statements {
		if assign, ok := stmt.(*ast.AssignStatement); ok {
			c.globals[assign.Name.Value] = true
		}
	}

	c.collectLocalsExceptTopLevel(program)
	top.NumLocals = len(c.scope)
	c.regTop = uint16(top.NumLocals)
	c.maxReg = c.regTop

	for _, stmt := range program.Statements {
		if fn, ok := stmt.(*ast.FunctionStatement); ok {
			c.compileFunction(fn)
		}
	}

	for _, stmt := range program.Statements {
		if _, ok := stmt.(*ast.FunctionStatement); ok {
			continue
		}
		c.compileStmt(stmt)
	}

	c.emit(bytecode.Instruction{Op: bytecode.OpHalt})
	top.MaxReg = int(c.maxReg)
	return top
}

func (c *Compiler) emit(ins bytecode.Instruction) int {
	c.proto.Code = append(c.proto.Code, ins)
	c.proto.Debug = append(c.proto.Debug, bytecode.DebugInfo{Line: c.curLine, Column: c.curCol})
	return len(c.proto.Code) - 1
}

func (c *Compiler) alloc() uint16 {
	r := c.regTop
	c.regTop++
	if c.regTop > c.maxReg {
		c.maxReg = c.regTop
	}
	return r
}

func (c *Compiler) patchJump(idx, target int) {
	c.proto.Code[idx].Imm = int64(target)
}

func (c *Compiler) addConst(k bytecode.Constant) uint32 {
	for i, existing := range c.proto.Constants {
		if existing.Kind == k.Kind {
			switch k.Kind {
			case bytecode.ConstInt:
				if existing.Int == k.Int {
					return uint32(i)
				}
			case bytecode.ConstFloat:
				if existing.Float == k.Float {
					return uint32(i)
				}
			case bytecode.ConstString:
				if existing.Str == k.Str {
					return uint32(i)
				}
			case bytecode.ConstBool:
				if existing.Bool == k.Bool {
					return uint32(i)
				}
			}
		}
	}
	c.proto.Constants = append(c.proto.Constants, k)
	return uint32(len(c.proto.Constants) - 1)
}

func (c *Compiler) addString(s string) uint32 {
	return c.addConst(bytecode.Constant{Kind: bytecode.ConstString, Str: s})
}

func (c *Compiler) addFunctionProto(idx int) uint32 {
	return c.addConst(bytecode.Constant{Kind: bytecode.ConstFunction, FnIdx: uint32(idx)})
}

func (c *Compiler) compileExpr(e ast.Expression) uint16 {
	switch e := e.(type) {
	case *ast.IntegerLiteral:
		dst := c.alloc()
		c.emit(bytecode.Instruction{Op: bytecode.OpLoadInt, A: dst, Imm: e.Value})
		return dst

	case *ast.FloatLiteral:
		dst := c.alloc()
		k := c.addConst(bytecode.Constant{Kind: bytecode.ConstFloat, Float: e.Value})
		c.emit(bytecode.Instruction{Op: bytecode.OpLoadConst, A: dst, K: k})
		return dst

	case *ast.StringLiteral:
		dst := c.alloc()
		k := c.addString(e.Value)
		c.emit(bytecode.Instruction{Op: bytecode.OpLoadConst, A: dst, K: k})
		return dst

	case *ast.BooleanLiteral:
		dst := c.alloc()
		k := c.addConst(bytecode.Constant{Kind: bytecode.ConstBool, Bool: e.Value})
		c.emit(bytecode.Instruction{Op: bytecode.OpLoadConst, A: dst, K: k})
		return dst

	case *ast.NullLiteral:
		dst := c.alloc()
		k := c.addConst(bytecode.Constant{Kind: bytecode.ConstNull})
		c.emit(bytecode.Instruction{Op: bytecode.OpLoadConst, A: dst, K: k})
		return dst

	case *ast.Identifier:
		c.setPos(e.Line, e.Column)
		dst := c.alloc()
		if !c.globals[e.Value] {
			if slot, ok := c.scope[e.Value]; ok {
				c.emit(bytecode.Instruction{Op: bytecode.OpLoadLocal, A: dst, B: slot})
				return dst
			}
		}
		k := c.addString(e.Value)
		c.emit(bytecode.Instruction{Op: bytecode.OpLoadGlobal, A: dst, K: k})
		return dst

	case *ast.PrefixExpression:
		c.setPos(e.Line, e.Column)
		r := c.compileExpr(e.Right)
		dst := c.alloc()
		var op bytecode.Opcode
		switch e.Operator {
		case "-":
			op = bytecode.OpNeg
		case "!":
			op = bytecode.OpNot
		default:
			panic(fmt.Sprintf("unknown prefix operator %s", e.Operator))
		}
		c.emit(bytecode.Instruction{Op: op, A: dst, B: r})
		return dst

	case *ast.InfixExpression:
		c.setPos(e.Line, e.Column)

		if e.Operator == "and" {
			l := c.compileExpr(e.Left)
			dst := c.alloc()
			jf := c.emit(bytecode.Instruction{Op: bytecode.OpJumpIfFalse, A: l, Imm: 0})
			r := c.compileExpr(e.Right)
			c.emit(bytecode.Instruction{Op: bytecode.OpMove, A: dst, B: r})
			end := c.emit(bytecode.Instruction{Op: bytecode.OpJump, Imm: 0})
			c.patchJump(jf, len(c.proto.Code))
			c.emit(bytecode.Instruction{Op: bytecode.OpMove, A: dst, B: l})
			c.patchJump(end, len(c.proto.Code))
			return dst
		}

		if e.Operator == "or" {
			l := c.compileExpr(e.Left)
			dst := c.alloc()
			jt := c.emit(bytecode.Instruction{Op: bytecode.OpJumpIfTrue, A: l, Imm: 0})
			r := c.compileExpr(e.Right)
			c.emit(bytecode.Instruction{Op: bytecode.OpMove, A: dst, B: r})
			end := c.emit(bytecode.Instruction{Op: bytecode.OpJump, Imm: 0})
			c.patchJump(jt, len(c.proto.Code))
			c.emit(bytecode.Instruction{Op: bytecode.OpMove, A: dst, B: l})
			c.patchJump(end, len(c.proto.Code))
			return dst
		}

		if leftId, ok := e.Left.(*ast.Identifier); ok {
			if rightId, ok := e.Right.(*ast.Identifier); ok {
				if leftSlot, leftOk := c.scope[leftId.Value]; leftOk {
					if rightSlot, rightOk := c.scope[rightId.Value]; rightOk {
						if op := opForLL(e.Operator); op != 0 {
							dst := c.alloc()
							c.emit(bytecode.Instruction{Op: op, A: dst, B: leftSlot, C: rightSlot})
							return dst
						}
					}
				}
			}
		}

		if leftId, ok := e.Left.(*ast.Identifier); ok {
			if leftSlot, leftOk := c.scope[leftId.Value]; leftOk {
				if intLit, ok := e.Right.(*ast.IntegerLiteral); ok {
					if op := opForLI(e.Operator); op != 0 {
						dst := c.alloc()
						c.emit(bytecode.Instruction{Op: op, A: dst, B: leftSlot, Imm: intLit.Value})
						return dst
					}
				}
			}
		}

		l := c.compileExpr(e.Left)
		r := c.compileExpr(e.Right)
		dst := c.alloc()
		var op bytecode.Opcode
		switch e.Operator {
		case "+":
			op = bytecode.OpAdd
		case "-":
			op = bytecode.OpSub
		case "*":
			op = bytecode.OpMul
		case "/":
			op = bytecode.OpDiv
		case "%":
			op = bytecode.OpMod
		case "==":
			op = bytecode.OpEq
		case "?=":
			op = bytecode.OpNeq
		case "<":
			op = bytecode.OpLt
		case ">":
			op = bytecode.OpGt
		case "<=":
			op = bytecode.OpLte
		case ">=":
			op = bytecode.OpGte
		default:
			panic(fmt.Sprintf("unknown infix operator %s", e.Operator))
		}
		c.emit(bytecode.Instruction{Op: op, A: dst, B: l, C: r})
		return dst

	case *ast.ListLiteral:
		startReg := c.regTop
		c.regTop += uint16(len(e.Elements))
		if c.regTop > c.maxReg {
			c.maxReg = c.regTop
		}
		for i, el := range e.Elements {
			c.regTop = startReg + uint16(i)
			r := c.compileExpr(el)
			target := startReg + uint16(i)
			if r != target {
				c.emit(bytecode.Instruction{Op: bytecode.OpMove, A: target, B: r})
			}
		}
		c.regTop = startReg + uint16(len(e.Elements))
		dst := c.alloc()
		c.emit(bytecode.Instruction{
			Op: bytecode.OpNewList,
			A:  dst,
			B:  startReg,
			C:  uint16(len(e.Elements)),
		})
		return dst

	case *ast.CallExpression:
		c.setPos(e.Line, e.Column)
		return c.compileCall(e)

	case *ast.IndexExpression:
		c.setPos(e.Line, e.Column)
		l := c.compileExpr(e.Left)
		idx := c.compileExpr(e.Index)
		dst := c.alloc()
		c.emit(bytecode.Instruction{Op: bytecode.OpIndexGet, A: dst, B: l, C: idx})
		return dst

	case *ast.SliceExpression:
		c.setPos(e.Line, e.Column)
		l := c.compileExpr(e.Left)

		var startReg uint16
		if e.Start != nil {
			startReg = c.compileExpr(e.Start)
		} else {
			startReg = c.alloc()
			c.emit(bytecode.Instruction{Op: bytecode.OpLoadInt, A: startReg, Imm: 0})
		}

		endImm := int64(-1)
		if e.End != nil {
			endReg := c.compileExpr(e.End)
			endImm = int64(endReg)
		}

		dst := c.alloc()
		c.emit(bytecode.Instruction{
			Op:  bytecode.OpSlice,
			A:   dst,
			B:   l,
			C:   startReg,
			Imm: endImm,
		})
		return dst

	case *ast.IfExpression:
		return c.compileIfExpr(e)

	case *ast.DotExpression:
		left, ok := e.Left.(*ast.Identifier)
		if !ok {
			c.AddError("unsupported dot-expression: left side must be a namespace or identifier")
			dst := c.alloc()
			k := c.addConst(bytecode.Constant{Kind: bytecode.ConstNil})
			c.emit(bytecode.Instruction{Op: bytecode.OpLoadConst, A: dst, K: k})
			return dst
		}
		fullName := left.Value + "_" + e.Right.Value
		dst := c.alloc()
		if slot, ok := c.scope[fullName]; ok {
			c.emit(bytecode.Instruction{Op: bytecode.OpLoadLocal, A: dst, B: slot})
		} else {
			k := c.addString(fullName)
			c.emit(bytecode.Instruction{Op: bytecode.OpLoadGlobal, A: dst, K: k})
		}
		return dst

	case *ast.MapLiteral:
		type kv struct{ k, v uint16 }
		pairs := make([]kv, 0, len(e.Pairs))
		startReg := c.regTop
		c.regTop += uint16(len(e.Pairs) * 2)
		if c.regTop > c.maxReg {
			c.maxReg = c.regTop
		}
		for i, pair := range e.Pairs {
			c.regTop = startReg + uint16(i*2)
			kr := c.compileExpr(pair.Key)
			kt := startReg + uint16(i*2)
			if kr != kt {
				c.emit(bytecode.Instruction{Op: bytecode.OpMove, A: kt, B: kr})
			}
			c.regTop = startReg + uint16(i*2+1)
			vr := c.compileExpr(pair.Value)
			vt := startReg + uint16(i*2+1)
			if vr != vt {
				c.emit(bytecode.Instruction{Op: bytecode.OpMove, A: vt, B: vr})
			}
			pairs = append(pairs, kv{kt, vt})
		}
		c.regTop = startReg + uint16(len(e.Pairs)*2)
		dst := c.alloc()
		c.emit(bytecode.Instruction{
			Op: bytecode.OpNewMap,
			A:  dst,
			B:  startReg,
			C:  uint16(len(e.Pairs)),
		})
		return dst

	default:
		panic(fmt.Sprintf("compileExpr: unsupported node %T", e))
	}
}

func (c *Compiler) compileCall(e *ast.CallExpression) uint16 {
	if dot, ok := e.Function.(*ast.DotExpression); ok {
		if leftId, ok := dot.Left.(*ast.Identifier); ok {
			if c.libNamespaces[leftId.Value] {
				startReg := c.regTop
				c.regTop += uint16(len(e.Arguments))
				if c.regTop > c.maxReg {
					c.maxReg = c.regTop
				}
				for i, arg := range e.Arguments {
					c.regTop = startReg + uint16(i)
					r := c.compileExpr(arg)
					target := startReg + uint16(i)
					if r != target {
						c.emit(bytecode.Instruction{Op: bytecode.OpMove, A: target, B: r})
					}
				}
				c.regTop = startReg + uint16(len(e.Arguments))
				dst := c.alloc()
				k := c.addString(leftId.Value + "." + dot.Right.Value)
				c.emit(bytecode.Instruction{
					Op: bytecode.OpCall,
					A:  dst,
					B:  startReg,
					C:  uint16(len(e.Arguments)),
					K:  k,
				})
				return dst
			}
		}
		if leftId, ok := dot.Left.(*ast.Identifier); ok {
			if leftId.Value == "ffi" {
				switch dot.Right.Value {
				case "load":
					return c.compileNativeCall("ffi.load", e)
				case "readString":
					return c.compileNativeCall("ffi.readString", e)
				case "writeString":
					return c.compileNativeCall("ffi.writeString", e)
				case "freeString":
					return c.compileNativeCall("ffi.freeString", e)
				case "asInt32":
					return c.compileNativeCall("ffi.asInt32", e)
				case "asBool":
					return c.compileNativeCall("ffi.asBool", e)
				case "call_int":
					return c.compileNativeCall("ffi.call_int", e)
				case "call_string":
					return c.compileNativeCall("ffi.call_string", e)
				case "call_float":
					return c.compileNativeCall("ffi.call_float", e)
				case "call_raw":
					return c.compileNativeCall("ffi.call_raw", e)
				}
				startReg := c.regTop
				c.regTop += uint16(len(e.Arguments))
				if c.regTop > c.maxReg {
					c.maxReg = c.regTop
				}
				for i, arg := range e.Arguments {
					c.regTop = startReg + uint16(i)
					r := c.compileExpr(arg)
					target := startReg + uint16(i)
					if r != target {
						c.emit(bytecode.Instruction{Op: bytecode.OpMove, A: target, B: r})
					}
				}
				c.regTop = startReg + uint16(len(e.Arguments))
				dst := c.alloc()
				k := c.addString(dot.Right.Value)
				c.emit(bytecode.Instruction{
					Op: bytecode.OpCallFFI,
					A:  dst,
					B:  startReg,
					C:  uint16(len(e.Arguments)),
					K:  k,
				})
				return dst
			}
		}
	}
	ident, isIdent := e.Function.(*ast.Identifier)
	if isIdent {
		switch ident.Value {
		case "print", "input", "get_time", "len", "push", "pop",
			"first", "rest", "contains", "negate", "repeat", "reserve":
			return c.compileNativeCall(ident.Value, e)
		}
	}

	startReg := c.regTop
	c.regTop += uint16(len(e.Arguments))
	if c.regTop > c.maxReg {
		c.maxReg = c.regTop
	}
	for i, arg := range e.Arguments {
		c.regTop = startReg + uint16(i)
		r := c.compileExpr(arg)
		target := startReg + uint16(i)
		if r != target {
			c.emit(bytecode.Instruction{Op: bytecode.OpMove, A: target, B: r})
		}
	}
	c.regTop = startReg + uint16(len(e.Arguments))
	dst := c.alloc()

	if isIdent {
		if slot, isLocal := c.scope[ident.Value]; isLocal && !c.globals[ident.Value] {
			c.emit(bytecode.Instruction{
				Op:  bytecode.OpCallValue,
				A:   dst,
				B:   startReg,
				C:   uint16(len(e.Arguments)),
				Imm: int64(slot),
			})
			return dst
		}

		if ident.Value == c.currentFnName && c.currentFnName != "" {
			c.emit(bytecode.Instruction{
				Op: bytecode.OpCallSelf,
				A:  dst,
				B:  startReg,
				C:  uint16(len(e.Arguments)),
			})
			return dst
		}
		k := c.addString(ident.Value)
		c.emit(bytecode.Instruction{
			Op: bytecode.OpCall,
			A:  dst,
			B:  startReg,
			C:  uint16(len(e.Arguments)),
			K:  k,
		})
		return dst
	}

	fnReg := c.compileExpr(e.Function)
	c.emit(bytecode.Instruction{
		Op:  bytecode.OpCallValue,
		A:   dst,
		B:   startReg,
		C:   uint16(len(e.Arguments)),
		Imm: int64(fnReg),
	})
	return dst
}

func (c *Compiler) compileNativeCall(name string, e *ast.CallExpression) uint16 {
	startReg := c.regTop
	c.regTop += uint16(len(e.Arguments))
	if c.regTop > c.maxReg {
		c.maxReg = c.regTop
	}
	for i, arg := range e.Arguments {
		c.regTop = startReg + uint16(i)
		r := c.compileExpr(arg)
		target := startReg + uint16(i)
		if r != target {
			c.emit(bytecode.Instruction{Op: bytecode.OpMove, A: target, B: r})
		}
	}
	c.regTop = startReg + uint16(len(e.Arguments))
	dst := c.alloc()
	idx := nativeIndex(name)
	c.emit(bytecode.Instruction{
		Op: bytecode.OpCallNative,
		A:  dst,
		B:  startReg,
		C:  uint16(len(e.Arguments)),
		K:  uint32(idx),
	})
	return dst
}

func nativeIndex(name string) int {
	switch name {
	case "print":
		return 0
	case "input":
		return 1
	case "get_time":
		return 2
	case "len":
		return 3
	case "push":
		return 4
	case "pop":
		return 5
	case "first":
		return 6
	case "rest":
		return 7
	case "contains":
		return 8
	case "negate":
		return 9
	case "repeat":
		return 10
	case "reserve":
		return 11
	case "ffi.load":
		return 12
	case "ffi.readString":
		return 13
	case "ffi.writeString":
		return 14
	case "ffi.freeString":
		return 15
	case "ffi.asInt32":
		return 16
	case "ffi.asBool":
		return 17
	case "ffi.call_int":
		return 18
	case "ffi.call_string":
		return 19
	case "ffi.call_float":
		return 20
	case "ffi.call_raw":
		return 21
	}
	return -1
}

func (c *Compiler) compileBlockInto(block *ast.BlockStatement) {
	if block == nil {
		return
	}
	for _, stmt := range block.Statements {
		c.compileStmt(stmt)
	}
}

func (c *Compiler) compileStmt(stmt ast.Node) {
	switch s := stmt.(type) {
	case *ast.AssignStatement:
		if assign, ok := tryCompileAssignStore(s, c.scope, c.globals); ok {
			c.emit(assign)
			return
		}
		dst := c.compileExpr(s.Value)
		if c.globals[s.Name.Value] {
			k := c.addString(s.Name.Value)
			c.emit(bytecode.Instruction{Op: bytecode.OpStoreGlobal, A: dst, K: k})
		} else if slot, ok := c.scope[s.Name.Value]; ok {
			c.emit(bytecode.Instruction{Op: bytecode.OpStoreLocal, A: slot, B: dst})
		} else {
			k := c.addString(s.Name.Value)
			c.emit(bytecode.Instruction{Op: bytecode.OpStoreGlobal, A: dst, K: k})
		}
		return

	case *ast.AssignIndexStatement:
		c.setPos(s.Line, s.Column)
		l := c.compileExpr(s.Left.Left)
		idx := c.compileExpr(s.Left.Index)
		val := c.compileExpr(s.Value)
		c.emit(bytecode.Instruction{Op: bytecode.OpIndexSet, A: l, B: idx, C: val})
		return

	case *ast.ReturnStatement:
		if s.Value != nil {
			r := c.compileExpr(s.Value)
			c.emit(bytecode.Instruction{Op: bytecode.OpReturn, A: r})
		} else {
			r := c.alloc()
			k := c.addConst(bytecode.Constant{Kind: bytecode.ConstNil})
			c.emit(bytecode.Instruction{Op: bytecode.OpLoadConst, A: r, K: k})
			c.emit(bytecode.Instruction{Op: bytecode.OpReturn, A: r})
		}
		return

	case *ast.FunctionStatement:
		c.compileFunction(s)
		return

	case *ast.ForStatement:
		c.compileFor(s)
		return

	case *ast.WhileStatement:
		c.compileWhile(s)
		return

	case *ast.IfExpression:
		c.compileIfExpr(s)
		return

	case *ast.IncludeStatement:
		return

	case *ast.BlockStatement:
		c.compileBlockInto(s)
		return

	default:
		if expr, ok := stmt.(ast.Expression); ok {
			c.compileExpr(expr)
			return
		}
		panic(fmt.Sprintf("compileStmt: unsupported node %T", stmt))
	}
}

func tryCompileAssignStore(s *ast.AssignStatement, scope map[string]uint16, globals map[string]bool) (bytecode.Instruction, bool) {
	if globals[s.Name.Value] {
		return bytecode.Instruction{}, false
	}
	infix, ok := s.Value.(*ast.InfixExpression)
	if !ok {
		return bytecode.Instruction{}, false
	}
	if leftId, ok := infix.Left.(*ast.Identifier); ok && leftId.Value == s.Name.Value {
		if rightId, ok := infix.Right.(*ast.Identifier); ok {
			if slot, ok := scope[s.Name.Value]; ok {
				if rightSlot, ok := scope[rightId.Value]; ok {
					switch infix.Operator {
					case "+":
						return bytecode.Instruction{Op: bytecode.OpAddStoreLL, A: slot, B: rightSlot}, true
					case "-":
						return bytecode.Instruction{Op: bytecode.OpSubStoreLL, A: slot, B: rightSlot}, true
					case "*":
						return bytecode.Instruction{Op: bytecode.OpMulStoreLL, A: slot, B: rightSlot}, true
					}
				}
			}
		}
	}
	return bytecode.Instruction{}, false
}

func (c *Compiler) compileFunction(s *ast.FunctionStatement) {
	if c.currentFnName != "" {
		c.AddError("nested functions are not supported (function '%s' inside '%s')",
			s.Name.Value, c.currentFnName)
		return
	}
	proto := &bytecode.FunctionProto{
		Name:       s.Name.Value,
		NumParams:  len(s.Parameters),
		LocalNames: make(map[string]uint16),
	}

	sub := &Compiler{
		proto:         proto,
		scope:         make(map[string]uint16),
		currentFnName: s.Name.Value,
		globals:       c.globals,
		protos:        c.protos,
		libNamespaces: c.libNamespaces,
	}

	for i, p := range s.Parameters {
		sub.scope[p.Value] = uint16(i)
	}

	sub.collectLocals(s.Body)
	proto.NumLocals = len(sub.scope)
	sub.regTop = uint16(proto.NumLocals)
	sub.maxReg = sub.regTop

	sub.compileBlockInto(s.Body)
	sub.emit(bytecode.Instruction{Op: bytecode.OpHalt})
	proto.MaxReg = int(sub.maxReg)

	c.protos = sub.protos
	c.protos = append(c.protos, proto)
	fnIdx := len(c.protos) - 1

	k := c.addFunctionProto(fnIdx)
	dst := c.alloc()
	c.emit(bytecode.Instruction{Op: bytecode.OpMakeClosure, A: dst, K: k})

	nameK := c.addString(s.Name.Value)
	c.emit(bytecode.Instruction{Op: bytecode.OpStoreGlobal, A: dst, K: nameK})
}

func (c *Compiler) compileIfExpr(e *ast.IfExpression) uint16 {
	dst := c.alloc()
	var endJumps []int

	cond := c.compileExpr(e.Condition)
	jf := c.emit(bytecode.Instruction{Op: bytecode.OpJumpIfFalse, A: cond, Imm: 0})
	c.compileBlockInto(e.Consequence)
	endJumps = append(endJumps, c.emit(bytecode.Instruction{Op: bytecode.OpJump, Imm: 0}))
	c.patchJump(jf, len(c.proto.Code))

	for _, elif := range e.Alternative {
		cond := c.compileExpr(elif.Condition)
		jf := c.emit(bytecode.Instruction{Op: bytecode.OpJumpIfFalse, A: cond, Imm: 0})
		c.compileBlockInto(elif.Consequence)
		endJumps = append(endJumps, c.emit(bytecode.Instruction{Op: bytecode.OpJump, Imm: 0}))
		c.patchJump(jf, len(c.proto.Code))
	}

	if e.Else != nil {
		c.compileBlockInto(e.Else)
	}

	for _, j := range endJumps {
		c.patchJump(j, len(c.proto.Code))
	}
	return dst
}

func (c *Compiler) compileFor(s *ast.ForStatement) {
	if s.Initialization != nil {
		c.compileStmt(s.Initialization)
	}
	condStart := len(c.proto.Code)
	cond := c.compileExpr(s.Condition)
	jf := c.emit(bytecode.Instruction{Op: bytecode.OpJumpIfFalse, A: cond, Imm: 0})
	c.compileBlockInto(s.Body)
	if s.Update != nil {
		c.compileStmt(s.Update)
	}
	c.emit(bytecode.Instruction{Op: bytecode.OpJump, Imm: int64(condStart)})
	end := len(c.proto.Code)
	c.patchJump(jf, end)
}

func (c *Compiler) compileWhile(s *ast.WhileStatement) {
	condStart := len(c.proto.Code)
	cond := c.compileExpr(s.Condition)
	jf := c.emit(bytecode.Instruction{Op: bytecode.OpJumpIfFalse, A: cond, Imm: 0})
	c.compileBlockInto(s.Body)
	c.emit(bytecode.Instruction{Op: bytecode.OpJump, Imm: int64(condStart)})
	end := len(c.proto.Code)
	c.patchJump(jf, end)
}

func (c *Compiler) collectLocals(node ast.Node) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.Program:
		for _, s := range n.Statements {
			c.collectLocals(s)
		}
	case *ast.BlockStatement:
		for _, s := range n.Statements {
			c.collectLocals(s)
		}
	case *ast.AssignStatement:
		if c.globals[n.Name.Value] {
			return
		}
		if _, ok := c.scope[n.Name.Value]; !ok {
			c.scope[n.Name.Value] = uint16(len(c.scope))
		}
		c.collectLocals(n.Value)
	case *ast.AssignIndexStatement:
		c.collectLocals(n.Value)
	case *ast.ForStatement:
		c.collectLocals(n.Initialization)
		c.collectLocals(n.Update)
		c.collectLocals(n.Body)
	case *ast.WhileStatement:
		c.collectLocals(n.Body)
	case *ast.IfExpression:
		c.collectLocals(n.Consequence)
		for _, alt := range n.Alternative {
			c.collectLocals(alt.Consequence)
		}
		if n.Else != nil {
			c.collectLocals(n.Else)
		}
	case *ast.FunctionStatement:
		return
	}
}

func (c *Compiler) collectLocalsExceptTopLevel(node ast.Node) {
	prog, ok := node.(*ast.Program)
	if !ok {
		c.collectLocals(node)
		return
	}
	for _, s := range prog.Statements {
		if _, isAssign := s.(*ast.AssignStatement); isAssign {
			continue
		}
		c.collectLocals(s)
	}
}

func opForLI(operator string) bytecode.Opcode {
	switch operator {
	case "+":
		return bytecode.OpAddLI
	case "-":
		return bytecode.OpSubLI
	case "*":
		return bytecode.OpMulLI
	case "<":
		return bytecode.OpLtLI
	case ">":
		return bytecode.OpGtLI
	case "<=":
		return bytecode.OpLteLI
	case ">=":
		return bytecode.OpGteLI
	case "==":
		return bytecode.OpEqLI
	case "?=":
		return bytecode.OpNeqLI
	}
	return 0
}

func opForLL(operator string) bytecode.Opcode {
	switch operator {
	case "+":
		return bytecode.OpAddLL
	case "-":
		return bytecode.OpSubLL
	case "*":
		return bytecode.OpMulLL
	case "<":
		return bytecode.OpLtLL
	case ">":
		return bytecode.OpGtLL
	case "<=":
		return bytecode.OpLteLL
	case ">=":
		return bytecode.OpGteLL
	case "==":
		return bytecode.OpEqLL
	case "?=":
		return bytecode.OpNeqLL
	}
	return 0
}
