package codegen

import (
	"archive/zip"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const controllerMarker = "goscratch-controller-v1"
const resultID = "goscratch-result-v1"
const statusID = "goscratch-status-v1"

// Projects saved with the first sprite keep its private IDs and procedure names.
const legacyPrefix = "scratch-go"

const compiledStub = "goscratch is compiled"
const legacyCompiledStub = "goscratch GetIsCompiled"

var validStorageID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)

type stub struct {
	code, method string
	params       []string
	shape        string
	native       *Native
}

var controls = []stub{
	{code: "goscratch start", method: "NativeStart"},
	{code: "goscratch pause", method: "NativePause"},
	{code: "goscratch resume", method: "NativeResume"},
	{code: "goscratch stop", method: "NativeStop"},
	{code: "goscratch exit", method: "NativeExit"},
	{code: "goscratch platform", method: "NativePlatform", shape: "1"},
	{code: "goscratch title %s", method: "NativeTitle", params: []string{"title"}},
	{code: "goscratch window %s %s", method: "NativeWindow", params: []string{"width", "height"}},
	{code: "goscratch fullscreen %b", method: "NativeFullscreen", params: []string{"enabled"}},
	{code: "goscratch save %s", method: "NativeSave", params: []string{"text"}},
	{code: "goscratch load", method: "NativeLoad", shape: "1"},
	{code: compiledStub, method: "IsCompiled", shape: "2"},
}

func (entry stub) argumentID(position int) string {
	return "sg-arg-" + entry.method + "-" + entry.params[position]
}

func (entry stub) comment() string {
	var detail string
	if entry.native != nil {
		detail = entry.native.Description
		if detail == "" {
			detail = entry.native.Plugin + " 插件：" + entry.native.Func
		}
	} else {
		detail = map[string]string{
			"NativeStart":      "重新触发绿旗。不要放在绿旗事件下，否则会反复重启。",
			"NativePause":      "暂停普通脚本。请另设一个按键或按钮用于继续。",
			"NativeResume":     "继续运行已暂停的脚本。",
			"NativeStop":       "停止脚本并清除克隆，保留窗口。",
			"NativeExit":       "关闭播放器，结束程序。",
			"NativePlatform":   "返回运行平台，例如 windows/amd64 或 js/wasm。",
			"NativeTitle":      "设置桌面窗口标题，不改变舞台名。",
			"NativeWindow":     "设置桌面窗口尺寸（像素），舞台坐标不变。",
			"NativeFullscreen": "传入真进入全屏，假退出全屏。",
			"NativeSave":       "覆盖项目存档，最多 64 KiB 文本。需在配置中开启 storage。",
			"NativeLoad":       "读取项目存档，无存档时返回空文本。请检查 goscratch status。",
			"IsCompiled":       "区分运行环境：默认在 TurboWarp 中返回假，在编译后的程序里返回真。",
		}[entry.method]
	}
	kind := map[string]string{"": "命令", "1": "圆形报告块", "2": "布尔报告块"}[entry.shape]
	text := kind + " · " + entry.code + "\n" + detail
	if len(entry.params) != 0 {
		text += "\n参数：" + strings.Join(entry.params, "、")
	}
	return text + "\n复制右侧调用块到其他角色即可。定义体仅供编辑器模拟，编译时由 Go 实现替换。"
}

func stubGroups(entries []Native) (map[string][]stub, error) {
	groups := map[string][]stub{"goscratch": controls}
	seen := make(map[string]bool)
	for _, native := range entries {
		if err := native.validate(); err != nil {
			return nil, err
		}
		if native.Plugin == "" {
			continue
		}
		if seen[native.Procedure] {
			return nil, fmt.Errorf("duplicate native procedure %q", native.Procedure)
		}
		seen[native.Procedure] = true
		entry := stub{code: native.Procedure, method: native.Plugin + "-" + native.Opcode, params: native.Inputs, native: &native}
		if native.Boolean {
			entry.shape = "2"
		} else if native.Reporter {
			entry.shape = "1"
		}
		groups[native.Plugin] = append(groups[native.Plugin], entry)
	}
	return groups, nil
}

func markerID(plugin string) string {
	if plugin == "goscratch" {
		return controllerMarker
	}
	return "goscratch-plugin-" + plugin + "-v1"
}

