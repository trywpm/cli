package install

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/morikuni/aec"
	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"

	"go.wpm.so/cli/cli/command"
	"go.wpm.so/cli/cli/version"
	"go.wpm.so/cli/pkg/output"
	"go.wpm.so/cli/pkg/pm/workspace"
	"go.wpm.so/cli/pkg/pm/wpmjson"
	"go.wpm.so/cli/pkg/pm/wpmjson/types"
	"go.wpm.so/cli/pkg/pm/wpmjson/validator"
)

type installOptions struct {
	noDev              bool
	ignoreScripts      bool
	dryRun             bool
	saveDev            bool
	saveProd           bool
	networkConcurrency int
}

var errRunHelp = errors.New("RUN_HELP")

func NewInstallCommand(wpmCli command.Cli) *cobra.Command {
	var opts installOptions

	cmd := &cobra.Command{
		Use:   "install [OPTIONS] [PACKAGE]...",
		Short: "Install project dependencies and add new packages",
		Args:  cobra.ArbitraryArgs,
		Example: `  wpm install
  wpm install --no-dev
  wpm install akismet hello-dolly@1.7.2
  wpm install --save-dev query-monitor@latest`,
		Aliases: []string{"i", "add"},
		RunE: func(cmd *cobra.Command, args []string) error {
			err := runInstall(cmd.Context(), wpmCli, opts, args)
			if err != nil {
				if errors.Is(err, errRunHelp) {
					return cmd.Help()
				}

				if _, ok := errors.AsType[validator.ErrorList](err); ok {
					return err
				}

				suffix := "error:"
				if wpmCli.Out().IsColorEnabled() {
					suffix = aec.RedF.Apply("error:")
				}

				err = fmt.Errorf("%s %w", suffix, err)
			}
			return err
		},
	}

	flags := cmd.Flags()
	flags.BoolVar(&opts.noDev, "no-dev", false, "Do not install dev dependencies")
	flags.BoolVar(&opts.ignoreScripts, "ignore-scripts", false, "Do not run lifecycle scripts")
	flags.BoolVar(&opts.dryRun, "dry-run", false, "Do not write anything to disk")
	flags.BoolVarP(&opts.saveDev, "save-dev", "D", false, "Install package as a dev dependency")
	flags.BoolVarP(&opts.saveProd, "save-prod", "P", false, "Install package as a production dependency (default)")
	flags.IntVar(&opts.networkConcurrency, "network-concurrency", 16, "Number of concurrent network requests when installing packages")

	cmd.MarkFlagsMutuallyExclusive("no-dev", "save-dev")
	cmd.MarkFlagsMutuallyExclusive("no-dev", "save-prod")
	cmd.MarkFlagsMutuallyExclusive("save-dev", "save-prod")

	return cmd
}

func runInstall(ctx context.Context, wpmCli command.Cli, opts installOptions, packages []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current working directory: %w", err)
	}

	wpmCli.Output().Prettyln(output.Text{
		Plain: "wpm install v" + version.Version,
		Fancy: aec.Bold.Apply("wpm install") + " " + aec.LightBlackF.Apply("v"+version.Version),
	})
	wpmCli.Out().WriteString("\n")

	contentDir := wpmjson.New().ContentDir()
	if probe, _ := wpmjson.Read(cwd); probe != nil {
		contentDir = probe.ContentDir()
	}

	lock, err := workspace.AcquireLock(ctx, filepath.Join(cwd, contentDir), func() {
		wpmCli.Output().PrettyErrorln(output.Text{
			Plain: "waiting for another wpm process to finish in this workspace...",
			Fancy: aec.Faint.Apply("waiting for another wpm process to finish in this workspace..."),
		})
	})
	if err != nil {
		return fmt.Errorf("failed to acquire workspace lock: %w", err)
	}
	defer func() {
		_ = lock.Release()
	}()

	cfg, err := wpmjson.Read(cwd)
	if err != nil {
		return err
	}

	if cfg == nil {
		if len(packages) == 0 {
			return errRunHelp
		}

		cfg = wpmjson.New()
	}

	configModified := false

	if len(packages) > 0 {
		if err := addPackages(ctx, cfg, wpmCli, packages, opts); err != nil {
			return err
		}
		pruneEmptyDeps(cfg)
		configModified = true
	}

	if !hasInstallableDeps(cfg) {
		wpmCli.Out().WriteString("No packages to install.\n")
		return nil
	}

	return Run(ctx, cwd, wpmCli, RunOptions{
		NoDev:              opts.noDev,
		IgnoreScripts:      opts.ignoreScripts,
		DryRun:             opts.dryRun,
		Config:             cfg,
		SaveConfig:         configModified,
		NetworkConcurrency: opts.networkConcurrency,
		Trigger:            TriggerInstall,
	})
}

