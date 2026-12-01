package optimizer

import (
	"Tokype/bytecode"
)

func peephole(protos []*bytecode.FunctionProto) []*bytecode.FunctionProto {
	for _, p := range protos {
		out := make([]bytecode.Instruction, 0, len(p.Code))
		for i := 0; i < len(p.Code); i++ {
			ins := p.Code[i]

			if ins.Op == bytecode.OpMove && ins.A == ins.B {
				continue
			}

			if i+1 < len(p.Code) &&
				ins.Op == bytecode.OpLoadLocal &&
				p.Code[i+1].Op == bytecode.OpStoreLocal &&
				p.Code[i+1].A == ins.B &&
				p.Code[i+1].B == ins.A {
				i++
				continue
			}

			out = append(out, ins)
		}
		p.Code = out
	}
	return protos
}

func foldConstantsBytecode(protos []*bytecode.FunctionProto) []*bytecode.FunctionProto {
	for _, p := range protos {
		out := make([]bytecode.Instruction, 0, len(p.Code))
		for i := 0; i < len(p.Code); i++ {
			if i+2 < len(p.Code) &&
				p.Code[i].Op == bytecode.OpLoadInt &&
				p.Code[i+1].Op == bytecode.OpLoadInt &&
				isArith(p.Code[i+2].Op) &&
				p.Code[i+2].B == p.Code[i].A &&
				p.Code[i+2].C == p.Code[i+1].A {
				v := applyArith(p.Code[i+2].Op, p.Code[i].Imm, p.Code[i+1].Imm)
				out = append(out, bytecode.Instruction{
					Op:  bytecode.OpLoadInt,
					A:   p.Code[i+2].A,
					Imm: v,
				})
				i += 2
				continue
			}
			out = append(out, p.Code[i])
		}
		p.Code = out
	}
	return protos
}

func isArith(op bytecode.Opcode) bool {
	switch op {
	case bytecode.OpAdd, bytecode.OpSub, bytecode.OpMul:
		return true
	}
	return false
}

func applyArith(op bytecode.Opcode, a, b int64) int64 {
	switch op {
	case bytecode.OpAdd:
		return a + b
	case bytecode.OpSub:
		return a - b
	case bytecode.OpMul:
		return a * b
	}
	return 0
}

func eliminateDeadCode(protos []*bytecode.FunctionProto) []*bytecode.FunctionProto {
	for _, p := range protos {
		p.Code = eliminateDeadCodeInProto(p.Code)
	}
	return protos
}

func eliminateDeadCodeInProto(code []bytecode.Instruction) []bytecode.Instruction {
	if len(code) == 0 {
		return code
	}

	reachable := make([]bool, len(code))
	reachable[0] = true
	worklist := []int{0}

	for len(worklist) > 0 {
		pc := worklist[len(worklist)-1]
		worklist = worklist[:len(worklist)-1]
		if pc < 0 || pc >= len(code) {
			continue
		}
		ins := code[pc]

		var next []int
		switch ins.Op {
		case bytecode.OpHalt, bytecode.OpReturn:

		case bytecode.OpJump:
			next = []int{int(ins.Imm)}
		case bytecode.OpJumpIfFalse, bytecode.OpJumpIfTrue:
			next = []int{pc + 1, int(ins.Imm)}
		default:
			next = []int{pc + 1}
		}

		for _, n := range next {
			if n >= 0 && n < len(code) && !reachable[n] {
				reachable[n] = true
				worklist = append(worklist, n)
			}
		}
	}

	newPC := make([]int, len(code))
	count := 0
	for i := 0; i < len(code); i++ {
		if reachable[i] {
			newPC[i] = count
			count++
		} else {
			newPC[i] = -1
		}
	}

	out := make([]bytecode.Instruction, 0, count)
	for i, ins := range code {
		if !reachable[i] {
			continue
		}
		switch ins.Op {
		case bytecode.OpJump, bytecode.OpJumpIfFalse, bytecode.OpJumpIfTrue:
			oldTarget := int(ins.Imm)
			if oldTarget >= 0 && oldTarget < len(newPC) && newPC[oldTarget] >= 0 {
				ins.Imm = int64(newPC[oldTarget])
			} else {
				ins.Imm = 0
			}
		}
		out = append(out, ins)
	}
	return out
}
