package codegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"

	"github.com/dave/jennifer/jen"
)

const runtimeImport = "github.com/chhongzh/goscratch/runtime"

type Options struct {
	SingleEntry bool
	Controls    bool
	StorageID   string
}

type Output struct {
	Source []byte
	Assets map[string][]byte
}

type compiler struct {
	file        *jen.File
	stage       *compileTarget
	natives     map[string]Native
	imports     map[string]string
	procedures  []*procedure
	needsNumber bool
	needsAnd    bool
	needsOr     bool
	entryTarget int
}

type compileTarget struct {
	data       *targetData
	index      int
	controller bool
	vars       slots
	lists      slots
	procedures map[string]*procedure
	scripts    []jen.Code
}

type slots struct {
	byID  map[string]int
	names []jen.Code
	items []jen.Code
}

func Compile(source fs.FS, options Options) (*Output, error) {
	if options.StorageID != "" && !validStorageID.MatchString(options.StorageID) {
		return nil, fmt.Errorf("storage ID must match %s", validStorageID)
	}
	data, err := readProject(source)
	if err != nil {
		return nil, err
	}
	build := &compiler{
		file:    jen.NewFile("main"),
		natives: registeredNatives(),
		imports: map[string]string{runtimeImport: "rt", "math": "math"},
	}
	build.file.ImportAlias(runtimeImport, "rt")
	build.file.ImportAlias("math", "math")
	targets := make([]compileTarget, len(data))
	build.stage = &targets[0]
	controllers, flags := 0, 0
	stateBudget := maxStateValues
	for index := range data {
		target := &targets[index]
		target.data = &data[index]
		target.index = index
		if err := target.prepare(&stateBudget); err != nil {
			return nil, fmt.Errorf("%s: %w", target.label(), err)
		}
		if target.controller {
			controllers++
			if controllers > 1 {
				return nil, fmt.Errorf("project has more than one control sprite")
			}
		}
		for _, id := range target.data.Blocks.order {
			block := target.data.Blocks.byID[id]
			if block.TopLevel && !block.Shadow && block.Opcode == "event_whenflagclicked" {
				flags++
			}
		}
	}
	if options.SingleEntry && flags != 1 {
		return nil, fmt.Errorf("single entry requires exactly one green flag script (found %d)", flags)
	}
	for index := range targets {
		if err := build.emitScripts(&targets[index], options.SingleEntry); err != nil {
			return nil, err
		}
	}
	if err := build.emitProcedures(); err != nil {
		return nil, err
	}
	build.emitNumericHelpers()
	assets := assetSet{source: source, data: make(map[string][]byte), folded: make(map[string]string)}
	definitions := make([]jen.Code, 0, len(targets))
	for index := range targets {
		definition, err := targets[index].initializer(&assets)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", targets[index].label(), err)
		}
		definitions = append(definitions, definition)
	}
	project := jen.Dict{
		jen.Id("Controls"):  jen.Lit(options.Controls),
		jen.Id("StorageID"): jen.Lit(options.StorageID),
		jen.Id("Targets"):   jen.Index().Op("*").Qual(runtimeImport, "Target").Values(definitions...),
	}
	if options.SingleEntry {
		project[jen.Id("Entry")] = jen.Id("entrypoint")
		project[jen.Id("EntryTarget")] = jen.Lit(build.entryTarget)
	}
	build.file.Func().Id("newProject").Params().Op("*").Qual(runtimeImport, "Project").Block(
		jen.Return(jen.Op("&").Qual(runtimeImport, "Project").Values(project)),
	)
	var rendered bytes.Buffer
	if err := build.file.Render(&rendered); err != nil {
		return nil, fmt.Errorf("render generated Go: %w", err)
	}
	return &Output{Source: rendered.Bytes(), Assets: assets.data}, nil
}

func (target *compileTarget) label() string {
	if *target.data.Name == "" {
		return fmt.Sprintf("target %d", target.index)
	}
	return fmt.Sprintf("target %q", *target.data.Name)
}

