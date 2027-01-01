package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/chhongzh/goscratch/codegen"
	"github.com/spf13/cobra"
)

type config struct {
	output, runtimeDir, goos, goarch, storageID string
	headless, singleEntry, noControls, debug    bool
	packageWasm                                 func(output, binary, goRoot string) error
}

const projectInput = "INPUT.sb3 may also be an unpacked project directory."
const buildNotes = "Pass go build flags after --. Builds inherit GOOS, GOARCH and GOFLAGS. Use --runtime ./runtime for local development. Windowed native builds may require a C toolchain for the target platform."

func runCLI(args []string) error {
	root := &cobra.Command{
		Use:           "goscratch",
		Short:         "Compile Scratch projects to native executables and WebAssembly",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.PersistentFlags().BoolP("verbose", "v", false, "Print build steps and Go commands to stderr")
	root.AddCommand(buildCommand(), buildWasmCommand(), runCommand())
	root.SetArgs(append([]string{}, args...))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return root.ExecuteContext(ctx)
}

func verbose(command *cobra.Command, format string, args ...any) {
	if enabled, _ := command.Flags().GetBool("verbose"); enabled {
		fmt.Fprintf(command.ErrOrStderr(), "goscratch: "+format+"\n", args...)
	}
}

func projectFlags(command *cobra.Command, settings *config) {
	flags := command.Flags()
	flags.StringVar(&settings.runtimeDir, "runtime", "", "Replace the runtime module with a local checkout or its runtime directory")
	flags.StringVar(&settings.storageID, "storage", "", "Enable project storage with this ID")
	flags.BoolVar(&settings.singleEntry, "single-entry", false, "Require exactly one green flag entrypoint")
	flags.BoolVar(&settings.noControls, "no-controls", false, "Disable the built-in player controls")
	flags.BoolVar(&settings.debug, "debug", false, "Open the graphical inspector on startup")
}

func outputFlag(command *cobra.Command, settings *config, usage string) {
	command.Flags().StringVarP(&settings.output, "output", "o", "", usage)
	command.PreRunE = func(command *cobra.Command, _ []string) error {
		if settings.output == "" && command.Flags().Changed("output") {
			return errors.New("output path must not be empty")
		}
		return nil
	}
}

func projectName(input string) string {
	base := filepath.Base(input)
	if strings.EqualFold(filepath.Ext(base), ".sb3") {
		base = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if base == "" || !filepath.IsLocal(base) || base == "." {
		return "goscratch-project"
	}
	return base
}

func buildWasmCommand() *cobra.Command {
	settings := config{goos: "js", goarch: "wasm", packageWasm: writeWasmSite}
	command := &cobra.Command{
		Use:     "build-wasm INPUT.sb3 [-- GO_BUILD_FLAGS...]",
		Short:   "Build a deployable static WebAssembly site",
		Long:    "Build for js/wasm and write index.html, main.wasm, wasm_exec.js and the Go license. Serve the directory over HTTP or HTTPS. " + projectInput,
		Example: "  goscratch build-wasm game.sb3 -o dist/game",
		Args:    buildArgs,
		RunE: func(command *cobra.Command, args []string) error {
			if settings.output == "" {
				settings.output = projectName(args[0]) + "-web"
			}
			return settings.build(command, args, nil)
		},
	}
	projectFlags(command, &settings)
	outputFlag(command, &settings, "New output directory (default <project>-web)")
	return command
}

func targetFlags(command *cobra.Command, settings *config) {
	command.Flags().BoolVar(&settings.headless, "headless", false, "Use the terminal instead of a window")
	goos, goarch := os.Getenv("GOOS"), os.Getenv("GOARCH")
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	command.Flags().StringVar(&settings.goos, "goos", goos, "Target OS (overrides GOOS)")
	command.Flags().StringVar(&settings.goarch, "goarch", goarch, "Target architecture (overrides GOARCH)")
}

func buildArgs(command *cobra.Command, args []string) error {
	if dash := command.ArgsLenAtDash(); dash > 0 {
		if len(args) > dash && args[dash] == "go" {
			if len(args) == dash+1 {
				return errors.New("expected a Go command after -- go")
			}
			if args[dash+1] != "build" {
				if command.Name() != "build" {
					return errors.New("use build INPUT.sb3 -- go COMMAND for other Go commands")
				}
				if command.Flags().Changed("output") || command.Flags().Changed("wasm") {
					return errors.New("--output and --wasm require go build")
				}
			}
		}
		args = args[:dash]
	}
	return cobra.ExactArgs(1)(command, args)
}

func buildCommand() *cobra.Command {
	var settings config
	var wasm bool
	command := &cobra.Command{
		Use:     "build INPUT.sb3 [-- GO_BUILD_FLAGS... | -- go COMMAND ...]",
		Short:   "Build a native executable or WebAssembly",
		Long:    "Build a native executable or WebAssembly. " + projectInput + "\n\n" + buildNotes + "\nUse -- go COMMAND to run another Go command in the temporary generated module instead of building.",
		Example: "  goscratch build game.sb3 -- -tags release -ldflags '-s -w'\n  goscratch build game.sb3 -- go vet ./...",
		Args:    buildArgs,
		RunE: func(command *cobra.Command, args []string) error {
			if settings.output == "" {
				settings.output = projectName(args[0])
				switch {
				case wasm:
					settings.output += ".html"
				case settings.goarch == "wasm":
					settings.output += ".wasm"
				case settings.goos == "windows":
					settings.output += ".exe"
				}
			}
			if wasm {
				flags := command.Flags()
				if (flags.Changed("goos") && settings.goos != "js") || (flags.Changed("goarch") && settings.goarch != "wasm") {
					return errors.New("--wasm requires --goos js and --goarch wasm when specified")
				}
				settings.goos, settings.goarch = "js", "wasm"
				switch strings.ToLower(filepath.Ext(settings.output)) {
				case ".html":
					if settings.headless {
						return errors.New("Wasm HTML output does not support --headless")
					}
					settings.packageWasm = writeWasmHTML
				case ".wasm":
				default:
					return errors.New("--wasm requires an output path ending in .html or .wasm")
				}
			}
			if settings.goos == "" || settings.goarch == "" {
				return errors.New("build requires non-empty GOOS and GOARCH")
			}
			return settings.build(command, args, nil)
		},
	}
	projectFlags(command, &settings)
	outputFlag(command, &settings, "Output file (default <project>, .exe on Windows, .html with --wasm)")
	flags := command.Flags()
	targetFlags(command, &settings)
	flags.BoolVar(&wasm, "wasm", false, "Build for the browser (.html for an offline page, .wasm for the raw module)")
	return command
}

func runCommand() *cobra.Command {
	var settings config
	command := &cobra.Command{
		Use:   "run INPUT.sb3 [-- GO_BUILD_FLAGS...]",
		Short: "Build and run a temporary local executable",
		Long:  "Build and run a temporary local executable. " + projectInput + "\n\n" + buildNotes,
		Args:  buildArgs,
		RunE: func(command *cobra.Command, args []string) error {
			if settings.goos != runtime.GOOS || settings.goarch != runtime.GOARCH {
				return fmt.Errorf("run requires the local target %s/%s, got %s/%s; use build to cross-compile", runtime.GOOS, runtime.GOARCH, settings.goos, settings.goarch)
			}
			return settings.build(command, args, func(binary string) error {
				process := exec.CommandContext(command.Context(), binary)
				verbose(command, "run %s", binary)
				process.Env = append(process.Environ(), "GOSCRATCH_CLI=1")
				process.Stdin, process.Stdout, process.Stderr = command.InOrStdin(), command.OutOrStdout(), command.ErrOrStderr()
				return process.Run()
			})
		},
	}
	projectFlags(command, &settings)
	targetFlags(command, &settings)
	return command
}

func (settings config) generate(ctx context.Context, input, directory string) error {
	if settings.debug && settings.headless {
		return errors.New("--debug requires the graphical player; remove --headless")
	}
	project, err := compile(input, codegen.Options{Controls: !settings.noControls, SingleEntry: settings.singleEntry, StorageID: settings.storageID})
	if err != nil {
		return fmt.Errorf("compile %q: %w", input, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return generate(directory, project, settings)
}

func (settings config) build(command *cobra.Command, args []string, consume func(string) error) error {
	ctx := command.Context()
	input, extra := args[0], args[1:]
	workspace, err := os.MkdirTemp("", "goscratch-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workspace)
	binary := filepath.Join(workspace, "goscratch-project")
	if settings.goarch == "wasm" {
		binary += ".wasm"
	} else if settings.goos == "windows" {
		binary += ".exe"
	}
	verbose(command, "create %s/go.mod for %s/%s", workspace, settings.goos, settings.goarch)
	if err := settings.initModule(workspace); err != nil {
		return fmt.Errorf("prepare go.mod: %w", err)
	}
	if settings.runtimeDir != "" {
		verbose(command, "replace %s using %s", engineModule, settings.runtimeDir)
	}
	verbose(command, "generate Go code and assets from %s", input)
	if err := settings.generate(ctx, input, workspace); err != nil {
		return err
	}
	tidy := settings.goCommand(command, workspace, "mod", "tidy")
	var diagnostics strings.Builder
	if enabled, _ := command.Flags().GetBool("verbose"); !enabled {
		tidy.Stderr = &diagnostics
	}
	if err := tidy.Run(); err != nil {
		if diagnostics.Len() != 0 {
			fmt.Fprint(command.ErrOrStderr(), diagnostics.String())
		}
		return fmt.Errorf("go mod tidy: %w", err)
	}
	if len(extra) >= 2 && extra[0] == "go" {
		if extra[1] != "build" {
			return settings.goCommand(command, workspace, extra[1:]...).Run()
		}
		extra = extra[2:]
	}
	return build(command, workspace, binary, settings, extra, consume)
}

func compile(input string, options codegen.Options) (*codegen.Output, error) {
	info, err := os.Stat(input)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		root, err := os.OpenRoot(input)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		return codegen.Compile(root.FS(), options)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("input must be a regular SB3 file or project directory")
	}
	archive, err := zip.OpenReader(input)
	if archive != nil {
		defer archive.Close()
	}
	if err != nil {
		return nil, err
	}
	return codegen.Compile(archive, options)
}

func writeNew(path string, mode os.FileMode, write func(io.Writer) error) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	err = errors.Join(write(file), file.Close())
	if err != nil {
		return fmt.Errorf("write %q: %w", path, errors.Join(err, os.Remove(path)))
	}
	return nil
}

func writeBytes(path string, data []byte) error {
	return writeNew(path, 0644, func(output io.Writer) error {
		_, err := output.Write(data)
		return err
	})
}
