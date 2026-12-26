package disttag

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/spf13/cobra"

	"go.wpm.so/cli/cli"
	"go.wpm.so/cli/cli/command"
	"go.wpm.so/cli/pkg/pm/wpmjson/validator"
)

func newLsCommand(wpmCli command.Cli) *cobra.Command {
	return &cobra.Command{
		Use:     "ls PACKAGE",
		Short:   "List the dist tags of a package",
		Aliases: []string{"list"},
		Args:    cli.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLs(cmd.Context(), wpmCli, args[0])
		},
		ValidArgsFunction: cobra.NoFileCompletions,
	}
}

func runLs(ctx context.Context, wpmCli command.Cli, name string) error {
	if err := validator.IsValidPackageName(name); err != nil {
		return fmt.Errorf("invalid package name %q: %w", name, err)
	}

	client, err := wpmCli.RegistryClient()
	if err != nil {
		return err
	}

	var tags map[string]string
	if err := wpmCli.Progress().RunWithProgress("", func() error {
		var err error
		tags, err = client.ListDistTags(ctx, name)
		return err
	}, wpmCli.Err()); err != nil {
		return fmt.Errorf("failed to list dist tags of %s: %w", name, err)
	}

	for _, tag := range slices.Sorted(maps.Keys(tags)) {
		wpmCli.Out().WriteString(fmt.Sprintf("%s: %s\n", tag, tags[tag]))
	}

	return nil
}
