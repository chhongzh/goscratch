package codegen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/dave/jennifer/jen"
)

type scriptContext struct {
	build     *compiler
	target    *compileTarget
	procedure *procedure
	err       error
}

type node struct {
	*scriptContext
	id string
	*blockData
}

func (context *scriptContext) node(id string) node {
	return node{context, id, context.target.data.Blocks.byID[id]}
}

func (block node) fail(format string, args ...any) {
	if block.err == nil {
		block.err = fmt.Errorf("%s block %q (%s): %s", block.target.label(), block.id, block.Opcode, fmt.Sprintf(format, args...))
	}
}

func (block node) field(name string) string {
	text, _, err := field(block.blockData, name)
	if err != nil {
		block.fail("%v", err)
	}
	return text
}

func (block node) slotField(name string) *jen.Statement {
	_, id, err := field(block.blockData, name)
	if err != nil {
		block.fail("%v", err)
	}
	if name == "LIST" {
		return block.slot(id, "Lists")
	}
	return block.slot(id, "Vars")
}

func (block node) slot(id, fieldName string) *jen.Statement {
	local, global := block.target.vars, block.build.stage.vars
	if fieldName == "Lists" || fieldName == "ListMonitors" {
		local, global = block.target.lists, block.build.stage.lists
	}
	if index, exists := local.byID[id]; exists && !block.target.data.IsStage {
		return selfField(fieldName).Index(jen.Lit(index))
	}
	if index, exists := global.byID[id]; exists {
		return worldField("Stage").Dot(fieldName).Index(jen.Lit(index))
	}
	block.fail("unknown %s ID %q", fieldName, id)
	return selfField(fieldName).Index(jen.Lit(0))
}

func (build *compiler) emitScripts(target *compileTarget, singleEntry bool) error {
	for index, id := range target.data.Blocks.order {
		context := &scriptContext{build: build, target: target}
		block := context.node(id)
		if !block.TopLevel || block.Shadow {
			continue
		}
		event, arg := "", ""
		var threshold *jen.Statement
		switch block.Opcode {
		case "event_whenflagclicked":
			event = "flag"
		case "event_whenkeypressed":
			event, arg = "key", block.field("KEY_OPTION")
		case "event_whenthisspriteclicked", "event_whenstageclicked":
			event = "click"
		case "event_whenbroadcastreceived":
			event, arg = "broadcast", block.field("BROADCAST_OPTION")
		case "event_whenbackdropswitchesto":
			event, arg = "backdrop", block.field("BACKDROP")
		case "control_start_as_clone":
			event = "clone"
		case "event_whengreaterthan":
			event = "timer"
			if !strings.EqualFold(block.field("WHENGREATERTHANMENU"), "timer") {
				block.fail("only the timer threshold hat is supported")
			}
			threshold = jen.Func().Params(threadParameter()).Float64().Block(jen.Return(block.input("VALUE").number(build)))
		default:
			if strings.HasPrefix(block.Opcode, "event_when") {
				block.fail("unsupported event")
				return context.err
			}
			continue
		}
		name := "script" + strconv.Itoa(target.index) + "_" + strconv.Itoa(index)
		if singleEntry && event == "flag" {
			name = "entrypoint"
		}
		body := context.stack(block.Next)
		if context.err != nil {
			return context.err
		}
		build.file.Func().Id(name).Params(threadParameter()).Block(body...)
		if singleEntry && event == "flag" {
			build.entryTarget = target.index
			continue
		}
		script := jen.Dict{jen.Id("Event"): jen.Lit(event), jen.Id("Arg"): jen.Lit(arg), jen.Id("Run"): jen.Id(name)}
		if threshold != nil {
			script[jen.Id("Threshold")] = threshold
		}
		target.scripts = append(target.scripts, jen.Values(script))
	}
	return nil
}

func threadParameter() *jen.Statement {
	return jen.Id("thread").Op("*").Qual(runtimeImport, "Thread")
}

func runtimeCall(name string, args ...jen.Code) *jen.Statement {
	return jen.Qual(runtimeImport, name).Call(args...)
}

func threadCall(name string, args ...jen.Code) *jen.Statement {
	return jen.Id("thread").Dot(name).Call(args...)
}

func selfField(name string) *jen.Statement {
	return jen.Id("thread").Dot("Self").Dot(name)
}

func worldField(name string) *jen.Statement {
	return jen.Id("thread").Dot("World").Dot(name)
}

func (block node) nativeCall(native Native) *jen.Statement {
	if _, exists := block.build.imports[native.Import]; !exists {
		alias := "native" + strconv.Itoa(len(block.build.imports))
		block.build.imports[native.Import] = alias
		block.build.file.ImportAlias(native.Import, alias)
	}
	args := make([]jen.Code, 1, len(native.Inputs)+1)
	args[0] = jen.Id("thread")
	for _, key := range native.Inputs {
		args = append(args, block.input(key).value())
	}
	return jen.Qual(native.Import, native.Func).Call(args...)
}
