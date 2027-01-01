package main

import (
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"
	"golang.org/x/mod/module"
)

const specFile = "goscratch.toml"

//go:embed goscratch.example.toml
var exampleSpec string

type spec struct {
	Input       string       `toml:"input"`
	Title       string       `toml:"title"`
	Storage     string       `toml:"storage"`
	NoControlUI bool         `toml:"no-control-ui"`
	VM          vmSpec       `toml:"vm"`
	Cloud       cloudSpec    `toml:"cloud"`
	Build       buildSpec    `toml:"build"`
	Go          goSpec       `toml:"go"`
	Plugins     []pluginSpec `toml:"plugins"`
}

type cloudSpec struct {
	URL     string `toml:"url"`
	Project string `toml:"project"`
	User    string `toml:"user"`
}

type vmSpec struct {
	TickRate int `toml:"tick-rate"`
	MaxFPS   int `toml:"max-fps"`
}

type buildSpec struct {
	Format    string `toml:"format"`
	Output    string `toml:"output"`
	ExportDir string `toml:"export-dir"`
	Stub      string `toml:"stub"`
	Runtime   string `toml:"runtime"`
}

type goSpec struct {
	SDK       string            `toml:"sdk"`
	Version   string            `toml:"version"`
	GOOS      string            `toml:"goos"`
	GOARCH    string            `toml:"goarch"`
	Flags     []string          `toml:"flags"`
	LDFlags   string            `toml:"ldflags"`
	TidyFlags []string          `toml:"tidy-flags"`
	Env       map[string]string `toml:"env"`
}

type pluginSpec struct {
	Module  string `toml:"module"`
	Package string `toml:"package"`
	Version string `toml:"version"`
	Replace string `toml:"replace"`
}

func initCommand() *cobra.Command {
	return &cobra.Command{
		Use: "init [INPUT.sb3]", Short: "Create goscratch.toml in the current directory", Args: cobra.MaximumNArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			text := exampleSpec
			if len(args) != 0 {
				line, err := toml.Marshal(struct {
					Input string `toml:"input"`
				}{args[0]})
				if err != nil {
					return err
				}
				text = strings.Replace(text, `input = ""`, strings.TrimSpace(string(line)), 1)
			}
			verbose(command, "create %s", specFile)
			return writeBytes(specFile, []byte(text))
		},
	}
}

func loadSpec() (spec, error) {
	var project spec
	if err := toml.Unmarshal([]byte(exampleSpec), &project); err != nil {
		return project, err
	}
	file, err := os.Open(specFile)
	if err == nil {
		defer file.Close()
		if err := toml.NewDecoder(file).DisallowUnknownFields().Decode(&project); err != nil {
			var strict *toml.StrictMissingError
			if errors.As(err, &strict) {
				return project, fmt.Errorf("%s: %s", specFile, strict.String())
			}
			return project, fmt.Errorf("%s: %w", specFile, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return project, err
	}
	if project.VM.TickRate < 1 || project.VM.TickRate > 1000 || project.VM.MaxFPS < -1 || project.VM.MaxFPS > 10000 {
		return project, fmt.Errorf("%s: vm.tick-rate must be 1..1000 and vm.max-fps -1..10000", specFile)
	}
	if project.Cloud.URL != "" {
		endpoint, err := url.Parse(project.Cloud.URL)
		if err != nil || endpoint.Hostname() == "" || (endpoint.Scheme != "ws" && endpoint.Scheme != "wss") || endpoint.User != nil || endpoint.Fragment != "" || project.Cloud.Project == "" {
			return project, errors.New("cloud requires a ws:// or wss:// URL without credentials and a project ID")
		}
	}
	if project.Build.Stub == "" {
		return project, errors.New("build.stub must not be empty")
	}
	for index := range project.Plugins {
		plugin := &project.Plugins[index]
		if plugin.Package == "" {
			plugin.Package = plugin.Module
		}
		if plugin.Version == "" && plugin.Replace != "" {
			_, major, _ := module.SplitPathVersion(plugin.Module)
			plugin.Version = module.PathMajorPrefix(major) + ".0.0"
			if major == "" {
				plugin.Version = "v0.0.0"
			}
		}
		if plugin.Version == latestVersion {
			if plugin.Replace != "" {
				return project, fmt.Errorf("plugins[%d]: latest cannot be combined with replace", index)
			}
			if err := module.CheckPath(plugin.Module); err != nil {
				return project, fmt.Errorf("plugins[%d]: %w", index, err)
			}
		} else if err := module.Check(plugin.Module, plugin.Version); err != nil {
			return project, fmt.Errorf("plugins[%d]: specify module and version or replace: %w", index, err)
		}
		if plugin.Module == engineModule || module.CheckImportPath(plugin.Package) != nil || (plugin.Package != plugin.Module && !strings.HasPrefix(plugin.Package, plugin.Module+"/")) {
			return project, fmt.Errorf("plugins[%d]: invalid registration package %q for module %q", index, plugin.Package, plugin.Module)
		}
		for _, previous := range project.Plugins[:index] {
			if previous.Module == plugin.Module && (previous.Package == plugin.Package || previous.Version != plugin.Version || previous.Replace != plugin.Replace) {
				return project, fmt.Errorf("plugins[%d]: duplicate or conflicting plugin %q", index, plugin.Module)
			}
		}
	}
	if project.Go.SDK != "" {
		project.Go.SDK, err = filepath.Abs(project.Go.SDK)
		if err != nil {
			return project, err
		}
	}
	return project, nil
}

func (toolchain goSpec) executable() string {
	if toolchain.SDK == "" {
		return "go"
	}
	name := "go"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(toolchain.SDK, "bin", name)
}
