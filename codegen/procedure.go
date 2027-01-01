package codegen

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/dave/jennifer/jen"
)

type argument struct {
	id          string
	boolean     bool
	fallback    any
	usesDefault bool
}

type procedure struct {
	name      string
	target    *compileTarget
	start     string
	warp      bool
	args      []argument
	byName    map[string]int
	needed    bool
	body      []jen.Code
	calls     []*procedure
	recursive bool
}

func (target *compileTarget) collectProcedures(owners map[string]string) error {
	blocks := target.data.Blocks
	target.procedures = make(map[string]*procedure)
	for index, id := range blocks.order {
		definition := blocks.byID[id]
		if definition.Opcode != "procedures_definition" {
			continue
		}
		wire := definition.wires["custom_block"]
		prototypeID := wire.value().block
		prototype := blocks.byID[prototypeID]
		if !definition.TopLevel || definition.Shadow || prototype == nil || prototype.Opcode != "procedures_prototype" || prototype.Next != "" {
			return fmt.Errorf("procedure definition %q has an invalid prototype", id)
		}
		code := prototype.Mutation.ProcCode
		if code == "" || target.procedures[code] != nil {
			return fmt.Errorf("procedure definition %q has missing or duplicate proccode %q", id, code)
		}
		proc, err := procedureSignature(prototype, blocks)
		if err != nil {
			return fmt.Errorf("procedure %q: %w", code, err)
		}
		if _, reserved := controlMethod(code); reserved {
			if !target.controller {
				return fmt.Errorf("procedure %q is reserved for the control sprite", code)
			}
			if definition.Next != "" || len(definition.wires) != 1 || (wire.active.block != "" && wire.shadow.block != "") {
				return fmt.Errorf("reserved procedure %q must have an empty definition", code)
			}
		}
		proc.name = "procedure" + strconv.Itoa(target.index) + "_" + strconv.Itoa(index)
		proc.target = target
		proc.start = definition.Next
		target.procedures[code] = proc
	}
	for _, id := range blocks.order {
		block := blocks.byID[id]
		code := block.Mutation.ProcCode
		_, reserved := controlMethod(code)
		if block.Opcode == "procedures_prototype" {
			owner := blocks.byID[owners[id]]
			if owner == nil || owner.Opcode != "procedures_definition" || owner.wires["custom_block"].value().block != id {
				return fmt.Errorf("procedure prototype %q is not linked to a definition", id)
			}
		}
		if !reserved {
			continue
		}
		if !target.controller {
			return fmt.Errorf("procedure %q is reserved for the control sprite (block %q)", code, id)
		}
		if block.Opcode == "procedures_call" {
			if target.procedures[code] == nil {
				return fmt.Errorf("reserved procedure call %q requires the imported definition", code)
			}
			if err := validateCall(block, target.procedures[code]); err != nil {
				return fmt.Errorf("reserved procedure call %q: %w", code, err)
			}
		}
	}
	return nil
}

