package evaluator

import (
	"Tokype/ast"
	"Tokype/value"
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

var ProgramStartTime = time.Now()

type Environment struct {
	store map[string]value.Value
	cache map[string]int
	data  []value.Value
	outer *Environment
}

func NewEnvironment() *Environment {
	return &Environment{
		store: make(map[string]value.Value),
		cache: make(map[string]int),
		data:  make([]value.Value, 0, 16),
		outer: nil,
	}
}

func NewEnclosedEnvironment(outer *Environment) *Environment {
	env := NewEnvironment()
	env.outer = outer
	return env
}

func (e *Environment) Set(name string, val value.Value) value.Value {
	if id, ok := e.cache[name]; ok {
		e.data[id] = val
		e.store[name] = val
		return val
	}
	id := len(e.data)
	e.cache[name] = id
	e.data = append(e.data, val)
	e.store[name] = val
	return val
}

func (e *Environment) Get(name string) (value.Value, bool) {
	if id, ok := e.cache[name]; ok {
		if id < len(e.data) {
			return e.data[id], true
		}
	}
	val, ok := e.store[name]
	if ok {
		id := len(e.data)
		e.cache[name] = id
		e.data = append(e.data, val)
		e.store[name] = val
		return val, true
	}
	if e.outer != nil {
		return e.outer.Get(name)
	}
	return value.NewNilValue(), false
}

type ReturnSignal struct {
	Value value.Value
}

var FunctionStore = make(map[string]*value.FunctionObject)
var Reader = bufio.NewReader(os.Stdin)

func isNumber(v value.Value) bool {
	return v.Type == value.ValInt || v.Type == value.ValFloat
}

func evalNumberOperation(left, right value.Value, operator string, line, col int) value.Value {
	if left.Type == value.ValInt && right.Type == value.ValInt {
		switch operator {
		case "+":
			return value.NewIntValue(left.Int() + right.Int())
		case "-":
			return value.NewIntValue(left.Int() - right.Int())
		case "*":
			return value.NewIntValue(left.Int() * right.Int())
		case "/":
			if right.Int() == 0 {
				panic(value.NewRuntimeError("division by zero", line, col))
			}
			if left.Int()%right.Int() == 0 {
				return value.NewIntValue(left.Int() / right.Int())
			}
			return value.NewFloatValue(float64(left.Int()) / float64(right.Int()))
		case "%":
			if right.Int() == 0 {
				panic(value.NewRuntimeError("modulo by zero", line, col))
			}
			return value.NewIntValue(left.Int() % right.Int())
		}
	}

	leftVal, ok1 := left.ToFloat64()
	rightVal, ok2 := right.ToFloat64()
	if !ok1 || !ok2 {
		return value.NewNilValue()
	}

	var result float64
	switch operator {
	case "+":
		result = leftVal + rightVal
	case "-":
		result = leftVal - rightVal
	case "*":
		result = leftVal * rightVal
	case "/":
		if rightVal == 0 {
			panic(value.NewRuntimeError("division by zero", line, col))
		}
		result = leftVal / rightVal
	case "%":
		if rightVal == 0 {
			panic(value.NewRuntimeError("modulo by zero", line, col))
		}
		result = float64(int64(leftVal) % int64(rightVal))
	default:
		return value.NewNilValue()
	}

	if result == float64(int64(result)) {
		return value.NewIntValue(int64(result))
	}
	return value.NewFloatValue(result)
}

func evalNumberComparison(left, right value.Value, operator string) value.Value {
	leftVal, ok1 := left.ToFloat64()
	rightVal, ok2 := right.ToFloat64()
	if !ok1 || !ok2 {
		return value.NewNilValue()
	}
	switch operator {
	case "<":
		return value.NewBoolValue(leftVal < rightVal)
	case ">":
		return value.NewBoolValue(leftVal > rightVal)
	case "<=":
		return value.NewBoolValue(leftVal <= rightVal)
	case ">=":
		return value.NewBoolValue(leftVal >= rightVal)
	default:
		return value.NewNilValue()
	}
}

func evalPrefixExpression(operator string, right value.Value, line, col int) value.Value {
	switch operator {
	case "-":
		if right.Type == value.ValInt {
			return value.NewIntValue(-right.Int())
		}
		if right.Type == value.ValFloat {
			return value.NewFloatValue(-right.Float())
		}
		panic(value.NewRuntimeError("unknown operator: -"+right.Type.String(), line, col))
	case "!":
		if right.Type == value.ValBool {
			return value.NewBoolValue(!right.Bool())
		}
		panic(value.NewRuntimeError("!"+right.Type.String()+" is not supported", line, col))
	default:
		panic(value.NewRuntimeError("unknown operator: "+operator+right.Type.String(), line, col))
	}
}

func Eval(node ast.Node, env *Environment) (result value.Value) {
	defer func() {
		if r := recover(); r != nil {
			if rtErr, ok := r.(*value.RuntimeError); ok {
				panic(rtErr)
			}
			panic(r)
		}
	}()

	switch node := node.(type) {
	case *ast.Program:
		var result value.Value = value.NewNilValue()
		for _, statement := range node.Statements {
			if _, ok := statement.(*ast.FunctionStatement); ok {
				Eval(statement, env)
			}
		}
		for _, statement := range node.Statements {
			if _, ok := statement.(*ast.FunctionStatement); !ok {
				result = Eval(statement, env)
			}
		}
		return result

	case *ast.BlockStatement:
		var result value.Value = value.NewNilValue()
		for _, statement := range node.Statements {
			result = Eval(statement, env)
		}
		return result

	case *ast.ReturnStatement:
		var val value.Value = value.NewNilValue()
		if node.Value != nil {
			val = Eval(node.Value, env)
		}
		panic(ReturnSignal{Value: val})

	case *ast.DotExpression:
		if leftIdent, ok := node.Left.(*ast.Identifier); ok {
			fullName := leftIdent.Value + "_" + node.Right.Value
			if fn, ok := FunctionStore[fullName]; ok {
				return value.NewFunctionValue(fn)
			}
			if val, ok := env.Get(fullName); ok {
				return val
			}
		}
		return value.NewNilValue()

	case *ast.IntegerLiteral:
		return value.NewIntValue(node.Value)

	case *ast.FloatLiteral:
		return value.NewFloatValue(node.Value)

	case *ast.PrefixExpression:
		right := Eval(node.Right, env)
		if right.IsNil() || right.IsNull() {
			return value.Null()
		}
		return evalPrefixExpression(node.Operator, right, node.Line, node.Column)

	case *ast.StringLiteral:
		return value.NewStringValue(node.Value)

	case *ast.BooleanLiteral:
		return value.NewBoolValue(node.Value)

	case *ast.ListLiteral:
		elements := []value.Value{}
		for _, el := range node.Elements {
			evaluated := Eval(el, env)
			elements = append(elements, evaluated)
		}
		return value.NewListValue(&value.ListObject{Elements: elements})

	case *ast.MapLiteral:
		pairs := make(map[value.Value]value.Value, len(node.Pairs))
		for _, pair := range node.Pairs {
			key := Eval(pair.Key, env)
			val := Eval(pair.Value, env)
			pairs[key] = val
		}
		return value.NewMapValue(&value.MapObject{Elements: pairs})

	case *ast.Identifier:
		val, ok := env.Get(node.Value)
		if !ok {
			if fn, ok := FunctionStore[node.Value]; ok {
				return value.NewFunctionValue(fn)
			}
			return value.NewNilValue()
		}
		return val

	case *ast.NullLiteral:
		return value.Null()

	case *ast.InfixExpression:
		leftVal := Eval(node.Left, env)
		rightVal := Eval(node.Right, env)

		if leftVal.IsNil() || rightVal.IsNil() {
			return value.NewNilValue()
		}

		if leftVal.IsNull() && rightVal.IsNull() {
			switch node.Operator {
			case "==":
				return value.NewBoolValue(true)
			case "?=":
				return value.NewBoolValue(false)
			default:
				return value.NewNullValue()
			}
		}

		if leftVal.IsNull() || rightVal.IsNull() {
			switch node.Operator {
			case "==":
				return value.NewBoolValue(false)
			case "?=":
				return value.NewBoolValue(true)
			default:
				return value.NewNullValue()
			}
		}

		switch node.Operator {
		case "+":
			if leftVal.Type == value.ValString {
				return value.NewStringValue(leftVal.Str() + rightVal.String())
			}
			if rightVal.Type == value.ValString {
				return value.NewStringValue(leftVal.String() + rightVal.Str())
			}
			return evalNumberOperation(leftVal, rightVal, "+", node.Line, node.Column)
		case "-":
			if leftVal.Type == value.ValString && rightVal.Type == value.ValString {
				result := leftVal.Str()
				for _, ch := range rightVal.Str() {
					result = strings.ReplaceAll(result, string(ch), "")
				}
				return value.NewStringValue(result)
			}
			if leftVal.Type == value.ValList && rightVal.Type == value.ValList {
				leftList := leftVal.List()
				rightList := rightVal.List()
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
			if leftVal.Type == value.ValList && rightVal.Type != value.ValList {
				list := leftVal.List()
				if list != nil {
					newElements := []value.Value{}
					for _, el := range list.Elements {
						if !value.Equal(el, rightVal) {
							newElements = append(newElements, el)
						}
					}
					return value.NewListValue(&value.ListObject{Elements: newElements})
				}
			}
			return evalNumberOperation(leftVal, rightVal, "-", node.Line, node.Column)
		case "*":
			if leftVal.Type == value.ValString && rightVal.Type == value.ValInt {
				result := ""
				for i := int64(0); i < rightVal.Int(); i++ {
					result += leftVal.Str()
				}
				return value.NewStringValue(result)
			}
			if leftVal.Type == value.ValList && rightVal.Type == value.ValInt {
				list := leftVal.List()
				newElements := []value.Value{}
				for i := int64(0); i < rightVal.Int(); i++ {
					newElements = append(newElements, list.Elements...)
				}
				return value.NewListValue(&value.ListObject{Elements: newElements})
			}
			return evalNumberOperation(leftVal, rightVal, "*", node.Line, node.Column)
		case "/":
			return evalNumberOperation(leftVal, rightVal, "/", node.Line, node.Column)
		case "%":
			return evalNumberOperation(leftVal, rightVal, "%", node.Line, node.Column)
		case "==":
			if isNumber(leftVal) && isNumber(rightVal) {
				l, _ := leftVal.ToFloat64()
				r, _ := rightVal.ToFloat64()
				return value.NewBoolValue(l == r)
			}
			return value.NewBoolValue(value.Equal(leftVal, rightVal))
		case "?=":
			if isNumber(leftVal) && isNumber(rightVal) {
				l, _ := leftVal.ToFloat64()
				r, _ := rightVal.ToFloat64()
				return value.NewBoolValue(l != r)
			}
			return value.NewBoolValue(!value.Equal(leftVal, rightVal))
		case "<", ">", "<=", ">=":
			return evalNumberComparison(leftVal, rightVal, node.Operator)
		default:
			return value.NewNilValue()
		}

	case *ast.AssignStatement:
		val := Eval(node.Value, env)
		env.Set(node.Name.Value, val)
		return val

	case *ast.FunctionStatement:
		fn := &value.FunctionObject{
			Parameters: make([]uint16, len(node.Parameters)),
			NativeFn:   nil,
		}
		FunctionStore[node.Name.Value] = fn
		return value.NewFunctionValue(fn)

	case *ast.ForStatement:
		Eval(node.Initialization, env)
		for {
			cond := Eval(node.Condition, env)
			if cond.IsNil() {
				break
			}
			if cond.Type == value.ValBool && !cond.Bool() {
				break
			}
			Eval(node.Body, env)
			Eval(node.Update, env)
		}
		return value.NewNilValue()

	case *ast.WhileStatement:
		for {
			cond := Eval(node.Condition, env)
			if cond.IsNil() || cond.IsNull() {
				break
			}
			if cond.Type == value.ValBool && !cond.Bool() {
				break
			}
			Eval(node.Body, env)
		}
		return value.NewNilValue()

	case *ast.IndexExpression:
		left := Eval(node.Left, env)
		if left.IsNil() {
			return value.NewNilValue()
		}
		index := Eval(node.Index, env)
		if index.IsNil() {
			return value.NewNilValue()
		}

		if left.Type == value.ValRepeat {
			repeatObj := left.Repeat()
			if repeatObj == nil {
				panic(value.NewRuntimeError("invalid repeat object", node.Line, node.Column))
			}
			idx, ok := index.ToInt64()
			if !ok {
				panic(value.NewRuntimeError("index must be a number", node.Line, node.Column))
			}
			if idx < 0 || idx >= repeatObj.Count {
				panic(value.NewRuntimeError(
					fmt.Sprintf("index %d out of bounds (length: %d)", idx, repeatObj.Count),
					node.Line, node.Column))
			}
			return repeatObj.Value
		}

		if left.Type == value.ValList {
			list := left.List()
			if list == nil {
				panic(value.NewRuntimeError("invalid list object", node.Line, node.Column))
			}
			idx, ok := index.ToInt64()
			if !ok {
				panic(value.NewRuntimeError("index must be a number", node.Line, node.Column))
			}
			if idx < 0 || idx >= int64(len(list.Elements)) {
				panic(value.NewRuntimeError(
					fmt.Sprintf("index %d out of bounds (length: %d)", idx, len(list.Elements)),
					node.Line, node.Column))
			}
			return list.Elements[idx]
		}

		if left.Type == value.ValMap {
			mapObj := left.Map()
			if mapObj == nil {
				panic(value.NewRuntimeError("invalid map object", node.Line, node.Column))
			}
			val, ok := mapObj.Elements[index]
			if !ok {
				panic(value.NewRuntimeError(
					fmt.Sprintf("key %v not found in the dictionary", index),
					node.Line, node.Column))
			}
			return val
		}

		panic(value.NewRuntimeError(
			"indexing is not supported for the type "+left.Type.String(),
			node.Line, node.Column))

	case *ast.AssignIndexStatement:
		left := Eval(node.Left.Left, env)
		if left.IsNil() {
			return value.NewNilValue()
		}
		index := Eval(node.Left.Index, env)
		if index.IsNil() {
			return value.NewNilValue()
		}
		val := Eval(node.Value, env)
		if val.IsNil() {
			return value.NewNilValue()
		}

		if left.Type == value.ValRepeat {
			panic(value.NewRuntimeError("cannot assign to repeat object (read-only)", node.Line, node.Column))
		}

		if left.Type == value.ValList {
			list := left.List()
			if list == nil {
				panic(value.NewRuntimeError("invalid list object", node.Line, node.Column))
			}
			idx, ok := index.ToInt64()
			if !ok {
				panic(value.NewRuntimeError("index must be a number", node.Line, node.Column))
			}
			if idx < 0 || idx >= int64(len(list.Elements)) {
				panic(value.NewRuntimeError(
					fmt.Sprintf("index %d out of bounds", idx),
					node.Line, node.Column))
			}
			list.Elements[idx] = val
			return val
		}

		if left.Type == value.ValMap {
			mapObj := left.Map()
			if mapObj == nil {
				panic(value.NewRuntimeError("invalid map object", node.Line, node.Column))
			}
			mapObj.Elements[index] = val
			return val
		}

		panic(value.NewRuntimeError(
			"index assignment not supported for "+left.Type.String(),
			node.Line, node.Column))

	case *ast.SliceExpression:
		left := Eval(node.Left, env)
		if left.IsNil() {
			return value.NewNilValue()
		}
		if left.Type != value.ValList {
			panic(value.NewRuntimeError(
				"slicing works only with lists; got "+left.Type.String(),
				node.Line, node.Column))
		}
		list := left.List()
		if list == nil {
			panic(value.NewRuntimeError("invalid list object", node.Line, node.Column))
		}

		start := 0
		end := len(list.Elements)

		if node.Start != nil {
			startVal := Eval(node.Start, env)
			if startVal.IsNil() {
				return value.NewNilValue()
			}
			s, ok := startVal.ToInt64()
			if !ok {
				panic(value.NewRuntimeError("slice start must be a number", node.Line, node.Column))
			}
			start = int(s)
		}

		if node.End != nil {
			endVal := Eval(node.End, env)
			if endVal.IsNil() {
				return value.NewNilValue()
			}
			e, ok := endVal.ToInt64()
			if !ok {
				panic(value.NewRuntimeError("slice end must be a number", node.Line, node.Column))
			}
			end = int(e)
		}

		if start < 0 {
			start = 0
		}
		if end > len(list.Elements) {
			end = len(list.Elements)
		}
		if start > end {
			return value.NewListValue(&value.ListObject{Elements: []value.Value{}})
		}
		return value.NewListValue(&value.ListObject{
			Elements: list.Elements[start:end],
		})

	case *ast.IfExpression:
		condition := Eval(node.Condition, env)
		if condition.IsNil() {
			return value.NewNilValue()
		}
		if condition.Type == value.ValBool && condition.Bool() {
			return Eval(node.Consequence, env)
		}
		for _, elif := range node.Alternative {
			elifCond := Eval(elif.Condition, env)
			if elifCond.IsNil() {
				continue
			}
			if elifCond.Type == value.ValBool && elifCond.Bool() {
				return Eval(elif.Consequence, env)
			}
		}
		if node.Else != nil {
			return Eval(node.Else, env)
		}
		return value.NewNilValue()

	case *ast.CallExpression:
		var funcName string
		var fnObj *value.FunctionObject

		switch fn := node.Function.(type) {
		case *ast.Identifier:
			funcName = fn.Value

			if funcName == "repeat" {
				if len(node.Arguments) != 2 {
					panic(value.NewRuntimeError("repeat() requires 2 arguments (value, count)", node.Line, node.Column))
				}
				val := Eval(node.Arguments[0], env)
				countVal := Eval(node.Arguments[1], env)
				if val.IsNil() || countVal.IsNil() {
					return value.NewNilValue()
				}
				count, ok := countVal.ToInt64()
				if !ok {
					panic(value.NewRuntimeError("count must be a number", node.Line, node.Column))
				}
				if count < 0 || count > 1000000000 {
					panic(value.NewRuntimeError(
						fmt.Sprintf("count %d is too large (max 1,000,000,000)", count),
						node.Line, node.Column))
				}
				if count <= 100000 {
					elements := make([]value.Value, count)
					for i := int64(0); i < count; i++ {
						elements[i] = val
					}
					return value.NewListValue(&value.ListObject{Elements: elements})
				}
				return value.NewRepeatValue(val, count)
			}

			if funcName == "reserve" {
				if len(node.Arguments) != 2 {
					panic(value.NewRuntimeError("reserve() requires 2 arguments (list, capacity)", node.Line, node.Column))
				}
				listArg := Eval(node.Arguments[0], env)
				var list *value.ListObject
				if listArg.IsNil() || listArg.Type != value.ValList {
					list = &value.ListObject{Elements: []value.Value{}}
				} else {
					list = listArg.List()
					if list == nil {
						panic(value.NewRuntimeError("invalid list object", node.Line, node.Column))
					}
				}
				capacityVal := Eval(node.Arguments[1], env)
				if capacityVal.IsNil() {
					panic(value.NewRuntimeError("capacity is nil", node.Line, node.Column))
				}
				capacity, ok := capacityVal.ToInt64()
				if !ok {
					panic(value.NewRuntimeError("capacity must be a number", node.Line, node.Column))
				}
				if capacity < 0 {
					panic(value.NewRuntimeError("capacity cannot be negative", node.Line, node.Column))
				}
				if capacity > 100000000 {
					panic(value.NewRuntimeError(
						fmt.Sprintf("capacity %d is too large (max 100,000,000)", capacity),
						node.Line, node.Column))
				}
				newList := &value.ListObject{
					Elements: make([]value.Value, 0, capacity),
				}
				newList.Elements = append(newList.Elements, list.Elements...)
				return value.NewListValue(newList)
			}

			if funcName == "print" {
				for i, arg := range node.Arguments {
					val := Eval(arg, env)
					if i > 0 {
						fmt.Print(" ")
					}
					if !val.IsNil() {
						fmt.Print(val.String())
					}
				}
				fmt.Println()
				return value.NewNilValue()
			}

			if funcName == "input" {
				if len(node.Arguments) > 0 {
					prompt := Eval(node.Arguments[0], env)
					if !prompt.IsNil() {
						fmt.Print(prompt.String())
					}
				}
				input, _ := Reader.ReadString('\n')
				input = strings.TrimSpace(input)

				if num, err := strconv.ParseFloat(input, 64); err == nil {
					if num == float64(int64(num)) {
						return value.NewIntValue(int64(num))
					}
					return value.NewFloatValue(num)
				}
				if num, err := strconv.ParseInt(input, 10, 64); err == nil {
					return value.NewIntValue(num)
				}
				return value.NewStringValue(input)
			}

			if funcName == "negate" {
				if len(node.Arguments) != 1 {
					panic(value.NewRuntimeError("negate() requires exactly 1 argument", node.Line, node.Column))
				}
				arg := Eval(node.Arguments[0], env)
				if arg.IsNil() {
					return value.NewNilValue()
				}
				if arg.Type == value.ValInt {
					return value.NewIntValue(-arg.Int())
				}
				if arg.Type == value.ValFloat {
					return value.NewFloatValue(-arg.Float())
				}
				panic(value.NewRuntimeError(
					"negate() works only with numbers, got "+arg.Type.String(),
					node.Line, node.Column))
			}

			if funcName == "len" {
				if len(node.Arguments) != 1 {
					panic(value.NewRuntimeError("len requires 1 argument", node.Line, node.Column))
				}
				arg := Eval(node.Arguments[0], env)
				if arg.IsNil() {
					return value.NewNilValue()
				}
				switch arg.Type {
				case value.ValList:
					list := arg.List()
					if list == nil {
						panic(value.NewRuntimeError("invalid list object", node.Line, node.Column))
					}
					return value.NewIntValue(int64(len(list.Elements)))
				case value.ValString:
					return value.NewIntValue(int64(len(arg.Str())))
				default:
					panic(value.NewRuntimeError(
						"len() is not supported for the type "+arg.Type.String(),
						node.Line, node.Column))
				}
			}

			if funcName == "push" {
				if len(node.Arguments) != 2 {
					panic(value.NewRuntimeError("push() requires 2 arguments (a list and an element)", node.Line, node.Column))
				}
				listArg := Eval(node.Arguments[0], env)
				elemArg := Eval(node.Arguments[1], env)
				if listArg.Type == value.ValList {
					list := listArg.List()
					if list == nil {
						panic(value.NewRuntimeError("invalid list object", node.Line, node.Column))
					}
					list.Elements = append(list.Elements, elemArg)
					return listArg
				}
				panic(value.NewRuntimeError("push() works only with lists", node.Line, node.Column))
			}

			if funcName == "pop" {
				if len(node.Arguments) != 1 {
					panic(value.NewRuntimeError("pop() requires 1 argument (a list)", node.Line, node.Column))
				}
				listArg := Eval(node.Arguments[0], env)
				if listArg.Type == value.ValList {
					list := listArg.List()
					if list == nil {
						panic(value.NewRuntimeError("invalid list object", node.Line, node.Column))
					}
					if len(list.Elements) == 0 {
						panic(value.NewRuntimeError("pop() on an empty list", node.Line, node.Column))
					}
					newList := &value.ListObject{
						Elements: list.Elements[:len(list.Elements)-1],
					}
					return value.NewListValue(newList)
				}
				panic(value.NewRuntimeError("pop() works only with lists", node.Line, node.Column))
			}

			if funcName == "first" {
				if len(node.Arguments) != 1 {
					panic(value.NewRuntimeError("first() requires 1 argument (a list)", node.Line, node.Column))
				}
				listArg := Eval(node.Arguments[0], env)
				if listArg.Type == value.ValList {
					list := listArg.List()
					if list == nil {
						panic(value.NewRuntimeError("invalid list object", node.Line, node.Column))
					}
					if len(list.Elements) == 0 {
						return value.NewNilValue()
					}
					return list.Elements[0]
				}
				panic(value.NewRuntimeError("first() works only with lists", node.Line, node.Column))
			}

			if funcName == "rest" {
				if len(node.Arguments) != 1 {
					panic(value.NewRuntimeError("rest() requires 1 argument (a list)", node.Line, node.Column))
				}
				listArg := Eval(node.Arguments[0], env)
				if listArg.Type == value.ValList {
					list := listArg.List()
					if list == nil {
						panic(value.NewRuntimeError("invalid list object", node.Line, node.Column))
					}
					if len(list.Elements) == 0 {
						return value.NewListValue(&value.ListObject{Elements: []value.Value{}})
					}
					return value.NewListValue(&value.ListObject{Elements: list.Elements[1:]})
				}
				panic(value.NewRuntimeError("rest() works only with lists", node.Line, node.Column))
			}

			if funcName == "contains" {
				if len(node.Arguments) != 2 {
					panic(value.NewRuntimeError("contains() requires 2 arguments (list and element)", node.Line, node.Column))
				}
				listArg := Eval(node.Arguments[0], env)
				elemArg := Eval(node.Arguments[1], env)
				if listArg.Type == value.ValList {
					list := listArg.List()
					if list == nil {
						panic(value.NewRuntimeError("invalid list object", node.Line, node.Column))
					}
					for _, el := range list.Elements {
						if value.Equal(el, elemArg) {
							return value.NewBoolValue(true)
						}
					}
					return value.NewBoolValue(false)
				}
				panic(value.NewRuntimeError("contains() works only with lists", node.Line, node.Column))
			}

			if funcName == "get_time" {
				if len(node.Arguments) != 0 {
					panic(value.NewRuntimeError("arguments cannot be passed", node.Line, node.Column))
				}
				duration := time.Since(ProgramStartTime)
				return value.NewFloatValue(duration.Seconds())
			}

			var ok bool
			fnObj, ok = FunctionStore[funcName]
			if !ok {
				panic(value.NewRuntimeError(
					fmt.Sprintf("function '%s' not found", funcName),
					node.Line, node.Column))
			}

		default:
			fnObjVal := Eval(node.Function, env)
			if fnObjVal.IsNil() {
				panic(value.NewRuntimeError("cannot call non-function expression", node.Line, node.Column))
			}
			if fnObjVal.Type != value.ValFunction {
				panic(value.NewRuntimeError(
					"cannot call non-function type "+fnObjVal.Type.String(),
					node.Line, node.Column))
			}
			fnObj = fnObjVal.Function()
			if fnObj == nil {
				panic(value.NewRuntimeError("invalid function object", node.Line, node.Column))
			}
		}

		if fnObj == nil {
			panic(value.NewRuntimeError("function object is nil", node.Line, node.Column))
		}

		args := []value.Value{}
		for _, arg := range node.Arguments {
			args = append(args, Eval(arg, env))
		}

		extendedEnv := NewEnclosedEnvironment(env)
		for paramIdx, slot := range fnObj.Parameters {
			if paramIdx < len(args) {
				_ = slot
				extendedEnv.Set(fmt.Sprintf("__arg%d", paramIdx), args[paramIdx])
			}
		}

		var bodyResult value.Value = value.NewNilValue()
		return bodyResult
	}

	return value.NewNilValue()
}