func hasMarker(variables map[string]json.RawMessage, plugin string) (bool, error) {
	id := markerID(plugin)
	encoded, found := variables[id]
	if !found && plugin == "goscratch" {
		id = legacyPrefix + "-controller-v1"
		encoded, found = variables[id]
	}
	if !found {
		return false, nil
	}
	var marker []string
	if json.Unmarshal(encoded, &marker) != nil || len(marker) != 2 || marker[1] != id {
		return false, fmt.Errorf("invalid %s marker: reimport the stub sprite", plugin)
	}
	return true, nil
}

func stubCode(code string) string {
	if name, legacy := strings.CutPrefix(code, legacyPrefix+" "); legacy {
		code = "goscratch " + name
	}
	if code == legacyCompiledStub {
		return compiledStub
	}
	return code
}

func (target *compileTarget) hostSlot(id string) (int, bool) {
	if slot, ok := target.vars.byID[id]; ok {
		return slot, true
	}
	slot, ok := target.vars.byID[legacyPrefix+strings.TrimPrefix(id, "goscratch")]
	return slot, ok
}

// Only a marked sprite can export a definition. Its body is an editor mock:
// goscratch validates the signature but never schedules or translates that body.
func (build *compiler) bindStubs(targets []compileTarget) error {
	var entries []Native
	for _, opcode := range sortedKeys(build.natives) {
		entries = append(entries, build.natives[opcode])
	}
	groups, err := stubGroups(entries)
	if err != nil {
		return err
	}
	build.stubs = make(map[string]*procedure)
	for _, plugin := range sortedKeys(groups) {
		seen := false
		for index := range targets {
			target := &targets[index]
			marked, err := hasMarker(target.data.Variables, plugin)
			if err != nil {
				return fmt.Errorf("%s: %w", target.label(), err)
			}
			if !marked {
				continue
			}
			if seen || target.data.IsStage {
				return fmt.Errorf("%s: invalid or duplicate stub sprite for %q", target.label(), plugin)
			}
			seen = true
			if plugin == "goscratch" {
				target.controller = true
			}
			for _, entry := range groups[plugin] {
				proc := target.procedures[entry.code]
				if proc == nil && plugin == "goscratch" {
					proc = target.procedures[legacyPrefix+strings.TrimPrefix(entry.code, "goscratch")]
					if proc == nil && entry.code == compiledStub {
						proc = target.procedures[legacyCompiledStub]
						if proc == nil {
							proc = target.procedures[legacyPrefix+strings.TrimPrefix(legacyCompiledStub, "goscratch")]
						}
					}
				}
				if proc == nil {
					continue
				}
				for position, param := range proc.args {
					if param.id != entry.argumentID(position) {
						return fmt.Errorf("%s: invalid stub argument ID for %q", target.label(), entry.code)
					}
				}
				proc.stub = &entry
				build.stubs[entry.code] = proc
			}
		}
	}
	return nil
}

