package codegen

import (
	"fmt"
	"go/token"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
)

type Native struct {
	Opcode   string
	Import   string
	Func     string
	Inputs   []string
	Reporter bool
}

var nativeImport = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.~-]*(/[a-zA-Z0-9_][a-zA-Z0-9_.~-]*)*$`)

var nativeRegistry = struct {
	sync.RWMutex
	entries map[string]Native
}{entries: make(map[string]Native)}

func Register(native Native) {
	if native.Opcode == "" || !nativeImport.MatchString(native.Import) || strings.HasSuffix(native.Import, ".") ||
		!token.IsIdentifier(native.Func) || !token.IsExported(native.Func) {
		panic(fmt.Sprintf("invalid native registration for %q", native.Opcode))
	}
	inputs := make(map[string]bool, len(native.Inputs))
	for _, input := range native.Inputs {
		if input == "" || inputs[input] {
			panic(fmt.Sprintf("invalid native input %q for %q", input, native.Opcode))
		}
		inputs[input] = true
	}
	native.Inputs = slices.Clone(native.Inputs)
	nativeRegistry.Lock()
	defer nativeRegistry.Unlock()
	if _, exists := nativeRegistry.entries[native.Opcode]; exists {
		panic(fmt.Sprintf("native opcode %q already registered", native.Opcode))
	}
	nativeRegistry.entries[native.Opcode] = native
}

func registeredNatives() map[string]Native {
	nativeRegistry.RLock()
	defer nativeRegistry.RUnlock()
	return maps.Clone(nativeRegistry.entries)
}
