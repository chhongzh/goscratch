package codegen

import (
	"encoding/json"
	"fmt"
)

type blockInput struct {
	active inputValue
	shadow inputValue
}

func (input blockInput) value() inputValue {
	if input.active.block == "" && input.active.literal == nil {
		return input.shadow
	}
	return input.active
}

type inputValue struct {
	block   string
	literal *primitive
}

type primitive struct {
	kind  int
	value any
	id    string
}

func parseInput(raw json.RawMessage) (blockInput, error) {
	var tuple []json.RawMessage
	if err := json.Unmarshal(raw, &tuple); err != nil || len(tuple) < 2 || len(tuple) > 3 {
		return blockInput{}, fmt.Errorf("invalid input tuple")
	}
	var mode int
	if err := json.Unmarshal(tuple[0], &mode); err != nil || mode < 1 || mode > 3 || (mode == 3) != (len(tuple) == 3) {
		return blockInput{}, fmt.Errorf("invalid input tuple mode")
	}
	primary, err := parseInputValue(tuple[1])
	if err != nil {
		return blockInput{}, err
	}
	switch mode {
	case 1:
		return blockInput{shadow: primary}, nil
	case 2:
		return blockInput{active: primary}, nil
	default:
		shadow, err := parseInputValue(tuple[2])
		return blockInput{active: primary, shadow: shadow}, err
	}
}

func parseInputValue(raw json.RawMessage) (inputValue, error) {
	if isNull(raw) {
		return inputValue{}, nil
	}
	if raw[0] == '"' {
		var id string
		if err := decodeString(raw, &id); err != nil || id == "" {
			return inputValue{}, fmt.Errorf("invalid input block ID")
		}
		return inputValue{block: id}, nil
	}
	var tuple []json.RawMessage
	if err := json.Unmarshal(raw, &tuple); err != nil || len(tuple) < 2 || len(tuple) > 3 {
		return inputValue{}, fmt.Errorf("invalid input primitive")
	}
	item := new(primitive)
	if err := json.Unmarshal(tuple[0], &item.kind); err != nil || item.kind < 4 || item.kind > 13 ||
		(item.kind >= 11) != (len(tuple) == 3) {
		return inputValue{}, fmt.Errorf("invalid input primitive kind")
	}
	value, err := parseScalar(tuple[1])
	if err != nil {
		return inputValue{}, err
	}
	item.value = value
	if item.kind == 9 || item.kind >= 11 {
		if _, valid := value.(string); !valid {
			return inputValue{}, fmt.Errorf("primitive kind %d requires text", item.kind)
		}
	}
	if item.kind >= 11 {
		if !isNull(tuple[2]) {
			if err := decodeString(tuple[2], &item.id); err != nil {
				return inputValue{}, fmt.Errorf("invalid primitive reference ID")
			}
		}
		if item.kind >= 12 && item.id == "" {
			return inputValue{}, fmt.Errorf("missing variable/list ID")
		}
	}
	return inputValue{literal: item}, nil
}

func parseScalar(raw json.RawMessage) (any, error) {
	if isNull(raw) {
		return "", nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	switch value.(type) {
	case string, float64, bool:
		return value, nil
	default:
		return nil, fmt.Errorf("expected text, number or boolean")
	}
}

type blockEdge struct {
	id     string
	nested bool
}

func (blocks blockSet) validate() (map[string]string, error) {
	owners := make(map[string]string, len(blocks.order))
	edges := make(map[string][]blockEdge, len(blocks.order))
	link := func(owner, id string, nested bool) error {
		if id == "" {
			return nil
		}
		child := blocks.byID[id]
		if child == nil {
			return fmt.Errorf("block %q references missing block %q", owner, id)
		}
		if previous, exists := owners[id]; exists {
			return fmt.Errorf("block %q is referenced more than once (by %q and %q)", id, previous, owner)
		}
		if child.TopLevel || (child.Parent != "" && child.Parent != owner) {
			return fmt.Errorf("block %q has inconsistent parent %q (referenced by %q)", id, child.Parent, owner)
		}
		owners[id] = owner
		edges[owner] = append(edges[owner], blockEdge{id, nested})
		return nil
	}
	for _, id := range blocks.order {
		block := blocks.byID[id]
		if len(block.Inputs) > 256 || len(block.Fields) > 256 {
			return nil, fmt.Errorf("block %q exceeds the input/field limit", id)
		}
		if err := link(id, block.Next, false); err != nil {
			return nil, err
		}
		if len(block.Inputs) != 0 {
			block.wires = make(map[string]blockInput, len(block.Inputs))
		}
		for _, name := range sortedKeys(block.Inputs) {
			input, err := parseInput(block.Inputs[name])
			if err != nil {
				return nil, fmt.Errorf("block %q input %q: %w", id, name, err)
			}
			block.wires[name] = input
			if err := link(id, input.active.block, true); err != nil {
				return nil, err
			}
			if err := link(id, input.shadow.block, true); err != nil {
				return nil, err
			}
		}
	}
	type graphNode struct {
		id    string
		depth uint16
	}
	queue := make([]graphNode, 0, len(blocks.order))
	for _, id := range blocks.order {
		if owners[id] == "" {
			if blocks.byID[id].Parent != "" {
				return nil, fmt.Errorf("block %q has a parent but is not linked from it", id)
			}
			queue = append(queue, graphNode{id: id})
		}
	}
	for index := 0; index < len(queue); index++ {
		parent := queue[index]
		for _, edge := range edges[parent.id] {
			depth := parent.depth
			if edge.nested {
				depth++
			}
			if depth > maxBlockDepth {
				return nil, fmt.Errorf("block %q exceeds nesting limit %d", edge.id, maxBlockDepth)
			}
			queue = append(queue, graphNode{edge.id, depth})
		}
	}
	if len(queue) != len(blocks.order) {
		return nil, fmt.Errorf("block graph contains a cycle")
	}
	return owners, nil
}

func field(block *blockData, key string) (text string, id string, err error) {
	var tuple []json.RawMessage
	if err := json.Unmarshal(block.Fields[key], &tuple); err != nil || len(tuple) < 1 || len(tuple) > 2 {
		return "", "", fmt.Errorf("missing or invalid %s field", key)
	}
	if err := decodeString(tuple[0], &text); err != nil {
		return "", "", fmt.Errorf("invalid %s field value", key)
	}
	if len(tuple) == 2 && !isNull(tuple[1]) {
		if err := decodeString(tuple[1], &id); err != nil {
			return "", "", fmt.Errorf("invalid %s field ID", key)
		}
	}
	return text, id, nil
}