// WriteStub combines the host and configured plugins into a single importable
// sprite. Scratch may rewrite block IDs, but keeps variable and parameter IDs.
func WriteStub(destination io.Writer, entries ...Native) error {
	groups, err := stubGroups(entries)
	if err != nil {
		return err
	}
	variables := map[string][]string{resultID: {"goscratch result", ""}, statusID: {"goscratch status", ""}}
	var definitions []stub
	for _, plugin := range sortedKeys(groups) {
		marker := markerID(plugin)
		variables[marker] = []string{plugin + " stub ID", marker}
		definitions = append(definitions, groups[plugin]...)
	}
	blocks := make(map[string]any, 3*len(definitions))
	comments := make(map[string]any, len(definitions))
	for index, control := range definitions {
		definition := "sg-def-" + control.method
		prototype := "sg-proto-" + control.method
		inputs := make(map[string]any)
		callInputs := make(map[string]any)
		ids := make([]string, len(control.params))
		defaults := make([]any, len(control.params))
		kinds := argumentKinds(control.code)
		for position, name := range control.params {
			id := control.argumentID(position)
			ids[position] = id
			inputs[id] = []any{1, id + "-label"}
			opcode := "argument_reporter_string_number"
			defaults[position] = ""
			if kinds[position] == 'b' {
				opcode = "argument_reporter_boolean"
				defaults[position] = false
			} else {
				callInputs[id] = []any{1, []any{10, ""}}
			}
			blocks[id+"-label"] = map[string]any{
				"opcode": opcode, "topLevel": false, "shadow": true, "parent": prototype,
				"next": nil, "inputs": struct{}{}, "fields": map[string]any{"VALUE": []any{name, nil}},
			}
		}
		argIDs, _ := json.Marshal(ids)
		argNames, _ := json.Marshal(append([]string{}, control.params...))
		argDefaults, _ := json.Marshal(defaults)
		var next any
		if control.shape != "" {
			next = "sg-return-" + control.method
			value := []any{1, []any{10, ""}}
			if control.shape == "2" {
				condition := "sg-false-" + control.method
				blocks[condition] = map[string]any{"opcode": "operator_equals", "next": nil, "parent": next, "topLevel": false, "shadow": false, "fields": struct{}{},
					"inputs": map[string]any{"OPERAND1": []any{1, []any{10, "0"}}, "OPERAND2": []any{1, []any{10, "1"}}}}
				value = []any{3, condition, []any{10, ""}}
			}
			blocks[next.(string)] = map[string]any{"opcode": "procedures_return", "parent": definition, "next": nil, "shadow": false, "topLevel": false, "fields": struct{}{}, "inputs": map[string]any{"VALUE": value}}
		}
		posX, posY := 48+index/5*840, 48+index%5*188
		callMutation := map[string]any{"tagName": "mutation", "children": []any{}, "proccode": control.code, "argumentids": string(argIDs), "warp": "false"}
		if control.shape != "" {
			callMutation["return"] = control.shape
		}
		blocks["sg-call-"+control.method] = map[string]any{"opcode": "procedures_call", "topLevel": true, "shadow": false, "parent": nil, "next": nil, "fields": struct{}{}, "inputs": callInputs, "mutation": callMutation, "x": posX + 420, "y": posY}
		comment := "sg-comment-" + control.method
		comments[comment] = map[string]any{"blockId": definition, "x": posX + 300, "y": posY, "width": 340, "height": 164, "minimized": true, "text": control.comment()}
		blocks[definition] = map[string]any{
			"comment": comment,
			"opcode":  "procedures_definition", "topLevel": true, "shadow": false,
			"parent": nil, "next": next, "x": posX, "y": posY,
			"fields": struct{}{}, "inputs": map[string]any{"custom_block": []any{1, prototype}},
		}
		blocks[prototype] = map[string]any{
			"opcode": "procedures_prototype", "topLevel": false, "shadow": true,
			"parent": definition, "next": nil, "fields": struct{}{}, "inputs": inputs,
			"mutation": map[string]any{
				"tagName": "mutation", "children": []any{}, "proccode": control.code,
				"argumentids": string(argIDs), "argumentnames": string(argNames), "argumentdefaults": string(argDefaults), "warp": "false",
			},
		}
	}
	const blank = `<svg xmlns="http://www.w3.org/2000/svg" width="2" height="2" viewBox="0 0 2 2"><rect width="2" height="2" fill="none"/></svg>`
	asset := fmt.Sprintf("%x", md5.Sum([]byte(blank)))
	sprite := map[string]any{
		"isStage": false, "name": "goscratch Controls", "blocks": blocks,
		"variables": variables,
		"lists":     struct{}{}, "broadcasts": struct{}{}, "comments": comments,
		"costumes": []any{map[string]any{
			"name": "blank", "assetId": asset, "dataFormat": "svg", "md5ext": asset + ".svg",
			"bitmapResolution": 1, "rotationCenterX": 1, "rotationCenterY": 1,
		}},
		"currentCostume": 0, "sounds": []any{}, "volume": 100, "layerOrder": 1,
		"x": 0, "y": 0, "size": 100, "direction": 90, "rotationStyle": "don't rotate",
		"visible": true, "draggable": false,
	}
	archive := zip.NewWriter(destination)
	manifest, err := archive.Create("sprite.json")
	if err != nil {
		return err
	}
	if err := json.NewEncoder(manifest).Encode(sprite); err != nil {
		return err
	}
	costume, err := archive.Create(asset + ".svg")
	if err != nil {
		return err
	}
	if _, err := io.WriteString(costume, blank); err != nil {
		return err
	}
	return archive.Close()
}
