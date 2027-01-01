package codegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

const (
	maxProjectBytes = 32 << 20
	maxAssetBytes   = 32 << 20
	maxAssetsBytes  = 128 << 20
	maxTargets      = 4096
	maxBlocks       = 100000
	maxBlockDepth   = 192
	maxStateValues  = 250000
	maxAssetRefs    = 16000
)

type projectData struct {
	Targets  []targetData
	Monitors []monitorData
}

type monitorData struct {
	ID, Opcode, Mode     string
	X, Y, Width, Height  float64
	Visible              bool
	SliderMin, SliderMax *float64
	IsDiscrete           *bool
}

type targetData struct {
	Name           *string
	IsStage        bool
	Visible        *bool
	Draggable      bool
	X              float64
	Y              float64
	Direction      *float64
	Size           *float64
	Volume         *float64
	RotationStyle  string
	CurrentCostume int
	LayerOrder     int
	Variables      map[string]json.RawMessage
	Lists          map[string]json.RawMessage
	monitors       map[string]monitorData
	Blocks         blockSet
	Costumes       []costumeData
	Sounds         []soundData
}

type assetData struct {
	Name       string
	MD5Ext     string
	AssetID    string
	DataFormat string
}

type costumeData struct {
	assetData
	RotationCenterX  float64
	RotationCenterY  float64
	BitmapResolution *float64
}

type soundData struct {
	assetData
	Rate        int
	SampleCount int
}

type blockData struct {
	Opcode   string
	Next     string
	Parent   string
	TopLevel bool
	Shadow   bool
	Inputs   map[string]json.RawMessage
	Fields   map[string]json.RawMessage
	Mutation mutationData
	wires    map[string]blockInput
}

type mutationData struct {
	ProcCode         string
	Return           json.RawMessage
	ArgumentIDs      json.RawMessage
	ArgumentNames    json.RawMessage
	ArgumentDefaults json.RawMessage
	Warp             json.RawMessage
}

type blockSet struct {
	order []string
	byID  map[string]*blockData
}

func (blocks *blockSet) UnmarshalJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return fmt.Errorf("blocks must be an object")
	}
	blocks.byID = make(map[string]*blockData)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		id, valid := token.(string)
		if !valid || id == "" {
			return fmt.Errorf("invalid block ID")
		}
		if _, found := blocks.byID[id]; found {
			return fmt.Errorf("duplicate block ID %q", id)
		}
		if len(blocks.order) == maxBlocks {
			return fmt.Errorf("too many blocks (limit %d)", maxBlocks)
		}
		var entry json.RawMessage
		if err := decoder.Decode(&entry); err != nil {
			return fmt.Errorf("block %q: %w", id, err)
		}
		block := new(blockData)
		switch entry[0] {
		case '{':
			err = json.Unmarshal(entry, block)
			if err == nil && block.Opcode == "" {
				err = fmt.Errorf("missing opcode")
			}
		case '[':
			block.TopLevel = true
			err = validateCompactRoot(entry)
		default:
			err = fmt.Errorf("expected a block object or top-level reporter array")
		}
		if err != nil {
			return fmt.Errorf("block %q: %w", id, err)
		}
		blocks.byID[id] = block
		blocks.order = append(blocks.order, id)
	}
	_, err = decoder.Token()
	return err
}

func validateCompactRoot(entry json.RawMessage) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(entry, &raw); err != nil || len(raw) != 5 {
		return fmt.Errorf("invalid top-level reporter array")
	}
	var kind int
	var name, id string
	var pos float64
	if json.Unmarshal(raw[0], &kind) != nil || (kind != 12 && kind != 13) ||
		decodeString(raw[1], &name) != nil || decodeString(raw[2], &id) != nil || id == "" ||
		json.Unmarshal(raw[3], &pos) != nil || json.Unmarshal(raw[4], &pos) != nil {
		return fmt.Errorf("invalid top-level variable/list reporter")
	}
	return nil
}

