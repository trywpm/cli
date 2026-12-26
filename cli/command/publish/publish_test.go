package publish

import (
	"io"
	"strings"
	"testing"

	"go.wpm.so/cli/cli/command"
)

// The directory has no wpm.json, so a tag error means the check ran first.
func TestPublishRejectsInvalidTagBeforePacking(t *testing.T) {
	for _, tag := range []string{"v10", "1x", "1.2.3", ""} {
		t.Run(tag, func(t *testing.T) {
			t.Chdir(t.TempDir())

			wpmCli, err := command.NewWpmCli(command.WithCombinedStreams(io.Discard))
			if err != nil {
				t.Fatal(err)
			}

			cmd := NewPublishCommand(wpmCli)
			cmd.SetArgs([]string{"--tag", tag})
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)

			if err := cmd.ExecuteContext(t.Context()); err == nil || !strings.Contains(err.Error(), "invalid dist tag") {
				t.Fatalf("expected an invalid dist tag error, got %v", err)
			}
		})
	}
}
