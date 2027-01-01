package codegen

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/dave/jennifer/jen"
)

type valueKind uint8

const (
	valueKindDynamic valueKind = iota
	valueKindNumber
	valueKindString
	valueKindBoolean
)

type expression struct {
	code   *jen.Statement
	kind   valueKind
	known  any
	mayNaN bool
}

func literal(value any) expression {
	switch value := value.(type) {
	case float64:
		code := jen.Lit(value)
		switch {
		case math.IsNaN(value):
			code = jen.Qual("math", "NaN").Call()
		case math.IsInf(value, 1):
			code = jen.Qual("math", "Inf").Call(jen.Lit(1))
		case math.IsInf(value, -1):
			code = jen.Qual("math", "Inf").Call(jen.Lit(-1))
		case value == 0 && math.Signbit(value):
			code = jen.Qual("math", "Copysign").Call(jen.Lit(0), jen.Lit(-1))
		}
		return expression{code: code, kind: valueKindNumber, known: value, mayNaN: math.IsNaN(value)}
	case string:
		return expression{code: jen.Lit(value), kind: valueKindString, known: value}
	case bool:
		return expression{code: jen.Lit(value), kind: valueKindBoolean, known: value}
	default:
		return expression{code: jen.Lit(""), kind: valueKindString, known: ""}
	}
}

func (expr expression) value() *jen.Statement {
	switch expr.kind {
	case valueKindNumber:
		return runtimeCall("Num", expr.code)
	case valueKindString:
		return runtimeCall("Str", expr.code)
	case valueKindBoolean:
		return runtimeCall("Bool", expr.code)
	default:
		return expr.code
	}
}

var decimalLiteral = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?$`)

func (expr expression) knownNumber() (float64, bool) {
	switch value := expr.known.(type) {
	case float64:
		if math.IsNaN(value) {
			return 0, true
		}
		return value, true
	case bool:
		if value {
			return 1, true
		}
		return 0, true
	case string:
		text := strings.Trim(value, " \t\n\r\v\f")
		if text == "" {
			return 0, true
		}
		if decimalLiteral.MatchString(text) {
			value, err := strconv.ParseFloat(text, 64)
			return value, err == nil
		}
	}
	return 0, false
}

func (expr expression) number(build *compiler) *jen.Statement {
	if _, ok := expr.known.(float64); ok && !expr.mayNaN {
		return expr.code
	}
	if value, ok := expr.knownNumber(); ok {
		return literal(value).code
	}
	if expr.kind != valueKindNumber {
		return jen.Add(expr.value()).Dot("Number").Call()
	}
	if expr.mayNaN {
		build.needsNumber = true
		return jen.Id("scratchNumber").Call(expr.code)
	}
	return expr.code
}

func (expr expression) text() *jen.Statement {
	if expr.kind == valueKindString {
		return expr.code
	}
	return jen.Add(expr.value()).Dot("String").Call()
}

func (expr expression) boolean() *jen.Statement {
	if expr.kind == valueKindBoolean {
		return expr.code
	}
	return jen.Add(expr.value()).Dot("Bool").Call()
}

func dynamic(code *jen.Statement) expression {
	return expression{code: code, kind: valueKindDynamic}
}

func numberExpr(code *jen.Statement, mayNaN bool) expression {
	return expression{code: code, kind: valueKindNumber, mayNaN: mayNaN}
}

func textExpr(code *jen.Statement) expression {
	return expression{code: code, kind: valueKindString}
}

func boolExpr(code *jen.Statement) expression {
	return expression{code: code, kind: valueKindBoolean}
}

func (block node) input(key string) expression {
	value := block.wires[key].value()
	if value.block != "" {
		return block.scriptContext.node(value.block).reporter()
	}
	if value.literal != nil {
		switch value.literal.kind {
		case 12:
			return dynamic(block.slot(value.literal.id, "Vars"))
		case 13:
			return textExpr(block.slot(value.literal.id, "Lists").Dot("String").Call())
		default:
			return literal(value.literal.value)
		}
	}
	return literal("")
}

func (block node) arithmetic(operator string) expression {
	left, right := block.input("NUM1"), block.input("NUM2")
	leftNum, knownLeft := left.knownNumber()
	rightNum, knownRight := right.knownNumber()
	if knownLeft && knownRight {
		switch operator {
		case "+":
			return literal(leftNum + rightNum)
		case "-":
			return literal(leftNum - rightNum)
		case "*":
			return literal(leftNum * rightNum)
		case "/":
			return literal(leftNum / rightNum)
		}
	}
	leftCode, rightCode := left.number(block.build), right.number(block.build)
	leftFinite := knownLeft && !math.IsInf(leftNum, 0)
	rightFinite := knownRight && !math.IsInf(rightNum, 0)
	mayNaN := true
	switch operator {
	case "+", "-":
		mayNaN = !leftFinite && !rightFinite
	case "*":
		mayNaN = !(leftFinite && leftNum != 0 || rightFinite && rightNum != 0)
	case "/":
		mayNaN = !(rightFinite && rightNum != 0)
		if knownRight && rightNum == 0 && !math.Signbit(rightNum) {
			rightCode = jen.Qual("math", "Copysign").Call(jen.Lit(0), jen.Lit(1))
		}
	}
	return numberExpr(jen.Parens(jen.Add(leftCode).Op(operator).Add(rightCode)), mayNaN)
}

func (block node) comparison(operator string) expression {
	left, right := block.input("OPERAND1"), block.input("OPERAND2")
	return boolExpr(runtimeCall("Compare", left.value(), right.value()).Op(operator).Lit(0))
}

func (build *compiler) emitNumericHelpers() {
	if build.needsNumber {
		build.file.Func().Id("scratchNumber").Params(jen.Id("value").Float64()).Float64().Block(
			jen.If(jen.Id("value").Op("!=").Id("value")).Block(jen.Return(jen.Lit(0))),
			jen.Return(jen.Id("value")),
		)
	}
	for _, helper := range []struct {
		name, op string
		needed   bool
	}{{"scratchAnd", "&&", build.needsAnd}, {"scratchOr", "||", build.needsOr}} {
		if helper.needed {
			build.file.Func().Id(helper.name).Params(jen.Id("left").Bool(), jen.Id("right").Bool()).Bool().Block(
				jen.Return(jen.Id("left").Op(helper.op).Id("right")),
			)
		}
	}
}