func readProject(source fs.FS) ([]targetData, error) {
	if source == nil {
		return nil, fmt.Errorf("nil Scratch project filesystem")
	}
	data, err := readLimited(source, "project.json", maxProjectBytes)
	if err != nil {
		return nil, err
	}
	var project projectData
	if err := json.Unmarshal(data, &project); err != nil {
		return nil, fmt.Errorf("decode project.json: %w", err)
	}
	if len(project.Targets) == 0 || len(project.Targets) > maxTargets {
		return nil, fmt.Errorf("project must contain 1 to %d targets", maxTargets)
	}
	stageIndex := -1
	blockCount := 0
	assetRefs := 0
	monitors := make(map[string]monitorData)
	for _, monitor := range project.Monitors {
		if monitor.Opcode == "data_listcontents" || monitor.Opcode == "data_variable" {
			monitors[monitor.ID] = monitor
		}
	}
	for index, target := range project.Targets {
		if target.Name == nil {
			return nil, fmt.Errorf("target %d has no name", index)
		}
		project.Targets[index].monitors = monitors
		blockCount += len(target.Blocks.order)
		if blockCount > maxBlocks {
			return nil, fmt.Errorf("project has too many blocks (limit %d)", maxBlocks)
		}
		assetRefs += len(target.Costumes) + len(target.Sounds)
		if assetRefs > maxAssetRefs {
			return nil, fmt.Errorf("project has too many asset references (limit %d)", maxAssetRefs)
		}
		if target.IsStage {
			if stageIndex >= 0 {
				return nil, fmt.Errorf("project has more than one stage")
			}
			stageIndex = index
		}
	}
	if stageIndex < 0 {
		return nil, fmt.Errorf("project has no stage")
	}
	stage := project.Targets[stageIndex]
	copy(project.Targets[1:stageIndex+1], project.Targets[:stageIndex])
	project.Targets[0] = stage
	return project.Targets, nil
}

func readLimited(source fs.FS, name string, limit int64) ([]byte, error) {
	file, err := source.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open %q: %w", name, err)
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat %q: %w", name, err)
	}
	if !stat.Mode().IsRegular() {
		return nil, fmt.Errorf("%q is not a regular file", name)
	}
	if stat.Size() > limit {
		return nil, fmt.Errorf("%q exceeds %d bytes", name, limit)
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", name, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%q exceeds %d bytes", name, limit)
	}
	return data, nil
}

var assetFilename = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}\.[a-zA-Z0-9]{1,12}$`)

type assetSet struct {
	source fs.FS
	data   map[string][]byte
	folded map[string]string
	size   int64
}

func (assets *assetSet) add(asset assetData, sound bool) (string, error) {
	name := asset.MD5Ext
	if name == "" {
		name = asset.AssetID + "." + asset.DataFormat
	}
	if !assetFilename.MatchString(name) || !fs.ValidPath(name) || windowsDeviceName(name) {
		return "", fmt.Errorf("unsafe asset file name %q", name)
	}
	_, ext, _ := strings.Cut(strings.ToLower(name), ".")
	if sound {
		if ext != "wav" && ext != "mp3" {
			return "", fmt.Errorf("unsupported sound file extension %q", ext)
		}
	} else {
		switch ext {
		case "svg", "png", "jpg", "jpeg", "gif", "bmp", "webp":
		default:
			return "", fmt.Errorf("unsupported costume file extension %q", ext)
		}
	}
	if _, exists := assets.data[name]; exists {
		return name, nil
	}
	folded := strings.ToLower(name)
	if previous, exists := assets.folded[folded]; exists {
		return "", fmt.Errorf("asset file names %q and %q collide", previous, name)
	}
	data, err := readLimited(assets.source, name, min(maxAssetBytes, maxAssetsBytes-assets.size))
	if err != nil {
		return "", err
	}
	assets.size += int64(len(data))
	assets.data[name] = data
	assets.folded[folded] = name
	return name, nil
}

func windowsDeviceName(name string) bool {
	stem, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch stem {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	return len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) &&
		stem[3] >= '0' && stem[3] <= '9'
}

func sortedKeys[Value any](data map[string]Value) []string {
	keys := make([]string, 0, len(data))
	for key := range data {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || bytes.Equal(raw, []byte("null"))
}

func decodeString(raw json.RawMessage, result *string) error {
	if isNull(raw) || raw[0] != '"' {
		return fmt.Errorf("expected a string")
	}
	return json.Unmarshal(raw, result)
}