func (target *compileTarget) prepare(stateBudget *int) error {
	var err error
	target.controller, err = controllerID(target.data.Variables)
	if err != nil {
		return err
	}
	if target.controller && target.data.IsStage {
		return fmt.Errorf("stage cannot be a control sprite")
	}
	target.vars, err = initialSlots(target.data.Variables, false, stateBudget)
	if err != nil {
		return err
	}
	target.lists, err = initialSlots(target.data.Lists, true, stateBudget)
	if err != nil {
		return err
	}
	owners, err := target.data.Blocks.validate()
	if err != nil {
		return err
	}
	return target.collectProcedures(owners)
}

func initialSlots(values map[string]json.RawMessage, lists bool, stateBudget *int) (slots, error) {
	if len(values) > *stateBudget {
		return slots{}, fmt.Errorf("project exceeds %d initial variables, lists and items", maxStateValues)
	}
	*stateBudget -= len(values)
	result := slots{byID: make(map[string]int, len(values))}
	for _, id := range sortedKeys(values) {
		var tuple []json.RawMessage
		if err := json.Unmarshal(values[id], &tuple); err != nil || id == "" || len(tuple) < 2 || len(tuple) > 3 {
			return slots{}, fmt.Errorf("invalid variable/list tuple for %q", id)
		}
		var name string
		if err := decodeString(tuple[0], &name); err != nil {
			return slots{}, fmt.Errorf("invalid variable/list name for %q", id)
		}
		result.byID[id] = len(result.items)
		result.names = append(result.names, jen.Lit(name))
		if lists {
			list, err := initialList(tuple[1], stateBudget)
			if err != nil {
				return slots{}, fmt.Errorf("initial list %q: %w", name, err)
			}
			result.items = append(result.items, jen.Values(list...))
		} else {
			value, err := parseScalar(tuple[1])
			if err != nil {
				return slots{}, fmt.Errorf("invalid variable %q: %w", name, err)
			}
			result.items = append(result.items, literal(value).value())
		}
	}
	return result, nil
}

func initialList(raw json.RawMessage, stateBudget *int) ([]jen.Code, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('[') {
		return nil, fmt.Errorf("expected an array")
	}
	var items []jen.Code
	for decoder.More() {
		if *stateBudget == 0 {
			return nil, fmt.Errorf("project exceeds %d initial variables, lists and items", maxStateValues)
		}
		*stateBudget--
		var item json.RawMessage
		if err := decoder.Decode(&item); err != nil {
			return nil, err
		}
		value, err := parseScalar(item)
		if err != nil {
			return nil, err
		}
		items = append(items, literal(value).value())
	}
	return items, nil
}

