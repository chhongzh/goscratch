package codegen

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"time"
)

func generatorVersion() string {
	const module = "github.com/chhongzh/goscratch"
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "devel"
	}
	if info.Main.Path == module {
		if info.Main.Version != "" && info.Main.Version != "(devel)" {
			return info.Main.Version
		}
		var revision, suffix string
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				revision = setting.Value
			case "vcs.modified":
				if setting.Value == "true" {
					suffix = "+dirty"
				}
			}
		}
		if revision != "" {
			return revision + suffix
		}
	}
	for _, dep := range info.Deps {
		if dep.Path == module {
			if dep.Replace != nil {
				if dep.Replace.Version == "" {
					return "local"
				}
				return dep.Replace.Version
			}
			return dep.Version
		}
	}
	return "devel"
}

func generationInfo() (string, error) {
	stamp := time.Now()
	if raw, ok := os.LookupEnv("SOURCE_DATE_EPOCH"); ok {
		seconds, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return "", fmt.Errorf("SOURCE_DATE_EPOCH: %w", err)
		}
		stamp = time.Unix(seconds, 0)
	}
	return fmt.Sprintf("Generator: goscratch %s (%s); generated at %s", generatorVersion(), runtime.Version(), stamp.UTC().Format(time.RFC3339)), nil
}
