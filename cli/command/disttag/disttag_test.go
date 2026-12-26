package disttag

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.wpm.so/cli/cli/command"
	"go.wpm.so/cli/pkg/config/configfile"
	"go.wpm.so/cli/pkg/pm/registry"
)

type testCli struct {
	command.Cli
	client registry.Client
	config *configfile.ConfigFile
}

func (c testCli) RegistryClient() (registry.Client, error) { return c.client, nil }
func (c testCli) ConfigFile() *configfile.ConfigFile       { return c.config }

func TestDistTag(t *testing.T) {
	loggedIn := &configfile.ConfigFile{DefaultUser: "jane", AuthToken: "token"}
	loggedOut := &configfile.ConfigFile{}

	tests := []struct {
		name    string
		args    []string
		config  *configfile.ConfigFile
		status  int
		body    string
		wantReq string
		wantOut string
		wantErr string
	}{
		{
			name:    "ls sorts tags and needs no login",
			args:    []string{"ls", "acme-blocks"},
			config:  loggedOut,
			status:  http.StatusOK,
			body:    `{"name":"acme-blocks","dist-tags":{"next":"3.0.0-rc.1","latest":"1.4.0","beta":"2.0.0-beta.1"},"versions":{}}`,
			wantReq: "GET /acme-blocks",
			wantOut: "beta: 2.0.0-beta.1\nlatest: 1.4.0\nnext: 3.0.0-rc.1\n",
		},
		{
			name:    "ls names the missing package",
			args:    []string{"ls", "acme-blocks"},
			config:  loggedOut,
			status:  http.StatusNotFound,
			body:    `{"error":"not found"}`,
			wantReq: "GET /acme-blocks",
			wantErr: "failed to list dist tags of acme-blocks: not found",
		},
		{
			name:    "ls rejects a version spec",
			args:    []string{"ls", "acme-blocks@1.4.0"},
			config:  loggedOut,
			wantErr: `invalid package name "acme-blocks@1.4.0": must consist of lowercase alphanumeric characters separated by hyphens`,
		},
		{
			name:    "rm",
			args:    []string{"rm", "acme-blocks", "beta"},
			config:  loggedIn,
			status:  http.StatusNoContent,
			wantReq: "DELETE /-/dist-tags/acme-blocks/beta",
			wantOut: "-beta: acme-blocks\n",
		},
		{
			name:    "rm allows a tag that add rejects",
			args:    []string{"rm", "acme-blocks", "1x"},
			config:  loggedIn,
			status:  http.StatusNoContent,
			wantReq: "DELETE /-/dist-tags/acme-blocks/1x",
			wantOut: "-1x: acme-blocks\n",
		},
		{
			name:    "rm shows the registry error",
			args:    []string{"rm", "acme-blocks", "latest"},
			config:  loggedIn,
			status:  http.StatusConflict,
			body:    `{"error":"the \"latest\" dist-tag cannot be removed"}`,
			wantReq: "DELETE /-/dist-tags/acme-blocks/latest",
			wantErr: `failed to remove dist tag "latest" from acme-blocks: the "latest" dist-tag cannot be removed`,
		},
		{
			name:    "rm needs a login",
			args:    []string{"rm", "acme-blocks", "beta"},
			config:  loggedOut,
			wantErr: "user must be logged in to perform this action",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotReq string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotReq = r.Method + " " + r.URL.Path
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()

			client, err := registry.New(srv.URL, tt.config.AuthToken, "test", "", false, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			wpmCli, err := command.NewWpmCli(command.WithCombinedStreams(&out))
			if err != nil {
				t.Fatal(err)
			}

			cmd := NewDistTagCommand(testCli{wpmCli, client, tt.config})
			cmd.SetArgs(tt.args)
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)

			var gotErr string
			if err := cmd.ExecuteContext(t.Context()); err != nil {
				gotErr = err.Error()
			}
			if gotErr != tt.wantErr {
				t.Errorf("got error %q, want %q", gotErr, tt.wantErr)
			}
			if gotReq != tt.wantReq {
				t.Errorf("got request %q, want %q", gotReq, tt.wantReq)
			}
			if out.String() != tt.wantOut {
				t.Errorf("got output %q, want %q", out.String(), tt.wantOut)
			}
		})
	}
}
