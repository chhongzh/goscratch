package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/chhongzh/goscratch/codegen"
	"github.com/dave/jennifer/jen"
	"github.com/spf13/cobra"
)

const registryFile = "registry.json"

func pluginRegistrySource(plugins []pluginSpec) *jen.File {
	source := jen.NewFile("main")
	for _, plugin := range plugins {
		source.Anon(plugin.Package)
	}
	natives := jen.Qual(engineModule+"/codegen", "RegisteredNatives").Call()
	source.Func().Id("main").Params().Block(
		jen.List(jen.Id("data"), jen.Id("err")).Op(":=").Qual("encoding/json", "Marshal").Call(natives),
		jen.If(jen.Id("err").Op("!=").Nil()).Block(jen.Panic(jen.Id("err"))),
		jen.If(
			jen.Id("err").Op(":=").Qual("os", "WriteFile").Call(jen.Lit(registryFile), jen.Id("data"), jen.Lit(0o600)),
			jen.Id("err").Op("!=").Nil(),
		).Block(jen.Panic(jen.Id("err"))),
	)
	return source
}

func (settings config) loadPlugins(command *cobra.Command) ([]codegen.Native, error) {
	if len(settings.Plugins) == 0 {
		return nil, nil
	}
	workspace, err := os.MkdirTemp("", "goscratch-plugins-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(workspace)
	if err := settings.initModule(workspace); err != nil {
		return nil, err
	}
	source := pluginRegistrySource(settings.Plugins)
	if err := writeNew(filepath.Join(workspace, "main.go"), 0644, source.Render); err != nil {
		return nil, err
	}
	settings.goos, settings.goarch = runtime.GOOS, runtime.GOARCH
	process := settings.goCommand(command, workspace, "run", "-mod=mod", ".")
	process.Stdout = command.ErrOrStderr()
	if err := process.Run(); err != nil {
		return nil, fmt.Errorf("register native plugins: %w", err)
	}
	data, err := os.ReadFile(filepath.Join(workspace, registryFile))
	if err != nil {
		return nil, err
	}
	var entries []codegen.Native
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no native blocks registered by the configured plugins")
	}
	return entries, nil
}

func stubCommand() *cobra.Command {
	var output string
	command := &cobra.Command{
		Use: "build-stub", Short: "Generate one TurboWarp sprite with the built-ins and configured plugins", Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, args []string) error {
			project, err := loadSpec()
			if err != nil {
				return err
			}
			entries, err := (config{spec: project}).loadPlugins(command)
			if err != nil {
				return err
			}
			if output == "" {
				output = project.Build.Stub
			}
			var sprite bytes.Buffer
			if err := codegen.WriteStub(&sprite, entries...); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
				return err
			}
			if current, err := os.ReadFile(output); err == nil && bytes.Equal(current, sprite.Bytes()) {
				return nil
			}
			verbose(command, "write %s", output)
			return writeBytes(output, sprite.Bytes())
		},
	}
	command.Flags().StringVarP(&output, "output", "o", "", "Override the .sprite3 output path")
	return command
}
