package bytecode

import (
	"Tokype/diagnostic"
	"fmt"
)

func ValidateProtos(protos []*FunctionProto, file string) []diagnostic.Diagnostic {
	var diags []diagnostic.Diagnostic
	add := func(p *FunctionProto, pc int, format string, args ...interface{}) {
		line, col := 0, 0
		if pc < len(p.Debug) {
			line = p.Debug[pc].Line
			col = p.Debug[pc].Column
		}
		diags = append(diags, diagnostic.Diagnostic{
			File: file, Line: line, Column: col, Severity: diagnostic.Error,
			Message: fmt.Sprintf(format, args...),
		})
	}

	for _, p := range protos {
		for pc, ins := range p.Code {
			switch ins.Op {
			case OpLoadConst, OpLoadGlobal, OpStoreGlobal, OpCall, OpCallFFI, OpMakeClosure:
				if int(ins.K) >= len(p.Constants) {
					add(p, pc, "%s K=%d out of bounds (consts=%d)", ins.Op, ins.K, len(p.Constants))
				}
			}
			if int(ins.A) > p.MaxReg {
				add(p, pc, "%s A=%d out of bounds (MaxReg=%d)", ins.Op, ins.A, p.MaxReg)
			}
			switch ins.Op {
			case OpJump, OpJumpIfFalse, OpJumpIfTrue:
				t := int(ins.Imm)
				if t < 0 || t > len(p.Code) {
					add(p, pc, "%s target=%d out of bounds (code len=%d)", ins.Op, t, len(p.Code))
				}
			}
			if ins.Op == OpMakeClosure {
				fnIdx := p.Constants[ins.K].FnIdx
				if int(fnIdx) >= len(protos) {
					add(p, pc, "MakeClosure FnIdx=%d out of bounds (protos=%d)", fnIdx, len(protos))
				}
			}
		}
	}
	return diags
}