// pruneEmptyDeps sets Dependencies / DevDependencies to nil when their maps are empty,
// so they don't get serialized as empty objects in wpm.json.
func pruneEmptyDeps(cfg *wpmjson.Config) {
	if cfg.Dependencies != nil && len(*cfg.Dependencies) == 0 {
		cfg.Dependencies = nil
	}
	if cfg.DevDependencies != nil && len(*cfg.DevDependencies) == 0 {
		cfg.DevDependencies = nil
	}
}

// hasInstallableDeps reports whether either dependency map has at least one entry.
func hasInstallableDeps(cfg *wpmjson.Config) bool {
	hasDeps := cfg.Dependencies != nil && len(*cfg.Dependencies) > 0
	hasDevDeps := cfg.DevDependencies != nil && len(*cfg.DevDependencies) > 0
	return hasDeps || hasDevDeps
}

func addPackages(ctx context.Context, config *wpmjson.Config, wpmCli command.Cli, packages []string, opts installOptions) error {
	client, err := wpmCli.RegistryClient()
	if err != nil {
		return err
	}

	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(opts.networkConcurrency)

	progress := wpmCli.Progress()
	progress.StartProgressIndicator(wpmCli.Err())
	defer func() {
		progress.Stream(wpmCli.Err(), "")
		progress.StopProgressIndicator()
	}()

	if config.DevDependencies == nil {
		config.DevDependencies = &types.Dependencies{}
	}

	if config.Dependencies == nil {
		config.Dependencies = &types.Dependencies{}
	}

	var mu sync.Mutex

	for i, pkgArg := range packages {
		name, versionOrTag, err := parsePackageArg(pkgArg)
		if err != nil {
			return err
		}

		progress.Stream(wpmCli.Err(), fmt.Sprintf("  Resolving %s@%s [%d/%d]", name, versionOrTag, i+1, len(packages)))

		g.Go(func() error {
			manifest, err := client.GetPackageManifest(ctx, name, versionOrTag)
			if err != nil {
				return fmt.Errorf("failed to fetch package %s@%s: %w", name, versionOrTag, err)
			}

			mu.Lock()
			defer mu.Unlock()

			switch {
			case opts.saveDev:
				(*config.DevDependencies)[name] = manifest.Version
				delete(*config.Dependencies, name)
			case opts.saveProd:
				(*config.Dependencies)[name] = manifest.Version
				delete(*config.DevDependencies, name)
			default:
				if _, exists := (*config.DevDependencies)[name]; exists {
					(*config.DevDependencies)[name] = manifest.Version
				} else {
					(*config.Dependencies)[name] = manifest.Version
				}
			}

			return nil
		})
	}

	return g.Wait()
}

func parsePackageArg(arg string) (string, string, error) {
	if arg == "" {
		return "", "", errors.New("package argument cannot be empty")
	}

	name := arg
	versionOrTag := "latest"

	if lastAt := strings.LastIndex(arg, "@"); lastAt > 0 {
		name = arg[:lastAt]
		versionOrTag = arg[lastAt+1:]

		if versionOrTag == "" {
			versionOrTag = "latest"
		}
	}

	if err := validator.IsValidPackageName(name); err != nil {
		return "", "", fmt.Errorf("invalid package name %q: %w", name, err)
	}

	verErr := validator.IsValidVersion(versionOrTag)
	tagErr := validator.IsValidDistTag(versionOrTag)

	if verErr != nil && tagErr != nil {
		return "", "", fmt.Errorf("invalid version or tag %q: must be a valid semver or dist tag", versionOrTag)
	}

	return name, versionOrTag, nil
}
