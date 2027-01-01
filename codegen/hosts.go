package codegen

import (
	"archive/zip"
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const controllerMarker = "scratch-go-controller-v1"
const resultID = "scratch-go-result-v1"
const statusID = "scratch-go-status-v1"

var validStorageID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)

var controls = [...]struct {
	code, method string
	params       []string
}{
	{"goscratch start", "NativeStart", nil},
	{"goscratch pause", "NativePause", nil},
	{"goscratch resume", "NativeResume", nil},
	{"goscratch stop", "NativeStop", nil},
	{"goscratch exit", "NativeExit", nil},
	{"goscratch platform", "NativePlatform", nil},
	{"goscratch title %s", "NativeTitle", []string{"title"}},
	{"goscratch window %s %s", "NativeWindow", []string{"width", "height"}},
	{"goscratch fullscreen %b", "NativeFullscreen", []string{"enabled"}},
	{"goscratch save %s", "NativeSave", []string{"text"}},
	{"goscratch load", "NativeLoad", nil},
}

func controllerID(variables map[string]json.RawMessage) (bool, error) {
	encoded, found := variables[controllerMarker]
	if !found {
		return false, nil
	}
	var marker []string
	if json.Unmarshal(encoded, &marker) != nil || len(marker) != 2 || marker[1] != controllerMarker {
		return false, errors.New("invalid goscratch controller marker: reimport the control sprite")
	}
	return true, nil
}

func controlMethod(proccode string) (string, bool) {
	if name, legacy := strings.CutPrefix(proccode, "scratch-go "); legacy {
		proccode = "goscratch " + name
	}
	for _, control := range controls {
		if control.code == proccode {
			return control.method, true
		}
	}
	return "", false
}

func WriteStub(destination io.Writer) error {
	blocks := make(map[string]any, 2*len(controls))
	for index, control := range controls {
		definition := "sg-def-" + control.method
		prototype := "sg-proto-" + control.method
		inputs := make(map[string]any)
		ids := make([]string, len(control.params))
		defaults := make([]any, len(control.params))
		kinds := argumentKinds(control.code)
		for position, name := range control.params {
			id := "sg-arg-" + control.method + "-" + name
			ids[position] = id
			inputs[id] = []any{1, id + "-label"}
			opcode := "argument_reporter_string_number"
			defaults[position] = ""
			if kinds[position] == 'b' {
				opcode = "argument_reporter_boolean"
				defaults[position] = false
			}
			blocks[id+"-label"] = map[string]any{
				"opcode": opcode, "topLevel": false, "shadow": true, "parent": prototype,
				"next": nil, "inputs": struct{}{}, "fields": map[string]any{"VALUE": []any{name, nil}},
			}
		}
		argIDs, _ := json.Marshal(ids)
		argNames, _ := json.Marshal(append([]string{}, control.params...))
		argDefaults, _ := json.Marshal(defaults)
		blocks[definition] = map[string]any{
			"opcode": "procedures_definition", "topLevel": true, "shadow": false,
			"parent": nil, "next": nil, "x": 48 + index/5*420, "y": 48 + index%5*144,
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
		"variables": map[string][]string{
			controllerMarker: {"goscratch controller ID", controllerMarker},
			resultID:         {"goscratch result", ""},
			statusID:         {"goscratch status", ""},
		},
		"lists": struct{}{}, "broadcasts": struct{}{}, "comments": struct{}{},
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
