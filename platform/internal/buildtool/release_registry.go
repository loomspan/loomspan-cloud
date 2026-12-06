package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const registryMediaTypes = ociIndex + ", " + ociManifest

type workloadReleaseRegistry struct {
	origin, tokenURL, service, user, password string
	client                                    *http.Client
	executable                                string
}

func newWorkloadReleaseRegistry(user, password string) workloadReleaseRegistry {
	return workloadReleaseRegistry{
		origin: "https://ghcr.io", tokenURL: "https://ghcr.io/token", service: "ghcr.io",
		user: user, password: password, executable: "skopeo",
		client: &http.Client{
			Timeout: 25 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (registry workloadReleaseRegistry) verify(ctx context.Context, image releaseImage, version string, anonymous bool) (bool, error) {
	repository, digest, err := releaseRegistryReference(image.Reference)
	if err != nil {
		return false, err
	}
	token := ""
	if !anonymous && registry.tokenURL != "" {
		token, err = registry.accessToken(ctx, repository, false)
		if err != nil {
			return false, err
		}
	}
	index, missing, err := registry.manifest(ctx, repository, version, ociIndex, &token, anonymous)
	if err != nil || missing {
		return missing, err
	}
	if "sha256:"+digestBytes(index) != digest {
		return false, fmt.Errorf("version tag %s:%s differs from the approved image index", repository, version)
	}
	viaDigest, missing, err := registry.manifest(ctx, repository, digest, ociIndex, &token, anonymous)
	if err != nil {
		return false, err
	}
	if missing || digestBytes(viaDigest) != digestBytes(index) {
		return false, fmt.Errorf("approved image digest %s is unavailable or changed", image.Reference)
	}
	var indexDocument ociIndexDocument
	if err := json.Unmarshal(index, &indexDocument); err != nil {
		return false, fmt.Errorf("decode approved image index: %w", err)
	}
	if indexDocument.SchemaVersion != 2 || indexDocument.MediaType != ociIndex || len(indexDocument.Manifests) != len(workloadArchitectures) {
		return false, fmt.Errorf("approved image index %s does not have the required workload targets", digest)
	}
	observed := make(map[string]bool, len(workloadArchitectures))
	for _, manifest := range indexDocument.Manifests {
		if manifest.Platform == nil {
			return false, fmt.Errorf("approved image index %s has a platformless manifest", digest)
		}
		platform := manifest.Platform.OS + "/" + manifest.Platform.Architecture
		expected, exists := image.Platforms[platform]
		if !exists || observed[platform] || expected.ManifestDigest != manifest.Digest || manifest.MediaType != ociManifest {
			return false, fmt.Errorf("%s does not match the approved platform manifest", platform)
		}
		observed[platform] = true
		child, missing, err := registry.manifest(ctx, repository, manifest.Digest, ociManifest, &token, anonymous)
		if err != nil {
			return false, err
		}
		if missing || !matchesDescriptor(child, manifest) {
			return false, fmt.Errorf("approved platform manifest %s is unavailable or changed", manifest.Digest)
		}
		var document ociManifestDocument
		if err := json.Unmarshal(child, &document); err != nil {
			return false, fmt.Errorf("decode approved platform manifest: %w", err)
		}
		if document.Config.Digest != expected.ConfigDigest {
			return false, fmt.Errorf("%s does not match the approved config digest", platform)
		}
	}
	return false, nil
}

func releaseRegistryReference(reference string) (string, string, error) {
	name, digest, split := strings.Cut(strings.TrimPrefix(reference, publicWorkloads), "@")
	bare, sha := strings.CutPrefix(digest, "sha256:")
	if !strings.HasPrefix(reference, publicWorkloads) || !split || !sha || !sha256Hex.MatchString(bare) ||
		(name != backendImageName && name != engineImageName) {
		return "", "", fmt.Errorf("release image must name a canonical public workload repository and index digest")
	}
	return "loomspan/" + name, digest, nil
}

func (registry workloadReleaseRegistry) manifest(ctx context.Context, repository, locator, mediaType string, token *string, anonymous bool) ([]byte, bool, error) {
	address := registry.origin + "/v2/" + repository + "/manifests/" + url.PathEscape(locator)
	response, err := registry.requestManifest(ctx, address, *token)
	if err != nil {
		return nil, false, err
	}
	if response.StatusCode == http.StatusUnauthorized && anonymous && *token == "" {
		challenge := response.Header.Get("WWW-Authenticate")
		response.Body.Close()
		if err := registry.verifyChallenge(challenge, repository); err != nil {
			return nil, false, err
		}
		*token, err = registry.accessToken(ctx, repository, true)
		if err != nil {
			return nil, false, err
		}
		response, err = registry.requestManifest(ctx, address, *token)
		if err != nil {
			return nil, false, err
		}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, receiptLimit+1))
	if err != nil {
		return nil, false, err
	}
	if len(data) > receiptLimit {
		return nil, false, fmt.Errorf("registry response for %s:%s is oversized", repository, locator)
	}
	if response.StatusCode == http.StatusNotFound && confirmedManifestAbsence(data) {
		return nil, true, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("registry read %s:%s returned HTTP %d", repository, locator, response.StatusCode)
	}
	actualType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || actualType != mediaType {
		return nil, false, fmt.Errorf("registry response for %s:%s is not %s", repository, locator, mediaType)
	}
	if header := response.Header.Get("Docker-Content-Digest"); header != "" && header != "sha256:"+digestBytes(data) {
		return nil, false, fmt.Errorf("registry content-digest header disagrees with returned manifest")
	}
	return data, false, nil
}

func (registry workloadReleaseRegistry) requestManifest(ctx context.Context, endpoint, token string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", registryMediaTypes)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	return registry.client.Do(request)
}

func confirmedManifestAbsence(data []byte) bool {
	var result struct {
		Errors []struct{ Code string }
	}
	if json.Unmarshal(data, &result) != nil || len(result.Errors) == 0 {
		return false
	}
	for _, entry := range result.Errors {
		if entry.Code != "MANIFEST_UNKNOWN" && entry.Code != "NAME_UNKNOWN" {
			return false
		}
	}
	return true
}

func (registry workloadReleaseRegistry) verifyChallenge(challenge, repository string) error {
	raw, ok := strings.CutPrefix(challenge, "Bearer ")
	if !ok || registry.tokenURL == "" {
		return fmt.Errorf("registry supplied an unsupported authorization challenge")
	}
	expected := map[string]string{"realm": registry.tokenURL, "service": registry.service, "scope": "repository:" + repository + ":pull"}
	for _, item := range strings.Split(raw, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(item), "=")
		want, valid := expected[key]
		if !ok || !valid || value != strconv.Quote(want) {
			return fmt.Errorf("registry authorization challenge changed token audience or scope")
		}
		delete(expected, key)
	}
	// A registry can omit scope in the challenge. Request the exact configured
	// pull scope regardless of what the service advertises.
	delete(expected, "scope")
	if len(expected) != 0 {
		return fmt.Errorf("registry authorization challenge lacks token audience")
	}
	return nil
}

func (registry workloadReleaseRegistry) accessToken(ctx context.Context, repository string, anonymous bool) (string, error) {
	endpoint, err := url.Parse(registry.tokenURL)
	if err != nil {
		return "", err
	}
	query := url.Values{"service": {registry.service}, "scope": {"repository:" + repository + ":pull"}}
	endpoint.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return "", err
	}
	if !anonymous {
		request.SetBasicAuth(registry.user, registry.password)
	}
	response, err := registry.client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("registry token request for %s returned HTTP %d", repository, response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, receiptLimit+1))
	if err != nil {
		return "", err
	}
	var grant struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if len(data) > receiptLimit || json.Unmarshal(data, &grant) != nil {
		return "", fmt.Errorf("invalid registry token response")
	}
	if grant.Token == "" {
		grant.Token = grant.AccessToken
	}
	if grant.Token == "" || strings.ContainsAny(grant.Token, " \t\r\n") {
		return "", fmt.Errorf("registry token response lacks a usable scoped grant")
	}
	return grant.Token, nil
}

