package resolution

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"testing"

	"go.wpm.so/cli/pkg/api"
	"go.wpm.so/cli/pkg/pm/registry"
	"go.wpm.so/cli/pkg/pm/signatures"
	"go.wpm.so/cli/pkg/pm/wpmjson"
	"go.wpm.so/cli/pkg/pm/wpmjson/manifest"
	"go.wpm.so/cli/pkg/pm/wpmjson/types"
)

// rootPinCases lists a version that the root pins, a version of the same package
// that a dependency asks for, and whether the resolver reports a downgrade.
var rootPinCases = []struct {
	root, asked string
	downgrade   bool
}{
	{"2.0.0", "1.0.0", false},
	{"1.0.0", "2.0.0", true},
	{"1.2.10", "1.2.9", false},
	{"1.2.9", "1.2.10", true},
	{"1.10.0", "1.9.0", false},
	{"1.9.0", "1.10.0", true},
	{"2.0.0", "2.0.0-rc.1", false},
	{"2.0.0-rc.1", "2.0.0", true},
	{"2.0.0-beta.1", "2.0.0-alpha.1", false},
	{"2.0.0-alpha.1", "2.0.0-beta.1", true},
	{"2.0.0-rc.2", "2.0.0-rc.1", false},
	{"2.0.0-rc.1", "2.0.0-rc.2", true},
	{"2.0.1-rc.1", "2.0.0", false},
	{"2.0.0", "2.0.1-rc.1", true},
	{"1.0.1", "1.0.1-0", false},
	{"1.0.1-0", "1.0.1", true},
	{"1.0.1-1", "1.0.1-0", false},
	{"1.0.1-0", "1.0.1-1", true},

	{"4.6.5+2", "4.6.5", false},
	{"4.6.5", "4.6.5+2", true},
	{"4.6.5+0", "4.6.5", false},
	{"4.6.5", "4.6.5+0", true},
	{"4.6.5+10", "4.6.5+9", false},
	{"4.6.5+9", "4.6.5+10", true},
	{"4.6.5+2.1", "4.6.5+2", false},
	{"4.6.5+2", "4.6.5+2.1", true},
	{"4.6.5+2", "4.6.5-rc.1", false},
	{"4.6.5-rc.1", "4.6.5+2", true},
	{"4.6.6", "4.6.5+2", false},
	{"4.6.5+2", "4.6.6", true},
	{"4.6.6-beta.1", "4.6.5+2", false},
	{"4.6.5+2", "4.6.6-beta.1", true},
	{"4.6.6-beta.1+1", "4.6.6-beta.1", false},
	{"4.6.6-beta.1", "4.6.6-beta.1+1", true},
}

func TestResolveConflictWithRootPin(t *testing.T) {
	for _, tt := range rootPinCases {
		config := wpmjson.New()
		config.Dependencies = &types.Dependencies{"akismet": tt.root}
		request := dependencyRequest{name: "akismet", version: tt.asked, requestor: "jetpack"}

		err := New(config, nil, nil).resolveConflict(request, Node{Name: "akismet", Version: tt.root})
		if _, ok := errors.AsType[*ResolutionError](err); ok != tt.downgrade || !ok && err != nil {
			t.Errorf("root pins %s, a dependency asks for %s: got error %v, want a downgrade error: %v", tt.root, tt.asked, err, tt.downgrade)
		}
	}
}

// signedRegistry serves manifests with a valid signature. packages maps
// "name@version" to the dependencies of that version.
type signedRegistry struct {
	registry.Client
	key      *ecdsa.PrivateKey
	packages map[string]types.Dependencies
}

func (r signedRegistry) GetKeysJson(context.Context) (signatures.Keys, error) {
	der, err := x509.MarshalPKIXPublicKey(&r.key.PublicKey)
	if err != nil {
		return nil, err
	}
	var keys signatures.Keys
	err = json.Unmarshal(fmt.Appendf(nil, `[{"type": "ECDSA_SHA_256", "keyid": "test", "pubkey": %q}]`, base64.StdEncoding.EncodeToString(der)), &keys)
	return keys, err
}

func (r signedRegistry) GetPackageManifest(_ context.Context, name, version string) (*manifest.Package, error) {
	dependencies, ok := r.packages[name+"@"+version]
	if !ok {
		return nil, &api.HTTPError{StatusCode: 404}
	}
	pkg := &manifest.Package{Name: name, Version: version, Type: types.TypePlugin}
	pkg.Dist.Digest = "sha256:" + name

	message := name + ":" + version + ":" + pkg.Dist.Digest
	if len(dependencies) > 0 {
		pkg.Dependencies = &dependencies
		var canonical string
		// A package of these tests has at most one dependency.
		for dependency, pinned := range dependencies {
			canonical = fmt.Sprintf(`{%q:%q}`, dependency, pinned)
		}
		digest := sha256.Sum256([]byte(canonical))
		message += ":" + base64.StdEncoding.EncodeToString(digest[:])
	}
	hash := sha256.Sum256([]byte(message))
	signature, err := ecdsa.SignASN1(rand.Reader, r.key, hash[:])
	if err != nil {
		return nil, err
	}
	pkg.Dist.Signatures = []manifest.Signature{{KeyID: "test", Sig: base64.StdEncoding.EncodeToString(signature)}}
	return pkg, nil
}

type noProgress struct{}

func (noProgress) StartProgressIndicator(io.Writer) {}
func (noProgress) StopProgressIndicator()           {}
func (noProgress) Stream(io.Writer, string)         {}

// TestResolveWithRootPin resolves a project that pins akismet and depends on
// jetpack, which asks for another version of akismet.
func TestResolveWithRootPin(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range rootPinCases {
		client := signedRegistry{key: key, packages: map[string]types.Dependencies{
			"akismet@" + tt.root:  nil,
			"akismet@" + tt.asked: nil,
			"jetpack@1.0.0":       {"akismet": tt.asked},
		}}
		config := wpmjson.New()
		config.Dependencies = &types.Dependencies{"akismet": tt.root, "jetpack": "1.0.0"}

		resolved, err := New(config, nil, client).Resolve(t.Context(), noProgress{}, io.Discard)
		if tt.downgrade {
			if _, ok := errors.AsType[*ResolutionError](err); !ok {
				t.Errorf("root pins %s, jetpack asks for %s: got %v, want a downgrade error", tt.root, tt.asked, err)
			}
			continue
		}
		if err != nil || resolved["akismet"].Version != tt.root || resolved["jetpack"].Version != "1.0.0" || len(resolved) != 2 {
			t.Errorf("root pins %s, jetpack asks for %s: got %v, error %v, want akismet at the pinned version", tt.root, tt.asked, resolved, err)
		}
	}
}

// TestResolveConflictWithoutRootPin checks that two versions of a package are a
// conflict if the root does not pin it.
func TestResolveConflictWithoutRootPin(t *testing.T) {
	for _, versions := range [][2]string{{"4.6.5", "4.6.5+2"}, {"4.6.5+2", "4.6.5"}, {"1.0.0", "2.0.0"}, {"2.0.0", "1.0.0"}} {
		request := dependencyRequest{name: "akismet", version: versions[1], requestor: "jetpack"}
		err := New(wpmjson.New(), nil, nil).resolveConflict(request, Node{Name: "akismet", Version: versions[0]})
		if _, ok := errors.AsType[*ResolutionError](err); !ok {
			t.Errorf("resolved %s, asked for %s: got %v, want a conflict", versions[0], versions[1], err)
		}
	}
}
