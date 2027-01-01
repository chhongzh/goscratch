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

// Native maps an opcode to a Go function. A Plugin and Procedure also expose
// the function as a copyable TurboWarp stub. Functions receive context.Context,
// *runtime.Thread and the input values. The last return value is always error.
type Native struct {
	Opcode      string
	Import      string
	Func        string
	Inputs      []string
	Reporter    bool
	Boolean     bool
	Plugin      string
	Procedure   string
	Description string
}

var nativeImport = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.~-]*(/[a-zA-Z0-9_][a-zA-Z0-9_.~-]*)*$`)

var nativeRegistry = struct {
	sync.RWMutex
	entries map[string]Native
}{entries: make(map[string]Native)}

func (native Native) validate() error {
	if native.Opcode == "" || !nativeImport.MatchString(native.Import) || strings.HasSuffix(native.Import, ".") ||
		!token.IsIdentifier(native.Func) || !token.IsExported(native.Func) {
		return fmt.Errorf("invalid native registration for %q", native.Opcode)
	}
	if native.Boolean && native.Reporter || len(native.Inputs) > 128 {
		return fmt.Errorf("invalid native signature for %q", native.Opcode)
	}
	if native.Plugin != "" || native.Procedure != "" {
		if native.Plugin == "goscratch" || !validStorageID.MatchString(native.Plugin) || !validStorageID.MatchString(strings.ToLower(native.Opcode)) ||
			!strings.HasPrefix(native.Procedure, native.Plugin+" ") || len(argumentKinds(native.Procedure)) != len(native.Inputs) {
			return fmt.Errorf("invalid named stub for %q: use a plugin-prefixed procedure with one placeholder per input", native.Opcode)
		}
	}
	inputs := make(map[string]bool, len(native.Inputs))
	for _, input := range native.Inputs {
		if input == "" || inputs[input] {
			return fmt.Errorf("invalid native input %q for %q", input, native.Opcode)
		}
		inputs[input] = true
	}
	return nil
}

// Register is called by trusted packages in init, never by an SB3 file.
func Register(native Native) {
	if err := native.validate(); err != nil {
		panic(err)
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

// RegisteredNatives returns a deterministic copy for the host-side plugin probe.
func RegisteredNatives() []Native {
	entries := registeredNatives()
	result := make([]Native, 0, len(entries))
	for _, key := range sortedKeys(entries) {
		entry := entries[key]
		entry.Inputs = slices.Clone(entry.Inputs)
		result = append(result, entry)
	}
	return result
}