func procedureSignature(prototype *blockData, blocks blockSet) (*procedure, error) {
	mutation := prototype.Mutation
	ids, err := mutationArray[string](mutation.ArgumentIDs)
	if err != nil {
		return nil, fmt.Errorf("invalid argument IDs: %w", err)
	}
	names, err := mutationArray[string](mutation.ArgumentNames)
	if err != nil {
		return nil, fmt.Errorf("invalid argument names: %w", err)
	}
	defaults, err := mutationArray[json.RawMessage](mutation.ArgumentDefaults)
	if err != nil {
		return nil, fmt.Errorf("invalid argument defaults: %w", err)
	}
	kinds := argumentKinds(mutation.ProcCode)
	if len(ids) > 128 {
		return nil, fmt.Errorf("too many arguments: %d (at most 128)", len(ids))
	}
	if len(ids) != len(names) || len(ids) != len(kinds) {
		return nil, fmt.Errorf("inconsistent procedure signature: %d IDs, %d names, %d placeholders", len(ids), len(names), len(kinds))
	}
	warp, err := parseWarp(mutation.Warp)
	if err != nil {
		return nil, err
	}
	proc := &procedure{warp: warp, args: make([]argument, 0, len(ids)), byName: make(map[string]int, len(ids))}
	seenIDs := make(map[string]bool, len(ids))
	for index, id := range ids {
		name := names[index]
		if _, duplicate := proc.byName[name]; duplicate || id == "" || seenIDs[id] {
			return nil, fmt.Errorf("duplicate argument name or missing/duplicate argument ID")
		}
		boolean := kinds[index] == 'b'
		var fallback any = ""
		if boolean {
			fallback = false
		}
		if index < len(defaults) {
			fallback, err = parseScalar(defaults[index])
			if err != nil {
				return nil, fmt.Errorf("invalid default for argument %q: %w", name, err)
			}
		}
		if wire, exists := prototype.wires[id]; exists {
			reporter := blocks.byID[wire.value().block]
			expected := "argument_reporter_string_number"
			if boolean {
				expected = "argument_reporter_boolean"
			}
			if reporter == nil || reporter.Opcode != expected || reporter.Next != "" || len(reporter.wires) != 0 {
				return nil, fmt.Errorf("invalid prototype reporter for argument %q", name)
			}
			label, _, err := field(reporter, "VALUE")
			if err != nil || label != name {
				return nil, fmt.Errorf("prototype reporter does not match argument %q", name)
			}
		}
		seenIDs[id] = true
		proc.byName[name] = index
		proc.args = append(proc.args, argument{id: id, boolean: boolean, fallback: fallback})
	}
	for _, id := range sortedKeys(prototype.wires) {
		if !seenIDs[id] {
			return nil, fmt.Errorf("undeclared prototype input %q", id)
		}
	}
	return proc, nil
}

