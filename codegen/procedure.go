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
	code      string
	stub      *stub
	returns   bool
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
		proc.code = code
		proc.name = "procedure" + strconv.Itoa(target.index) + "_" + strconv.Itoa(index)
		proc.target = target
		proc.start = definition.Next
		target.procedures[code] = proc
	}
	for _, id := range blocks.order {
		block := blocks.byID[id]
		if block.Opcode == "procedures_prototype" {
			owner := blocks.byID[owners[id]]
			if owner == nil || owner.Opcode != "procedures_definition" || owner.wires["custom_block"].value().block != id {
				return fmt.Errorf("procedure prototype %q is not linked to a definition", id)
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
	if proc.stub != nil && len(proc.args) != 0 && isNull(block.Mutation.ArgumentIDs) {
		return fmt.Errorf("missing stub argument IDs")
	}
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
			if proc.stub == nil && wire.active == (inputValue{}) && wire.shadow.block == "" &&
				(shadow == nil || shadow.kind == 10 && shadow.value == "") {
				continue
			}
			return fmt.Errorf("unknown call input %q", key)
		}
	}
	return nil
}

// TurboWarp records the output shape on each call, not on its prototype.
func (block node) callProcedure(reporter bool) expression {
	code := block.Mutation.ProcCode
	proc := block.target.procedures[code]
	if proc == nil {
		proc = block.build.stubs[stubCode(code)]
	}
	if proc == nil {
		block.fail("missing definition for procedure %q (for native calls import the build-stub sprite)", code)
		return literal("")
	}
	if err := validateCall(block.blockData, proc); err != nil {
		block.fail("procedure %q: %v", code, err)
		return literal("")
	}
	shape := string(block.Mutation.Return)
	switch shape {
	case "", "null", `"0"`, "0":
		shape = ""
	case `"1"`, "1":
		shape = "1"
	case `"2"`, "2":
		shape = "2"
	default:
		block.fail("invalid TurboWarp return shape %q", shape)
		return literal("")
	}
	if entry := proc.stub; entry != nil {
		if reporter && entry.shape == "" {
			block.fail("%q is a command, not a reporter", code)
			return literal("")
		}
		if shape != "" && shape != entry.shape {
			block.fail("wrong reporter shape for stub %q", code)
			return literal("")
		}
		var call *jen.Statement
		if entry.native != nil {
			keys := make([]string, len(proc.args))
			for index, arg := range proc.args {
				keys[index] = arg.id
			}
			call = block.nativeCallWithKeys(*entry.native, keys)
		} else {
			switch entry.method {
			case "NativeStart", "NativePause", "NativeResume", "NativeStop", "NativeExit":
				block.control = true
			}
			arguments := make([]jen.Code, 0, len(proc.args))
			for _, arg := range proc.args {
				input := block.input(arg.id)
				if arg.boolean {
					arguments = append(arguments, input.boolean())
				} else {
					arguments = append(arguments, input.value())
				}
			}
			call = threadCall(entry.method, arguments...)
		}
		if entry.shape == "2" {
			return boolExpr(call)
		}
		return dynamic(call)
	}
	proc.returns = proc.returns || reporter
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
	call := jen.Id(proc.name).Call(args...)
	if reporter && shape == "2" {
		return boolExpr(call.Dot("Bool").Call())
	}
	return dynamic(call)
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
		body := []jen.Code{threadCall("EnterFrame", jen.Lit(proc.code)), jen.Defer().Add(threadCall("LeaveFrame"))}
		if proc.recursive {
			body = append(body, threadCall("EnterProcedure"), jen.Defer().Add(threadCall("LeaveProcedure")))
		}
		if proc.warp {
			body = append(body, threadCall("EnterWarp"), jen.Defer().Add(threadCall("LeaveWarp")))
		}
		build.file.Comment(fmt.Sprintf("%s: %s, custom block %q", proc.name, proc.target.label(), proc.code))
		function := build.file.Func().Id(proc.name).Params(params...)
		if proc.returns {
			function.Params(jen.Id("result").Qual(runtimeImport, "Value"))
			body = append(body, jen.Id("result").Op("=").Add(runtimeCall("Str", jen.Lit(""))))
		}
		body = append(body, proc.body...)
		if proc.returns && !proc.endsInReturn() {
			body = append(body, jen.Return())
		}
		function.Block(body...)
	}
	return nil
}

func (proc *procedure) endsInReturn() bool {
	for id := proc.start; id != ""; {
		block := proc.target.data.Blocks.byID[id]
		if block.Opcode == "procedures_return" {
			return true
		}
		id = block.Next
	}
	return false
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
