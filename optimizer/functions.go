package optimizer

import (
	"Tokype/ast"
	"Tokype/evaluator"
)

func (o *Optimizer) foldFunctionCalls(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.Program:
		for i, stmt := range n.Statements {
			n.Statements[i] = o.foldFunctionCalls(stmt)
		}
		return n

	case *ast.BlockStatement:
		for i, stmt := range n.Statements {
			n.Statements[i] = o.foldFunctionCalls(stmt)
		}
		return n

	case *ast.FunctionStatement:
		if n.Body != nil {
			n.Body = o.foldFunctionCalls(n.Body).(*ast.BlockStatement)
		}
		return n

	case *ast.AssignStatement:
		if call, ok := n.Value.(*ast.CallExpression); ok {
			if ident, ok := call.Function.(*ast.Identifier); ok {
				if fn, exists := o.functions[ident.Value]; exists {
					if result := o.evaluatePureFunction(fn, call.Arguments); result != nil {
						n.Value = result
					}
				}
			}
		}
		return n

	default:
		return n
	}
}

func (o *Optimizer) evaluatePureFunction(fn *ast.FunctionStatement, args []ast.Expression) (result ast.Expression) {
	if len(args) != len(fn.Parameters) {
		return nil
	}

	for _, arg := range args {
		if !o.isConstantExpr(arg) {
			return nil
		}
	}

	if o.hasSideEffectsInFunctionWith(fn, make(map[string]bool)) {
		return nil
	}

	if o.hasRecursion(fn) {
		return nil
	}

	env := evaluator.NewEnvironment()
	for i, param := range fn.Parameters {
		val := evaluator.Eval(args[i], env)
		env.Set(param.Value, val)
	}

	defer func() {
		if r := recover(); r != nil {
			if signal, ok := r.(evaluator.ReturnSignal); ok {
				result = o.valueToLiteral(signal.Value)
				return
			}
			result = nil
		}
	}()

	evaluator.Eval(fn.Body, env)
	return nil
}

func (o *Optimizer) hasRecursion(fn *ast.FunctionStatement) bool {
	if fn.Name == nil || fn.Body == nil {
		return false
	}
	return o.callsFunction(fn.Body, fn.Name.Value)
}

func (o *Optimizer) callsFunction(node ast.Node, name string) bool {
	switch n := node.(type) {
	case *ast.BlockStatement:
		for _, s := range n.Statements {
			if o.callsFunction(s, name) {
				return true
			}
		}
	case *ast.CallExpression:
		if ident, ok := n.Function.(*ast.Identifier); ok {
			if ident.Value == name {
				return true
			}
		}
		for _, arg := range n.Arguments {
			if o.callsFunction(arg, name) {
				return true
			}
		}
	case *ast.IfExpression:
		if o.callsFunction(n.Consequence, name) {
			return true
		}
		for _, alt := range n.Alternative {
			if o.callsFunction(alt.Consequence, name) {
				return true
			}
		}
		if n.Else != nil {
			return o.callsFunction(n.Else, name)
		}
	case *ast.ReturnStatement:
		if n.Value != nil {
			return o.callsFunction(n.Value, name)
		}
	case *ast.AssignStatement:
		return o.callsFunction(n.Value, name)
	case *ast.InfixExpression:
		return o.callsFunction(n.Left, name) || o.callsFunction(n.Right, name)
	case *ast.PrefixExpression:
		return o.callsFunction(n.Right, name)
	case *ast.ForStatement:
		return o.callsFunction(n.Body, name)
	case *ast.WhileStatement:
		return o.callsFunction(n.Body, name)
	}
	return false
}

func (o *Optimizer) isConstantExpr(expr ast.Expression) bool {
	switch e := expr.(type) {
	case *ast.IntegerLiteral, *ast.FloatLiteral, *ast.StringLiteral, *ast.BooleanLiteral, *ast.NullLiteral:
		return true
	case *ast.PrefixExpression:
		return o.isConstantExpr(e.Right)
	case *ast.InfixExpression:
		return o.isConstantExpr(e.Left) && o.isConstantExpr(e.Right)
	default:
		return false
	}
}