func mutationArray[Item any](raw json.RawMessage) ([]Item, error) {
	if isNull(raw) {
		return nil, nil
	}
	if raw[0] == '"' {
		var encoded string
		if err := json.Unmarshal(raw, &encoded); err != nil {
			return nil, err
		}
		raw = json.RawMessage(encoded)
	}
	var items []Item
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func argumentKinds(code string) []byte {
	var kinds []byte
	for _, word := range strings.Fields(code) {
		switch word {
		case "%b", "%n", "%s":
			kinds = append(kinds, word[1])
		}
	}
	return kinds
}

func parseWarp(raw json.RawMessage) (bool, error) {
	if isNull(raw) {
		return false, nil
	}
	switch string(raw) {
	case `true`, `"true"`:
		return true, nil
	case `false`, `"false"`:
		return false, nil
	default:
		return false, fmt.Errorf("invalid warp flag")
	}
}

func validateCall(block *blockData, proc *procedure) error {
	if !isNull(block.Mutation.ArgumentIDs) {
		ids, err := mutationArray[string](block.Mutation.ArgumentIDs)
		if err != nil || len(ids) != len(proc.args) {
			return fmt.Errorf("invalid call argument IDs")
		}
		for index, arg := range proc.args {
			if ids[index] != arg.id {
				return fmt.Errorf("call argument %d differs from the definition", index+1)
			}
		}
	}
	for _, key := range sortedKeys(block.wires) {
		if !slices.ContainsFunc(proc.args, func(arg argument) bool { return arg.id == key }) {
			wire := block.wires[key]
			shadow := wire.shadow.literal
			_, reserved := controlMethod(block.Mutation.ProcCode)
			if !reserved && wire.active == (inputValue{}) && wire.shadow.block == "" &&
				(shadow == nil || shadow.kind == 10 && shadow.value == "") {
				continue
			}
			return fmt.Errorf("unknown call input %q", key)
		}
	}
	return nil
}

func (block node) callProcedure() jen.Code {
	code := block.Mutation.ProcCode
	proc := block.target.procedures[code]
	if proc == nil {
		block.fail("missing definition for procedure %q", code)
		return jen.Empty()
	}
	if err := validateCall(block.blockData, proc); err != nil {
		block.fail("%v", err)
		return jen.Empty()
	}
	if method, reserved := controlMethod(code); reserved {
		arguments := make([]jen.Code, 0, len(proc.args))
		for _, arg := range proc.args {
			input := block.input(arg.id)
			if arg.boolean {
				arguments = append(arguments, input.boolean())
			} else {
				arguments = append(arguments, input.value())
			}
		}
		return threadCall(method, arguments...)
	}
	if !proc.needed {
		proc.needed = true
		block.build.procedures = append(block.build.procedures, proc)
	}
	if block.procedure != nil {
		block.procedure.calls = append(block.procedure.calls, proc)
	}
	args := make([]jen.Code, 1, len(proc.args)+1)
	args[0] = jen.Id("thread")
	for index := range proc.args {
		arg := &proc.args[index]
		if input := block.wires[arg.id].value(); input.block == "" && input.literal == nil {
			arg.usesDefault = true
			args = append(args, jen.Id(proc.defaultName(index)))
			continue
		}
		value := block.input(arg.id)
		if arg.boolean {
			args = append(args, value.boolean())
		} else {
			args = append(args, value.value())
		}
	}
	return jen.Id(proc.name).Call(args...)
}

func (build *compiler) emitProcedures() error {
	for index := 0; index < len(build.procedures); index++ {
		proc := build.procedures[index]
		context := &scriptContext{build: build, target: proc.target, procedure: proc}
		proc.body = context.stack(proc.start)
		if context.err != nil {
			return context.err
		}
	}
	markRecursion(build.procedures)
	for _, proc := range build.procedures {
		params := []jen.Code{threadParameter()}
		for index, arg := range proc.args {
			param := jen.Id(argumentName(index))
			if arg.boolean {
				param.Bool()
			} else {
				param.Qual(runtimeImport, "Value")
			}
			params = append(params, param)
			if arg.usesDefault {
				fallback := literal(arg.fallback)
				value := fallback.value()
				if arg.boolean {
					value = fallback.boolean()
				}
				build.file.Var().Id(proc.defaultName(index)).Op("=").Add(value)
			}
		}
		var body []jen.Code
		if proc.recursive {
			body = append(body, threadCall("EnterProcedure"), jen.Defer().Add(threadCall("LeaveProcedure")))
		}
		if proc.warp {
			body = append(body, threadCall("EnterWarp"), jen.Defer().Add(threadCall("LeaveWarp")))
		}
		build.file.Func().Id(proc.name).Params(params...).Block(append(body, proc.body...)...)
	}
	return nil
}

func argumentName(index int) string {
	return "argument" + strconv.Itoa(index)
}

func (proc *procedure) defaultName(index int) string {
	return proc.name + "Default" + strconv.Itoa(index)
}

func markRecursion(procedures []*procedure) {
	type componentNode struct {
		index, low int
		onStack    bool
	}
	state := make(map[*procedure]*componentNode, len(procedures))
	stack := make([]*procedure, 0, len(procedures))
	var visit func(*procedure)
	visit = func(proc *procedure) {
		index := len(state)
		current := &componentNode{index, index, true}
		state[proc] = current
		stack = append(stack, proc)
		for _, called := range proc.calls {
			if calledState := state[called]; calledState == nil {
				visit(called)
				current.low = min(current.low, state[called].low)
			} else if calledState.onStack {
				current.low = min(current.low, calledState.index)
			}
		}
		if current.low != current.index {
			return
		}
		end := len(stack) - 1
		recursive := stack[end] != proc || slices.Contains(proc.calls, proc)
		for {
			member := stack[end]
			state[member].onStack = false
			member.recursive = recursive
			if member == proc {
				stack = stack[:end]
				break
			}
			end--
		}
	}
	for _, proc := range procedures {
		if state[proc] == nil {
			visit(proc)
		}
	}
}