func (target *compileTarget) initializer(assets *assetSet) (jen.Code, error) {
	data := target.data
	costumes := make([]jen.Code, 0, len(data.Costumes))
	for _, costume := range data.Costumes {
		file, err := assets.add(costume.assetData, false)
		if err != nil {
			return nil, fmt.Errorf("costume %q: %w", costume.Name, err)
		}
		costumes = append(costumes, jen.Values(jen.Dict{
			jen.Id("Name"):       jen.Lit(costume.Name),
			jen.Id("File"):       jen.Lit(file),
			jen.Id("CenterX"):    jen.Lit(costume.RotationCenterX),
			jen.Id("CenterY"):    jen.Lit(costume.RotationCenterY),
			jen.Id("Resolution"): jen.Lit(defaultNumber(costume.BitmapResolution, 1)),
		}))
	}
	sounds := make([]jen.Code, 0, len(data.Sounds))
	for _, sound := range data.Sounds {
		file, err := assets.add(sound.assetData, true)
		if err != nil {
			return nil, fmt.Errorf("sound %q: %w", sound.Name, err)
		}
		sounds = append(sounds, jen.Values(jen.Dict{
			jen.Id("Name"):        jen.Lit(sound.Name),
			jen.Id("File"):        jen.Lit(file),
			jen.Id("Rate"):        jen.Lit(sound.Rate),
			jen.Id("SampleCount"): jen.Lit(sound.SampleCount),
		}))
	}
	rotationStyle := data.RotationStyle
	if rotationStyle == "" {
		rotationStyle = "all around"
	}
	variables := make([]jen.Code, len(target.vars.items))
	for id, slot := range target.vars.byID {
		monitor := data.monitors[id]
		if monitor.Opcode != "data_variable" {
			variables[slot] = jen.Values()
			continue
		}
		fields := jen.Dict{
			jen.Id("Visible"): jen.Lit(monitor.Visible),
			jen.Id("Mode"):    jen.Lit(monitor.Mode),
			jen.Id("X"):       jen.Lit(monitor.X),
			jen.Id("Y"):       jen.Lit(monitor.Y),
		}
		if monitor.Mode == "slider" {
			fields[jen.Id("Min")] = jen.Lit(defaultNumber(monitor.SliderMin, 0))
			fields[jen.Id("Max")] = jen.Lit(defaultNumber(monitor.SliderMax, 100))
			fields[jen.Id("Discrete")] = jen.Lit(monitor.IsDiscrete == nil || *monitor.IsDiscrete)
		}
		variables[slot] = jen.Values(fields)
	}
	monitors := make([]jen.Code, len(target.lists.items))
	for id, slot := range target.lists.byID {
		monitor := data.monitors[id]
		monitors[slot] = jen.Values(jen.Dict{
			jen.Id("Name"):    target.lists.names[slot],
			jen.Id("Visible"): jen.Lit(monitor.Visible),
			jen.Id("X"):       jen.Lit(monitor.X),
			jen.Id("Y"):       jen.Lit(monitor.Y),
			jen.Id("Width"):   jen.Lit(monitor.Width),
			jen.Id("Height"):  jen.Lit(monitor.Height),
		})
	}
	fields := jen.Dict{
		jen.Id("Name"):          jen.Lit(*data.Name),
		jen.Id("IsStage"):       jen.Lit(data.IsStage),
		jen.Id("Controller"):    jen.Lit(target.controller),
		jen.Id("Visible"):       jen.Lit(data.Visible == nil || *data.Visible),
		jen.Id("Draggable"):     jen.Lit(data.Draggable),
		jen.Id("X"):             jen.Lit(data.X),
		jen.Id("Y"):             jen.Lit(data.Y),
		jen.Id("Direction"):     jen.Lit(defaultNumber(data.Direction, 90)),
		jen.Id("Size"):          jen.Lit(defaultNumber(data.Size, 100)),
		jen.Id("Volume"):        jen.Lit(defaultNumber(data.Volume, 100)),
		jen.Id("RotationStyle"): jen.Lit(rotationStyle),
		jen.Id("Costume"):       jen.Lit(data.CurrentCostume),
		jen.Id("Layer"):         jen.Lit(data.LayerOrder),
		jen.Id("Costumes"):      jen.Index().Qual(runtimeImport, "Costume").Values(costumes...),
		jen.Id("Sounds"):        jen.Index().Qual(runtimeImport, "Sound").Values(sounds...),
		jen.Id("VarNames"):      jen.Index().String().Values(target.vars.names...),
		jen.Id("Vars"):          jen.Index().Qual(runtimeImport, "Value").Values(target.vars.items...),
		jen.Id("VarMonitors"):   jen.Index().Qual(runtimeImport, "VariableMonitor").Values(variables...),
		jen.Id("Lists"):         jen.Index().Qual(runtimeImport, "List").Values(target.lists.items...),
		jen.Id("ListMonitors"):  jen.Index().Qual(runtimeImport, "ListMonitor").Values(monitors...),
		jen.Id("Scripts"):       jen.Index().Qual(runtimeImport, "Script").Values(target.scripts...),
	}
	if target.controller {
		if slot, exists := target.vars.byID[resultID]; exists {
			fields[jen.Id("ResultSlot")] = jen.Lit(slot + 1)
		}
		if slot, exists := target.vars.byID[statusID]; exists {
			fields[jen.Id("StatusSlot")] = jen.Lit(slot + 1)
		}
	}
	return jen.Values(fields), nil
}

func defaultNumber(number *float64, fallback float64) float64 {
	if number == nil {
		return fallback
	}
	return *number
}
