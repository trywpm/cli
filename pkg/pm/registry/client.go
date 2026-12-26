package registry

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"go.wpm.so/cli/pkg/api"
	"go.wpm.so/cli/pkg/pm/signatures"
	"go.wpm.so/cli/pkg/pm/wpmjson/manifest"
)

const (
	MaxReadmeSize = 100 * 1024 // 100KiB

	maxManifestSize        = 256 * 1024 // 256KB
	contentTypeOctetStream = "application/octet-stream"
)

type client struct {
	api *api.Client
}

// Client is a client used to communicate with a wpm distribution
// registry
type Client interface {
	Whoami(ctx context.Context, token string) (string, error)
	GetKeysJson(ctx context.Context) (signatures.Keys, error)
	DownloadTarball(ctx context.Context, url string) (io.ReadCloser, error)
	PutPackage(ctx context.Context, data *manifest.Package, readme string, tarball io.Reader) error
	GetPackageManifest(ctx context.Context, packageName, versionOrTag string) (*manifest.Package, error)
	AddDistTag(ctx context.Context, packageName, tag, version string) error
	ListDistTags(ctx context.Context, packageName string) (map[string]string, error)
	RemoveDistTag(ctx context.Context, packageName, tag string) error
}

var _ Client = &client{}

// New returns a new client for the wpm registry
func New(host, authToken, userAgent, cacheDir string, colorize bool, out io.Writer) (Client, error) {
	apiClient, err := api.New(api.Options{
		Host:        host,
		AuthToken:   authToken,
		UserAgent:   userAgent,
		Log:         out,
		LogColorize: colorize,
		CacheDir:    cacheDir,
	})
	if err != nil {
		return nil, err
	}

	return &client{api: apiClient}, nil
}

// PutPackage uploads a package to the registry. The body is the manifest and
// the readme, each prefixed with its length as a big-endian uint32, then the
// tarball up to the end of the body.
func (c *client) PutPackage(ctx context.Context, data *manifest.Package, readme string, tarball io.Reader) error {
	manifestBytes, err := json.Marshal(data)
	if err != nil {
		return err
	}

	manifestLen := len(manifestBytes)
	if manifestLen > maxManifestSize {
		return fmt.Errorf("manifest size exceeds %d bytes, refusing to continue", maxManifestSize)
	}

	readme = strings.ToValidUTF8(readme, "")
	readmeLen := len(readme)
	if readmeLen > MaxReadmeSize {
		return fmt.Errorf("readme size exceeds %d bytes, refusing to continue", MaxReadmeSize)
	}

	header := binary.BigEndian.AppendUint32(nil, uint32(manifestLen))
	header = append(header, manifestBytes...)
	header = binary.BigEndian.AppendUint32(header, uint32(readmeLen))
	header = append(header, readme...)

	return c.api.Do(
		ctx,
		http.MethodPut,
		"/"+data.Name+"/"+data.Version,
		io.MultiReader(bytes.NewReader(header), tarball),
		nil,
		api.WithHeader(api.HeaderContentType, contentTypeOctetStream),
		api.WithContentLength(int64(len(header))+data.Dist.PackedSize),
	)
}

type distTagRequest struct {
	Version string `json:"version"`
}

// AddDistTag sets a distribution tag to point at a specific package version in the registry.
func (c *client) AddDistTag(ctx context.Context, packageName, tag, version string) error {
	body, err := json.Marshal(distTagRequest{Version: version})
	if err != nil {
		return err
	}

	return c.api.Do(
		ctx,
		http.MethodPut,
		"/-/dist-tags/"+packageName+"/"+tag,
		bytes.NewReader(body),
		nil,
	)
}

// ListDistTags returns the version each distribution tag of a package points at.
func (c *client) ListDistTags(ctx context.Context, packageName string) (map[string]string, error) {
	var doc struct {
		DistTags map[string]string `json:"dist-tags"`
	}

	if err := c.api.Do(ctx, http.MethodGet, "/"+packageName, nil, &doc); err != nil {
		return nil, err
	}

	return doc.DistTags, nil
}

// RemoveDistTag removes a distribution tag from a package in the registry.
func (c *client) RemoveDistTag(ctx context.Context, packageName, tag string) error {
	return c.api.Do(ctx, http.MethodDelete, "/-/dist-tags/"+packageName+"/"+tag, nil, nil)
}

// GetPackageManifest retrieves a package manifest from the registry
func (c *client) GetPackageManifest(ctx context.Context, packageName, versionOrTag string) (*manifest.Package, error) {
	var pkg *manifest.Package

	if versionOrTag == "" {
		versionOrTag = "latest"
	}

	err := c.api.Do(
		ctx,
		http.MethodGet,
		"/"+packageName+"/"+versionOrTag,
		nil,
		&pkg,
		api.WithHeader(api.HeaderAccept, api.MediaTypeManifestV1),
	)
	if err != nil {
		return nil, err
	}

	return pkg, nil
}

// DownloadTarball downloads a package tarball from the registry
func (c *client) DownloadTarball(ctx context.Context, url string) (io.ReadCloser, error) {
	return c.api.Stream(
		ctx,
		http.MethodGet,
		url,
		nil,
		api.WithHeader(api.HeaderAccept, contentTypeOctetStream),
		api.WithHeader(api.HeaderAcceptEncoding, "identity"),
	)
}

// Whoami validates the provided token and returns the associated username
func (c *client) Whoami(ctx context.Context, token string) (string, error) {
	var response string

	opts := []api.RequestOption{}
	if token != "" {
		opts = append(opts, api.WithHeader(api.HeaderAuthorization, "Bearer "+token))
	}

	if err := c.api.Do(ctx, http.MethodGet, "/-/whoami", nil, &response, opts...); err != nil {
		return "", err
	}

	return response, nil
}

// GetKeysJson retrieves the public keys from the registry
func (c *client) GetKeysJson(ctx context.Context) (signatures.Keys, error) {
	var keys signatures.Keys

	err := c.api.Do(
		ctx,
		http.MethodGet,
		"/keys.json",
		nil,
		&keys,
	)
	if err != nil {
		return nil, err
	}

	return keys, nil
}
