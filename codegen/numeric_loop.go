package codegen

import (
	"strconv"

	"github.com/dave/jennifer/jen"
)

type numericLoop struct {
	locals map[string]string
	loads  []jen.Code
	stores []jen.Code
	dirty  map[string]bool
	check  *jen.Statement
}

func (block node) numericRepeat(times jen.Code, first string, fallback []jen.Code) *jen.Statement {
	if first == "" || block.procedure == nil || !block.procedure.warp {
		return nil
	}
	loop := numericLoop{locals: make(map[string]string), dirty: make(map[string]bool)}
	var body []jen.Code
	for id := first; id != ""; {
		command := block.node(id)
		if command.Opcode != "data_changevariableby" && command.Opcode != "data_setvariableto" {
			return nil
		}
		input := command.wires["VALUE"].value()
		if command.Opcode == "data_setvariableto" && (input.block == "" || command.node(input.block).Opcode == "data_variable") {
			return nil
		}
		right := loop.operand(command, "VALUE")
		if right == nil {
			return nil
		}
		_, variable, err := field(command.blockData, "VARIABLE")
		if err != nil {
			return nil
		}
		name := loop.local(command, variable)
		if command.Opcode == "data_changevariableby" {
			body = append(body, jen.Id(name).Op("+=").Add(right))
		} else {
			body = append(body, jen.Id(name).Op("=").Add(right))
		}
		if !loop.dirty[variable] {
			loop.dirty[variable] = true
			loop.stores = append(loop.stores, command.slot(variable, "Vars").Op("=").Add(runtimeCall("Num", jen.Id(name))))
			if loop.check == nil {
				loop.check = jen.Empty()
			} else {
				loop.check.Op("||")
			}
			loop.check.Id(name).Op("!=").Id(name)
		}
		id = command.Next
	}
	batch := []jen.Code{jen.Id("count").Op(":=").Add(threadCall("NumericBatch", jen.Id("remaining")))}
	batch = append(batch, loop.loads...)
	batch = append(batch,
		jen.For(jen.Range().Id("count")).Block(body...),
		jen.If(loop.check).Block(jen.For(jen.Range().Id("count")).Block(fallback...)).Else().Block(loop.stores...),
		jen.Id("remaining").Op("-=").Float64().Call(jen.Id("count")),
		threadCall("EndBatch", jen.Id("count")),
	)
	return jen.For(jen.Id("remaining").Op(":=").Add(runtimeCall("Round", times)), jen.Id("remaining").Op(">").Lit(0), jen.Empty()).Block(batch...)
}

func (loop *numericLoop) local(block node, id string) string {
	if name, found := loop.locals[id]; found {
		return name
	}
	name := "slot" + strconv.Itoa(len(loop.locals))
	loop.locals[id] = name
	loop.loads = append(loop.loads, jen.Id(name).Op(":=").Add(block.slot(id, "Vars")).Dot("Number").Call())
	return name
}

func (loop *numericLoop) operand(parent node, key string) *jen.Statement {
	input := parent.wires[key].value()
	if literal := input.literal; literal != nil {
		if literal.kind == 12 {
			return jen.Id(loop.local(parent, literal.id))
		}
		if literal.kind > 8 {
			return nil
		}
		name := "constant" + strconv.Itoa(len(loop.loads))
		loop.loads = append(loop.loads, jen.Id(name).Op(":=").Float64().Call(parent.input(key).number(parent.build)))
		return jen.Id(name)
	}
	if input.block == "" {
		return nil
	}
	block := parent.node(input.block)
	var operator string
	switch block.Opcode {
	case "data_variable":
		_, id, err := field(block.blockData, "VARIABLE")
		if err != nil {
			return nil
		}
		return jen.Id(loop.local(block, id))
	case "operator_add":
		operator = "+"
	case "operator_subtract":
		operator = "-"
	case "operator_multiply":
		operator = "*"
	case "operator_divide":
		operator = "/"
	default:
		return nil
	}
	left, right := loop.operand(block, "NUM1"), loop.operand(block, "NUM2")
	if left == nil || right == nil {
		return nil
	}
	return jen.Float64().Call(left.Op(operator).Add(right))
}
