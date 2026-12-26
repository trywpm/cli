package disttag

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"go.wpm.so/cli/cli"
	"go.wpm.so/cli/cli/command"
	"go.wpm.so/cli/pkg/pm/wpmjson/validator"
)

func newRmCommand(wpmCli command.Cli) *cobra.Command {
	return &cobra.Command{
		Use:     "rm PACKAGE TAG",
		Short:   "Remove a dist tag from a package",
		Aliases: []string{"remove"},
		Args:    cli.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRm(cmd.Context(), wpmCli, args[0], args[1])
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 1 {
				return []string{"next", "beta", "alpha"}, cobra.ShellCompDirectiveNoFileComp
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
	}
}

func runRm(ctx context.Context, wpmCli command.Cli, name, tag string) error {
	if err := validator.IsValidPackageName(name); err != nil {
		return fmt.Errorf("invalid package name %q: %w", name, err)
	}

	if err := validateAuth(wpmCli); err != nil {
		return err
	}

	client, err := wpmCli.RegistryClient()
	if err != nil {
		return err
	}

	if err := wpmCli.Progress().RunWithProgress(
		"",
		func() error { return client.RemoveDistTag(ctx, name, tag) },
		wpmCli.Err(),
	); err != nil {
		return fmt.Errorf("failed to remove dist tag %q from %s: %w", tag, name, err)
	}

	wpmCli.Out().WriteString(fmt.Sprintf("-%s: %s\n", tag, name))

	return nil
}
