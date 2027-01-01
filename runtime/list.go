package runtime

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
)

const listItemLimit = 200_000

type List []Value

type ListMonitor struct {
	Name                string
	X, Y, Width, Height float64
	Visible             bool
}

func listIndex(value Value, length int) int {
	if length == 0 {
		return -1
	}
	if value.kind == stringKind {
		switch value.text {
		case "last":
			return length - 1
		case "random", "any":
			return rand.IntN(length)
		}
	}
	index := math.Floor(value.Number())
	if index < 1 || index > float64(length) {
		return -1
	}
	return int(index) - 1
}

func (list *List) Add(item Value) {
	if len(*list) < listItemLimit {
		*list = append(*list, item)
	}
}

func (list *List) Delete(index Value) {
	if index.kind == stringKind && index.text == "all" {
		*list = nil
		return
	}
	if offset := listIndex(index, len(*list)); offset >= 0 {
		*list = slices.Delete(*list, offset, offset+1)
	}
}

func (list *List) Insert(index, item Value) {
	if len(*list) >= listItemLimit {
		return
	}
	if offset := listIndex(index, len(*list)+1); offset >= 0 {
		*list = slices.Insert(*list, offset, item)
	}
}

func (list List) Replace(index, item Value) {
	if offset := listIndex(index, len(list)); offset >= 0 {
		list[offset] = item
	}
}

func (list List) Item(index Value) Value {
	if offset := listIndex(index, len(list)); offset >= 0 {
		return list[offset]
	}
	return Str("")
}

func (list List) Index(item Value) int {
	for offset, candidate := range list {
		if Compare(candidate, item) == 0 {
			return offset + 1
		}
	}
	return 0
}

func (list List) String() string {
	if len(list) == 0 {
		return ""
	}
	texts := make([]string, len(list))
	separator := ""
	for offset, item := range list {
		texts[offset] = item.String()
		if Length(texts[offset]) != 1 {
			separator = " "
		}
	}
	return strings.Join(texts, separator)
}
