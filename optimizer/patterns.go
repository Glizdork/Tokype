package optimizer

import (
	"Tokype/ast"
)

func (o *Optimizer) foldArithmeticProgression(forStmt *ast.ForStatement) ast.Node {
	if forStmt.Body == nil || len(forStmt.Body.Statements) != 1 {
		return nil
	}

	assign, ok := forStmt.Body.Statements[0].(*ast.AssignStatement)
	if !ok {
		return nil
	}

	if assign.Name == nil {
		return nil
	}

	if v, exists := o.varValues[assign.Name.Value]; !exists || v == nil {
		return nil
	}

	infix, ok := assign.Value.(*ast.InfixExpression)
	if !ok || infix.Operator != "+" {
		return nil
	}

	leftIdent, ok1 := infix.Left.(*ast.Identifier)
	if !ok1 {
		return nil
	}

	if leftIdent.Value != assign.Name.Value {
		return nil
	}

	rightIdent, ok2 := infix.Right.(*ast.Identifier)
	if !ok2 {
		return o.foldSimpleArithmetic(forStmt)
	}

	if rightIdent.Value != forStmt.Initialization.Name.Value {
		return nil
	}

	startVal, ok := forStmt.Initialization.Value.(*ast.IntegerLiteral)
	if !ok {
		return nil
	}

	endVal, ok := forStmt.Condition.(*ast.InfixExpression)
	if !ok {
		return nil
	}

	endInt, ok := endVal.Right.(*ast.IntegerLiteral)
	if !ok {
		return nil
	}

	count := endInt.Value - startVal.Value + 1
	if count <= 0 {
		return nil
	}

	sum := count * (startVal.Value + endInt.Value) / 2

	return &ast.AssignStatement{
		Name:  assign.Name,
		Value: &ast.IntegerLiteral{Value: sum},
	}
}

func (o *Optimizer) foldSimpleArithmetic(forStmt *ast.ForStatement) ast.Node {
	if forStmt.Body == nil || len(forStmt.Body.Statements) != 1 {
		return nil
	}

	assign, ok := forStmt.Body.Statements[0].(*ast.AssignStatement)
	if !ok {
		return nil
	}

	if assign.Name == nil {
		return nil
	}

	if v, exists := o.varValues[assign.Name.Value]; !exists || v == nil {
		return nil
	}

	infix, ok := assign.Value.(*ast.InfixExpression)
	if !ok || infix.Operator != "+" {
		return nil
	}

	leftIdent, ok1 := infix.Left.(*ast.Identifier)
	if !ok1 {
		return nil
	}

	if leftIdent.Value != assign.Name.Value {
		return nil
	}

	_, ok2 := infix.Right.(*ast.IntegerLiteral)
	if !ok2 {
		return nil
	}

	startVal, ok := forStmt.Initialization.Value.(*ast.IntegerLiteral)
	if !ok {
		return nil
	}

	endVal, ok := forStmt.Condition.(*ast.InfixExpression)
	if !ok {
		return nil
	}

	endInt, ok := endVal.Right.(*ast.IntegerLiteral)
	if !ok {
		return nil
	}

	count := endInt.Value - startVal.Value + 1
	if count <= 0 {
		return nil
	}

	return &ast.AssignStatement{
		Name:  assign.Name,
		Value: &ast.IntegerLiteral{Value: count},
	}
}

func (o *Optimizer) removeEmptyFunctions(program *ast.Program) *ast.Program {
	return program
}
