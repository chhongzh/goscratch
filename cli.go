package main

import (
	"archive/zip"
	"cmp"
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
	"time"

	"github.com/chhongzh/goscratch/codegen"
	"github.com/spf13/cobra"
)

type config struct {
	spec
	output, goos, goarch string
	engineVersion        string
	exportOnly           bool
	packageWasm          func(output, binary, goRoot, title string) error
}

const projectInput = "Read goscratch.toml in the current directory. An input file or unpacked directory overrides its input setting."

func runCLI(args []string) error {
	root := &cobra.Command{
		Use:           "goscratch",
		Short:         "Compile TurboWarp and Scratch projects to Go",
		Example:       "  goscratch init game.sb3\n  goscratch build-stub\n  goscratch build\n  goscratch run game.sb3",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.PersistentFlags().BoolP("verbose", "v", false, "Print build steps and Go commands to stderr")
	root.AddCommand(initCommand(), stubCommand(),
		projectCommand("build", "Build a project or export its Go source"),
		projectCommand("build-wasm", "Build a static WebAssembly site"),
		projectCommand("run", "Build and run a local preview"))
	for _, arg := range args {
		if arg == "-v" || arg == "--verbose" {
			continue
		}
		if strings.EqualFold(filepath.Ext(arg), ".sb3") {
			args = append([]string{"build"}, args...)
		}
		break
	}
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

func projectCommand(name, description string) *cobra.Command {
	command := &cobra.Command{
		Use: name + " [INPUT.sb3]", Short: description, Long: description + ". " + projectInput,
		RunE: runProject,
	}
	flags := command.Flags()
	if name == "build" {
		flags.Bool("export-only", false, "Write a Go module instead of compiling it")
	}
	if name != "run" {
		flags.StringP("output", "o", "", "Override the output file or directory")
	}
	flags.String("title", "", "Override the window or page title")
	// Older build scripts can still override these spec fields.
	for _, key := range []string{"runtime", "storage", "goos", "goarch"} {
		flags.String(key, "", "")
		_ = flags.MarkHidden(key)
	}
	flags.Bool("no-controls", false, "")
	_ = flags.MarkHidden("no-controls")
	if name == "build" {
		flags.Bool("wasm", false, "")
		_ = flags.MarkHidden("wasm")
	}
	return command
}

func runProject(command *cobra.Command, args []string) error {
	var extra []string
	if dash := command.ArgsLenAtDash(); dash >= 0 {
		args, extra = args[:dash], args[dash:]
	}
	if err := cobra.MaximumNArgs(1)(command, args); err != nil {
		return err
	}
	project, err := loadSpec()
	if err != nil {
		return err
	}
	if len(args) == 1 {
		project.Input = args[0]
	}
	if project.Input == "" {
		return errors.New("provide INPUT.sb3 or set input in goscratch.toml")
	}
	flags := command.Flags()
	for key, field := range map[string]*string{"runtime": &project.Build.Runtime, "storage": &project.Storage, "title": &project.Title, "goos": &project.Go.GOOS, "goarch": &project.Go.GOARCH} {
		if flags.Changed(key) {
			*field, _ = flags.GetString(key)
		}
	}
	if flags.Changed("no-controls") {
		project.NoControlUI, _ = flags.GetBool("no-controls")
	}
	settings := config{spec: project, output: project.Build.Output}
	settings.exportOnly, _ = flags.GetBool("export-only")
	if settings.exportOnly {
		settings.output = project.Build.ExportDir
		if len(extra) > 0 {
			return errors.New("--export-only does not invoke go build")
		}
	}
	if flags.Changed("output") {
		settings.output, _ = flags.GetString("output")
		if settings.output == "" {
			return errors.New("output path must not be empty")
		}
	}
	wasm, _ := flags.GetBool("wasm")
	if len(extra) > 0 && extra[0] == "go" {
		if len(extra) == 1 {
			return errors.New("expected a Go command after -- go")
		}
		if extra[1] != "build" && (command.Name() != "build" || flags.Changed("output") || wasm) {
			return errors.New("use build INPUT.sb3 -- go COMMAND without -o or --wasm for other Go commands")
		}
	}
	format := project.Build.Format
	switch command.Name() {
	case "run":
		format = "native"
	case "build-wasm":
		format = "site"
	case "build":
		if wasm {
			format = "html"
			if strings.EqualFold(filepath.Ext(settings.output), ".wasm") {
				format = "wasm"
			}
			if settings.output != "" && !strings.EqualFold(filepath.Ext(settings.output), "."+format) {
				return errors.New("--wasm requires an output path ending in .html or .wasm")
			}
		}
	}
	if err := settings.target(format); err != nil {
		return err
	}
	if command.Name() == "run" {
		if settings.goos != runtime.GOOS || settings.goarch != runtime.GOARCH {
			return fmt.Errorf("run requires the local target %s/%s, got %s/%s; use build to cross-compile", runtime.GOOS, runtime.GOARCH, settings.goos, settings.goarch)
		}
		return settings.build(command, extra, func(binary string) error {
			process := exec.CommandContext(command.Context(), binary)
			if runtime.GOOS != "windows" {
				process.Cancel = func() error { return process.Process.Signal(os.Interrupt) }
				process.WaitDelay = 3 * time.Second
			}
			verbose(command, "run %s", binary)
			process.Stdin, process.Stdout, process.Stderr = command.InOrStdin(), command.OutOrStdout(), command.ErrOrStderr()
			return process.Run()
		})
	}
	return settings.build(command, extra, nil)
}

func (settings *config) target(format string) error {
	suffix := ""
	switch format {
	case "native":
		settings.goos = cmp.Or(settings.Go.GOOS, os.Getenv("GOOS"), runtime.GOOS)
		settings.goarch = cmp.Or(settings.Go.GOARCH, os.Getenv("GOARCH"), runtime.GOARCH)
		switch {
		case settings.goos == "windows":
			suffix = ".exe"
		case settings.goarch == "wasm":
			suffix = ".wasm"
		}
	case "site", "html", "wasm":
		settings.goos, settings.goarch = "js", "wasm"
		switch format {
		case "site":
			suffix, settings.packageWasm = "-web", writeWasmSite
		case "html":
			suffix, settings.packageWasm = ".html", writeWasmHTML
		case "wasm":
			suffix = ".wasm"
		}
	default:
		return fmt.Errorf("unknown build.format %q (native, site, html, wasm)", format)
	}
	if settings.exportOnly {
		suffix = "-go"
	}
	if settings.output == "" {
		settings.output = projectName(settings.Input) + suffix
	}
	return nil
}

func (settings config) generate(ctx context.Context, input, directory string, plugins []codegen.Native) error {
	project, err := compile(ctx, input, codegen.Options{Controls: !settings.NoControlUI, Title: settings.Title, StorageID: settings.Storage,
		TickRate: settings.VM.TickRate, MaxFPS: settings.VM.MaxFPS, Natives: plugins,
		CloudURL: settings.Cloud.URL, CloudProject: settings.Cloud.Project, CloudUser: settings.Cloud.User})
	if err != nil {
		return fmt.Errorf("compile %q: %w", input, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return settings.writeProject(directory, project)
}

func (settings config) build(command *cobra.Command, extra []string, consume func(string) error) error {
	ctx := command.Context()
	input := settings.Input
	plugins, err := settings.loadPlugins(command)
	if err != nil {
		return err
	}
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
	if settings.Build.Runtime != "" {
		verbose(command, "replace %s using %s", engineModule, settings.Build.Runtime)
	}
	verbose(command, "generate Go code and assets from %s", input)
	if err := settings.generate(ctx, input, workspace, plugins); err != nil {
		return err
	}
	tidy := settings.goCommand(command, workspace, append([]string{"mod", "tidy"}, settings.Go.TidyFlags...)...)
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
	if settings.exportOnly {
		verbose(command, "export %s", settings.output)
		if err := os.MkdirAll(filepath.Dir(settings.output), 0755); err != nil {
			return err
		}
		if err := os.Mkdir(settings.output, 0755); err != nil {
			return err
		}
		if err := os.CopyFS(settings.output, os.DirFS(workspace)); err != nil {
			return errors.Join(err, os.RemoveAll(settings.output))
		}
		return nil
	}
	if len(extra) >= 2 && extra[0] == "go" {
		if extra[1] != "build" {
			return settings.goCommand(command, workspace, extra[1:]...).Run()
		}
		extra = extra[2:]
	}
	return build(command, workspace, binary, settings, extra, consume)
}

func compile(ctx context.Context, input string, options codegen.Options) (*codegen.Output, error) {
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
		return codegen.CompileContext(ctx, root.FS(), options)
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
	return codegen.CompileContext(ctx, archive, options)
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
