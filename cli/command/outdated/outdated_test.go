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

// TestFindOutdatedPackagesFourthNumber checks versions against a latest version
// that has build metadata.
func TestFindOutdatedPackagesFourthNumber(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"name":"akismet","type":"plugin","version":"4.6.5+2"}`)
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

	for current, outdated := range map[string]bool{
		"4.6.4":      true,
		"4.6.5-rc.1": true,
		"4.6.5-2":    true,
		"4.6.5":      true,
		"4.6.5+0":    true,
		"4.6.5+1":    true,
		"4.6.5+1.9":  true,
		"4.6.5+2":    false,
		"4.6.5+2.1":  false,
		"4.6.5+10":   false,
		"4.6.6-beta": false,
		"4.6.6":      false,
	} {
		got, err := findOutdatedPackages(t.Context(), cli, []depCheck{{name: "akismet", version: current}})
		if err != nil {
			t.Fatal(err)
		}
		if (len(got) == 1) != outdated {
			t.Errorf("%s with latest 4.6.5+2: outdated = %v, want %v", current, len(got) == 1, outdated)
		}
		if want := map[string]string{"4.6.4": "patch", "4.6.5": "patch", "4.6.5+1": "patch", "4.6.5-rc.1": "unknown"}[current]; want != "" && got[0].diffType != want {
			t.Errorf("%s with latest 4.6.5+2: got a %s update, want %s", current, got[0].diffType, want)
		}
	}
}
