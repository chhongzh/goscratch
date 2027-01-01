package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/chhongzh/goscratch/codegen"
	"github.com/spf13/cobra"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

const engineModule = "github.com/chhongzh/goscratch"

func (settings config) initModule(directory string) error {
	var manifest modfile.File
	if err := manifest.AddModuleStmt("goscratch-project"); err != nil {
		return err
	}
	if err := manifest.AddGoStmt("1.27.1"); err != nil {
		return err
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Path == engineModule && semver.IsValid(info.Main.Version) && !strings.HasSuffix(info.Main.Version, "+dirty") {
		manifest.AddNewRequire(engineModule, semver.Canonical(info.Main.Version), false)
	} else if settings.runtimeDir != "" {
		manifest.AddNewRequire(engineModule, "v0.0.0", false)
	}
	if settings.runtimeDir != "" {
		root, err := runtimeRoot(settings.runtimeDir)
		if err != nil {
			return err
		}
		if err := manifest.AddReplace(engineModule, "", filepath.ToSlash(root), ""); err != nil {
			return err
		}
	}
	data, err := manifest.Format()
	if err != nil {
		return err
	}
	return writeBytes(filepath.Join(directory, "go.mod"), data)
}

func runtimeRoot(path string) (string, error) {
	root, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if filepath.Base(root) == "runtime" {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); errors.Is(err, os.ErrNotExist) {
			root = filepath.Dir(root)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("--runtime: %w", err)
	}
	if modfile.ModulePath(data) != engineModule {
		return "", fmt.Errorf("--runtime: %q must declare module %s", root, engineModule)
	}
	if info, err := os.Stat(filepath.Join(root, "runtime")); err != nil || !info.IsDir() {
		return "", fmt.Errorf("--runtime: no runtime package in %q", root)
	}
	return root, nil
}

var assetName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func generate(directory string, project *codegen.Output, settings config) error {
	for name := range project.Assets {
		if !assetName.MatchString(name) || !filepath.IsLocal(name) || strings.HasSuffix(name, ".") {
			return fmt.Errorf("invalid asset file name %q", name)
		}
	}
	assetsDir := filepath.Join(directory, "assets")
	if err := os.Mkdir(assetsDir, 0755); err != nil {
		return err
	}
	for name, data := range project.Assets {
		if err := writeBytes(filepath.Join(assetsDir, name), data); err != nil {
			return err
		}
	}
	if err := writeBytes(filepath.Join(directory, "project.go"), project.Source); err != nil {
		return err
	}
	return writeBytes(filepath.Join(directory, "main.go"), entrypoint(settings.headless, settings.debug, len(project.Assets) != 0))
}

func entrypoint(headless, debug, hasAssets bool) []byte {
	runner := "player"
	debugSetup := fmt.Sprintf(`debug := flag.Bool("debug", %t, "Open the inspector on startup (F12)")
	flag.Parse()
	project := newProject()
	project.Debug = *debug`, debug)
	if headless {
		runner = "console"
		debugSetup = `flag.Parse()
	project := newProject()`
	}
	fsImport := ""
	assetDeclaration := "var assets embed.FS"
	assetSetup := ""
	if hasAssets {
		fsImport = "\n\t\"io/fs\""
		assetDeclaration = "//go:embed assets\nvar embedded embed.FS"
		assetSetup = `assets, err := fs.Sub(embedded, "assets")
	if err != nil {
		exit(err)
	}
	`
	}
	return fmt.Appendf(nil, `package main

import (
	"embed"
	"flag"
	"fmt"%s
	"os"

	"%s/runtime/%s"
)

%s

func main() {
	%s
	%sif err := %s.Run(project, assets); err != nil {
		exit(err)
	}
}

func exit(err error) {
	fmt.Fprintln(os.Stderr, "goscratch-project:", err)
	os.Exit(1)
}
`, fsImport, engineModule, runner, assetDeclaration, debugSetup, assetSetup, runner)
}

func (settings config) goCommand(command *cobra.Command, directory string, args ...string) *exec.Cmd {
	verbose(command, "go %s", strings.Join(args, " "))
	process := exec.CommandContext(command.Context(), "go", args...)
	process.Dir = directory
	process.Env = append(process.Environ(),
		"GOWORK=off",
		"GOOS="+settings.goos, "GOARCH="+settings.goarch,
	)
	process.Stdin, process.Stdout, process.Stderr = command.InOrStdin(), command.OutOrStdout(), command.ErrOrStderr()
	return process
}

func build(command *cobra.Command, directory, output string, settings config, extra []string, consume func(string) error) error {
	ctx := command.Context()
	args := []string{"build", "-mod=readonly", "-buildvcs=false", "-trimpath"}
	windowsGUI := settings.goos == "windows" && !settings.headless
	if windowsGUI {
		args = append(args, "-ldflags=-H=windowsgui")
	}
	for index := 0; index < len(extra); index++ {
		arg := extra[index]
		key, value, inline := strings.Cut(arg, "=")
		switch key {
		case "-o", "--o", "-C", "--C", "--":
			return fmt.Errorf("%s is managed by goscratch; use -o before -- for the output path", key)
		case "-ldflags", "--ldflags":
			if !inline {
				index++
				if index == len(extra) {
					return errors.New("-ldflags requires a value")
				}
				value = extra[index]
			}
			if windowsGUI && !strings.Contains(value, "-H") && (value == "" || strings.HasPrefix(value, "-")) {
				value = "-H=windowsgui " + value
			}
			arg = "-ldflags=" + value
		}
		args = append(args, arg)
	}
	process := settings.goCommand(command, directory, append(args, "-o", output, ".")...)
	err := process.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("go build for %s/%s: %w", settings.goos, settings.goarch, err)
	}
	if consume != nil {
		return consume(output)
	}
	verbose(command, "write %s", settings.output)
	if settings.packageWasm == nil {
		mode := os.FileMode(0755)
		if settings.goarch == "wasm" {
			mode = 0644
		}
		return copyNew(settings.output, output, mode)
	}
	verbose(command, "go env GOROOT")
	goRoot := exec.CommandContext(ctx, process.Path, "env", "GOROOT")
	goRoot.Dir, goRoot.Env = process.Dir, process.Env
	root, err := goRoot.Output()
	if err != nil {
		return fmt.Errorf("locate the Go toolchain's Wasm support: %w", err)
	}
	return settings.packageWasm(settings.output, output, strings.TrimSpace(string(root)))
}
