package player

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"

	rt "github.com/chhongzh/goscratch/runtime"
	"github.com/spf13/cobra"
)

var builtAt = "unknown"

type programInfo struct {
	Built    string `json:"built"`
	SDK      string `json:"sdk"`
	Target   string `json:"target"`
	Engine   string `json:"goscratch"`
	Revision string `json:"vcs,omitempty"`
}

func buildInfo(revision, engineRevision string) programInfo {
	info := programInfo{Built: builtAt, SDK: runtime.Version(), Target: runtime.GOOS + "/" + runtime.GOARCH, Engine: "devel", Revision: revision}
	if build, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range build.Deps {
			if dep.Path != "github.com/chhongzh/goscratch" {
				continue
			}
			if dep.Replace != nil {
				if dep.Replace.Version == "" {
					info.Engine = "local"
					break
				}
				dep = dep.Replace
			}
			info.Engine = dep.Version
		}
		for _, setting := range build.Settings {
			if setting.Key == "vcs.revision" && info.Revision == "" {
				info.Revision = setting.Value
			}
		}
	}
	if engineRevision != "" {
		info.Engine = engineRevision
	}
	return info
}

func Command(factory func() *rt.Project, assets fs.FS, revision, engineRevision string) *cobra.Command {
	info := buildInfo(revision, engineRevision)
	var inspector, asJSON bool
	root := &cobra.Command{
		Use: filepath.Base(os.Args[0]), Short: "TurboWarp player powered by goscratch", Version: info.Engine,
		Args: cobra.NoArgs, SilenceUsage: true, SilenceErrors: true,
		RunE: func(command *cobra.Command, args []string) error {
			project := factory()
			project.Debug = inspector
			ctx, stop := signal.NotifyContext(command.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return run(ctx, project, assets, info)
		},
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.Flags().BoolVar(&inspector, "debug", false, "Open the inspector on startup (F12)")
	details := &cobra.Command{Use: "info", Aliases: []string{"version"}, Short: "Show build date, SDK, platform and goscratch version", Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, args []string) error {
			out := command.OutOrStdout()
			if asJSON {
				return json.NewEncoder(out).Encode(info)
			}
			fmt.Fprintf(out, "Built: %s\nGo SDK: %s\nPlatform: %s\ngoscratch: %s\n", info.Built, info.SDK, info.Target, info.Engine)
			if info.Revision != "" {
				fmt.Fprintln(out, "VCS:", info.Revision)
			}
			return nil
		},
	}
	details.Flags().BoolVar(&asJSON, "json", false, "Print machine-readable build information")
	root.AddCommand(details)
	return root
}