func (registry workloadReleaseRegistry) copy(ctx context.Context, image releaseImage, version, archive string) error {
	repository, _, err := releaseRegistryReference(image.Reference)
	if err != nil {
		return err
	}
	source, err := filepath.Abs(archive)
	if err != nil {
		return err
	}
	directory, err := os.MkdirTemp("", "loomspan-registry-credentials-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	origin, err := url.Parse(registry.origin)
	if err != nil {
		return err
	}
	auth := make(map[string]map[string]string)
	if registry.password != "" {
		auth[origin.Host] = map[string]string{"auth": base64.StdEncoding.EncodeToString([]byte(registry.user + ":" + registry.password))}
	}
	data, err := json.Marshal(map[string]any{"auths": auth})
	if err != nil {
		return err
	}
	authfile := filepath.Join(directory, "auth.json")
	if err := os.WriteFile(authfile, data, 0o600); err != nil {
		return err
	}
	args := []string{"copy", "--all", "--preserve-digests", "--authfile", authfile}
	if origin.Scheme == "http" {
		args = append(args, "--dest-tls-verify=false") // injected loopback rehearsal only
	}
	destination := "docker://" + origin.Host + "/" + repository + ":" + version
	args = append(args, "oci-archive:"+source, destination)
	command := exec.CommandContext(ctx, registry.executable, args...)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "GH_TOKEN", "GITHUB_TOKEN", "FRAMEWORK_READ_TOKEN", "REGISTRY_AUTH_FILE":
			continue
		}
		command.Env = append(command.Env, entry)
	}
	command.Env = append(command.Env, "REGISTRY_AUTH_FILE="+authfile)
	if err := command.Run(); err != nil {
		return fmt.Errorf("copy approved OCI archive to %s: %w", destination, err)
	}
	return nil
}
