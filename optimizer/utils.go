package optimizer

import (
	"Tokype/ast"
	"Tokype/value"
)

func (o *Optimizer) valueToLiteral(v value.Value) ast.Expression {
	switch v.Type {
	case value.ValInt:
		return &ast.IntegerLiteral{Value: v.Int()}
	case value.ValFloat:
		return &ast.FloatLiteral{Value: v.Float()}
	case value.ValBool:
		return &ast.BooleanLiteral{Value: v.Bool()}
	case value.ValString:
		return &ast.StringLiteral{Value: v.Str()}
	case value.ValNull:
		return &ast.NullLiteral{}
	default:
		return nil
	}
}

func (o *Optimizer) hasVariables(node ast.Node) bool {
	if node == nil {
		return false
	}

	o.cacheMutex.RLock()
	if val, ok := o.cache[node]; ok {
		o.cacheMutex.RUnlock()
		return val
	}
	o.cacheMutex.RUnlock()

	var result bool
	switch n := node.(type) {
	case *ast.Identifier:
		if _, isFunction := o.functions[n.Value]; isFunction {
			return false
		}
		return true
	case *ast.Program:
		for _, stmt := range n.Statements {
			if o.hasVariables(stmt) {
				result = true
				break
			}
		}
	case *ast.BlockStatement:
		for _, stmt := range n.Statements {
			if o.hasVariables(stmt) {
				result = true
				break
			}
		}
	case *ast.AssignStatement:
		result = o.hasVariables(n.Value)
	case *ast.InfixExpression:
		result = o.hasVariables(n.Left) || o.hasVariables(n.Right)
	case *ast.CallExpression:
		if ident, ok := n.Function.(*ast.Identifier); ok {
			switch ident.Value {
			case "print", "input", "get_time", "len", "push", "pop", "first", "rest", "contains", "negate":
				result = false
			}
		}
		if !result {
			for _, arg := range n.Arguments {
				if o.hasVariables(arg) {
					result = true
					break
				}
			}
		}
	case *ast.FunctionStatement:
		result = o.hasVariables(n.Body)
	case *ast.PrefixExpression:
		result = o.hasVariables(n.Right)
	case *ast.ReturnStatement:
		return n.Value != nil && o.hasVariables(n.Value)
	case *ast.ForStatement:
		if n.Initialization != nil && o.hasVariables(n.Initialization) {
			return true
		}
		if o.hasVariables(n.Condition) {
			return true
		}
		if n.Body != nil && o.hasVariables(n.Body) {
			return true
		}
		return false
	case *ast.WhileStatement:
		return o.hasVariables(n.Condition) || (n.Body != nil && o.hasVariables(n.Body))
	case *ast.AssignIndexStatement:
		return o.hasVariables(n.Left) || o.hasVariables(n.Value)
	case *ast.IndexExpression:
		return o.hasVariables(n.Left) || o.hasVariables(n.Index)
	case *ast.SliceExpression:
		if o.hasVariables(n.Left) {
			return true
		}
		if n.Start != nil && o.hasVariables(n.Start) {
			return true
		}
		if n.End != nil && o.hasVariables(n.End) {
			return true
		}
		return false
	case *ast.ListLiteral:
		for _, el := range n.Elements {
			if o.hasVariables(el) {
				return true
			}
		}
		return false
	case *ast.MapLiteral:
		for _, pair := range n.Pairs {
			if o.hasVariables(pair.Key) || o.hasVariables(pair.Value) {
				return true
			}
		}
		return false
	default:
		result = false
	}

	o.cacheMutex.Lock()
	o.cache[node] = result
	o.cacheMutex.Unlock()

	return result
}

func (o *Optimizer) hasSideEffects(funcName string) bool {
	return o.hasSideEffectsRec(funcName, make(map[string]bool))
}

func (o *Optimizer) hasSideEffectsRec(funcName string, visiting map[string]bool) bool {
	switch funcName {
	case "print", "input", "push", "pop", "ffi.load", "ffi.call_int", "ffi.call_string", "ffi.call_float":
		return true
	}
	if visiting[funcName] {
		return true
	}
	fn, ok := o.functions[funcName]
	if !ok {
		return false
	}
	visiting[funcName] = true
	defer delete(visiting, funcName)
	return o.hasSideEffectsInFunctionWith(fn, visiting)
}

func (o *Optimizer) hasSideEffectsInFunctionWith(fn *ast.FunctionStatement, visiting map[string]bool) bool {
	if fn.Body == nil {
		return false
	}
	return o.hasSideEffectsInNodeWith(fn.Body, visiting)
}

func (o *Optimizer) hasSideEffectsInNodeWith(node ast.Node, visiting map[string]bool) bool {
	switch n := node.(type) {
	case *ast.BlockStatement:
		for _, s := range n.Statements {
			if o.hasSideEffectsInNodeWith(s, visiting) {
				return true
			}
		}
	case *ast.CallExpression:
		if ident, ok := n.Function.(*ast.Identifier); ok {
			if o.hasSideEffectsRec(ident.Value, visiting) {
				return true
			}
		}
		for _, arg := range n.Arguments {
			if o.hasSideEffectsInNodeWith(arg, visiting) {
				return true
			}
		}
	case *ast.AssignStatement:
		return o.hasSideEffectsInNodeWith(n.Value, visiting)
	case *ast.IfExpression:
		if o.hasSideEffectsInNodeWith(n.Consequence, visiting) {
			return true
		}
		for _, alt := range n.Alternative {
			if o.hasSideEffectsInNodeWith(alt.Consequence, visiting) {
				return true
			}
		}
		if n.Else != nil {
			return o.hasSideEffectsInNodeWith(n.Else, visiting)
		}
	case *ast.ReturnStatement:
		if n.Value != nil {
			return o.hasSideEffectsInNodeWith(n.Value, visiting)
		}
	case *ast.ForStatement:
		return o.hasSideEffectsInNodeWith(n.Body, visiting)
	case *ast.WhileStatement:
		return o.hasSideEffectsInNodeWith(n.Body, visiting)
	}
	return false
}

func (o *Optimizer) hasSideEffectsInExpr(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.CallExpression:
		if ident, ok := n.Function.(*ast.Identifier); ok {
			if o.hasSideEffects(ident.Value) {
				return true
			}
		}
		for _, arg := range n.Arguments {
			if o.hasSideEffectsInExpr(arg) {
				return true
			}
		}
	case *ast.InfixExpression:
		return o.hasSideEffectsInExpr(n.Left) || o.hasSideEffectsInExpr(n.Right)
	case *ast.PrefixExpression:
		return o.hasSideEffectsInExpr(n.Right)
	case *ast.ListLiteral:
		for _, el := range n.Elements {
			if o.hasSideEffectsInExpr(el) {
				return true
			}
		}
	case *ast.MapLiteral:
		for _, pair := range n.Pairs {
			if o.hasSideEffectsInExpr(pair.Key) || o.hasSideEffectsInExpr(pair.Value) {
				return true
			}
		}
	case *ast.IndexExpression:
		return o.hasSideEffectsInExpr(n.Left) || o.hasSideEffectsInExpr(n.Index)
	case *ast.SliceExpression:
		if o.hasSideEffectsInExpr(n.Left) {
			return true
		}
		if n.Start != nil && o.hasSideEffectsInExpr(n.Start) {
			return true
		}
		if n.End != nil && o.hasSideEffectsInExpr(n.End) {
			return true
		}
	}
	return false
}
