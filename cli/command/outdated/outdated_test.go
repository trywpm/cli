package outdated

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.wpm.so/cli/cli/command"
	"go.wpm.so/cli/pkg/pm/registry"
)

type testCli struct {
	command.Cli
	client registry.Client
}

func (c testCli) RegistryClient() (registry.Client, error) { return c.client, nil }

func TestFindOutdatedPackages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"name":"akismet","type":"plugin","version":"2.0.0"}`)
	}))
	defer srv.Close()

	client, err := registry.New(srv.URL, "", "test", t.TempDir(), false, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	wpmCli, err := command.NewWpmCli(command.WithCombinedStreams(io.Discard))
	if err != nil {
		t.Fatal(err)
	}
	cli := testCli{wpmCli, client}

	got, err := findOutdatedPackages(t.Context(), cli, []depCheck{{name: "akismet", version: "1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].diffType != "major" {
		t.Errorf("expected one major update, got %+v", got)
	}

	if _, err := findOutdatedPackages(t.Context(), cli, []depCheck{{name: "akismet", version: "v1.0.0"}}); err == nil {
		t.Error("expected an error for a v prefix in the lockfile")
	}
}
