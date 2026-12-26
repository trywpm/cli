package install

import (
	"bytes"
	"io"
	"os"
	"testing"

	"go.wpm.so/cli/cli/command"
	"go.wpm.so/cli/cli/version"
)

func TestInstallValidationErrorOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("wpm.json", []byte(`{"dependencies":{"akismet":"1.0"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	wpmCli, err := command.NewWpmCli(command.WithCombinedStreams(&out))
	if err != nil {
		t.Fatal(err)
	}

	cmd := NewInstallCommand(wpmCli)
	cmd.SetArgs([]string{})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	want := "error: wpm.json validation failed (1 error):\n" +
		`error:    dependencies[akismet]: version "1.0" must be a valid semantic version (X.Y.Z)`
	if err := cmd.ExecuteContext(t.Context()); err == nil || err.Error() != want {
		t.Fatalf("got %v, want %s", err, want)
	}
	if header := "wpm install v" + version.Version + "\n\n"; out.String() != header {
		t.Errorf("got output %q, want %q", out.String(), header)
	}
}
