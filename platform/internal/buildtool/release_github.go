package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const githubCloudRepository = "loomspan/loomspan-cloud"

type githubRelease struct {
	ID         int64  `json:"id"`
	Tag        string `json:"tag_name"`
	Name       string `json:"name"`
	Commit     string `json:"target_commitish"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Immutable  bool   `json:"immutable"`
}

type githubAsset struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Label  string `json:"label"`
	State  string `json:"state"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

type githubObject struct {
	Type string `json:"type"`
	SHA  string `json:"sha"`
}

type githubReleaseClient struct {
	api, uploads, token string
	client              *http.Client
	storageAllowed      func(*url.URL) bool
}

func newGitHubReleaseClient(token string) githubReleaseClient {
	return githubReleaseClient{
		api:     "https://api.github.com/repos/" + githubCloudRepository,
		uploads: "https://uploads.github.com/repos/" + githubCloudRepository,
		token:   token,
		client: &http.Client{
			Timeout: 12 * time.Minute,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		storageAllowed: func(target *url.URL) bool {
			if target.Scheme != "https" || target.User != nil || target.Port() != "" || target.Fragment != "" {
				return false
			}
			switch target.Host {
			case "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
				return true
			default:
				return false
			}
		},
	}
}

func (github githubReleaseClient) send(ctx context.Context, method, endpoint, accept, content string, body io.Reader, size int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	if size >= 0 {
		req.ContentLength = size
	}
	req.Header.Set("Authorization", "Bearer "+github.token)
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if content != "" {
		req.Header.Set("Content-Type", content)
	}
	return github.client.Do(req)
}

func (github githubReleaseClient) readJSON(ctx context.Context, endpoint string, result any) (http.Header, error) {
	response, err := github.send(ctx, http.MethodGet, github.api+endpoint, "application/vnd.github+json", "", nil, 0)
	if err != nil {
		return nil, fmt.Errorf("GitHub read %s: %w", endpoint, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub read %s returned HTTP %d", endpoint, response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, receiptLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > receiptLimit {
		return nil, fmt.Errorf("GitHub response for %s is oversized", endpoint)
	}
	if err := json.Unmarshal(data, result); err != nil {
		return nil, fmt.Errorf("decode GitHub response for %s: %w", endpoint, err)
	}
	return response.Header, nil
}

func (github githubReleaseClient) writeJSON(ctx context.Context, method, endpoint string, body map[string]any, status int) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	response, err := github.send(ctx, method, github.api+endpoint, "application/vnd.github+json", "application/json", bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != status {
		return fmt.Errorf("GitHub %s %s returned HTTP %d", method, endpoint, response.StatusCode)
	}
	return nil
}

func (github githubReleaseClient) approval(ctx context.Context, tag string) (releaseApproval, error) {
	var ref struct {
		Name   string       `json:"ref"`
		Object githubObject `json:"object"`
	}
	if _, err := github.readJSON(ctx, "/git/ref/tags/"+url.PathEscape(tag), &ref); err != nil {
		return releaseApproval{}, err
	}
	if ref.Name != "refs/tags/"+tag || ref.Object.Type != "tag" || !gitCommit.MatchString(ref.Object.SHA) {
		return releaseApproval{}, fmt.Errorf("GitHub ref is not the exact annotated Cloud tag")
	}
	var object struct {
		Tag     string       `json:"tag"`
		SHA     string       `json:"sha"`
		Message string       `json:"message"`
		Object  githubObject `json:"object"`
	}
	if _, err := github.readJSON(ctx, "/git/tags/"+ref.Object.SHA, &object); err != nil {
		return releaseApproval{}, err
	}
	if object.Tag != tag || object.SHA != ref.Object.SHA || object.Object.Type != "commit" {
		return releaseApproval{}, fmt.Errorf("GitHub tag object does not match the Cloud ref and direct commit")
	}
	return parseReleaseApproval(tag, object.SHA, object.Object.SHA, object.Message)
}

func releasePages[T any](ctx context.Context, github githubReleaseClient, endpoint string) ([]T, error) {
	const pageSize = 50
	var values []T
	for page := 1; page <= 100; page++ {
		var batch []T
		address := fmt.Sprintf("%s?per_page=%d&page=%d", endpoint, pageSize, page)
		headers, err := github.readJSON(ctx, address, &batch)
		if err != nil {
			return nil, err
		}
		if batch == nil || len(batch) > pageSize {
			return nil, fmt.Errorf("GitHub pagination for %s returned an invalid page", endpoint)
		}
		values = append(values, batch...)
		next, err := releaseNextPage(headers, github.api+endpoint, page+1, pageSize)
		if err != nil {
			return nil, err
		}
		if !next {
			return values, nil
		}
		if len(batch) == 0 {
			return nil, fmt.Errorf("GitHub pagination for %s returned an empty page with a successor", endpoint)
		}
	}
	return nil, fmt.Errorf("GitHub pagination for %s exceeded page limit", endpoint)
}

func releaseNextPage(headers http.Header, endpoint string, nextPage, pageSize int) (bool, error) {
	expected, _ := url.Parse(endpoint)
	var next bool
	for _, header := range headers.Values("Link") {
		for _, part := range strings.Split(header, ",") {
			link, relation, found := strings.Cut(strings.TrimSpace(part), ";")
			rel := strings.TrimSpace(relation)
			if !found || !strings.HasPrefix(link, "<") || !strings.HasSuffix(link, ">") || !strings.HasPrefix(rel, "rel=\"") || !strings.HasSuffix(rel, "\"") {
				return false, fmt.Errorf("invalid GitHub pagination header")
			}
			if rel != "rel=\"next\"" {
				continue
			}
			u, err := url.Parse(link[1 : len(link)-1])
			if next || err != nil || u.User != nil || u.Fragment != "" || u.Scheme != expected.Scheme || u.Host != expected.Host {
				return false, fmt.Errorf("invalid GitHub pagination successor")
			}
			// GitHub can canonicalize /repos/OWNER/NAME to /repositories/ID.
			if u.Path != expected.Path && !githubRepositoryPageAlias(u.Path, expected.Path) {
				return false, fmt.Errorf("GitHub pagination successor changes endpoint")
			}
			query := u.Query()
			if len(query) != 2 || len(query["page"]) != 1 || len(query["per_page"]) != 1 ||
				query.Get("page") != strconv.Itoa(nextPage) || query.Get("per_page") != strconv.Itoa(pageSize) {
				return false, fmt.Errorf("invalid GitHub pagination page or size")
			}
			next = true
		}
	}
	return next, nil
}

func githubRepositoryPageAlias(observed, expected string) bool {
	prefix := "/repos/" + githubCloudRepository
	if !strings.HasPrefix(expected, prefix+"/") {
		return false
	}
	alias, ok := strings.CutPrefix(observed, "/repositories/")
	if !ok {
		return false
	}
	id, suffix, found := strings.Cut(alias, "/")
	number, err := strconv.ParseInt(id, 10, 64)
	return found && err == nil && number > 0 && "/"+suffix == strings.TrimPrefix(expected, prefix)
}

func (github githubReleaseClient) find(ctx context.Context, tag string) (githubRelease, error) {
	releases, err := releasePages[githubRelease](ctx, github, "/releases")
	if err != nil {
		return githubRelease{}, err
	}
	var match githubRelease
	for _, release := range releases {
		if release.Tag != tag {
			continue
		}
		if release.ID <= 0 || match.ID != 0 {
			return githubRelease{}, fmt.Errorf("ambiguous release listing for %s", tag)
		}
		match = release
	}
	return match, nil
}

func (github githubReleaseClient) assets(ctx context.Context, release int64) ([]githubAsset, error) {
	if release <= 0 {
		return nil, fmt.Errorf("expected a positive release ID")
	}
	return releasePages[githubAsset](ctx, github, fmt.Sprintf("/releases/%d/assets", release))
}

func (github githubReleaseClient) createDraft(ctx context.Context, candidate releaseCandidate, notes string) error {
	return github.writeJSON(ctx, http.MethodPost, "/releases", map[string]any{
		"tag_name": candidate.Tag, "target_commitish": candidate.CloudCommit, "name": candidate.Tag,
		"body": notes, "draft": true, "prerelease": true, "make_latest": "false",
	}, http.StatusCreated)
}

func (github githubReleaseClient) publish(ctx context.Context, release int64) error {
	return github.writeJSON(ctx, http.MethodPatch, fmt.Sprintf("/releases/%d", release),
		map[string]any{"draft": false, "prerelease": true, "make_latest": "false"}, http.StatusOK)
}

func (github githubReleaseClient) upload(ctx context.Context, release int64, filename string, expected releaseFile, label string) error {
	file, err := openRegularInput(filename)
	if err != nil {
		return err
	}
	defer file.Close()
	query := url.Values{"name": {expected.Name}, "label": {label}}
	address := fmt.Sprintf("%s/releases/%d/assets?%s", github.uploads, release, query.Encode())
	response, err := github.send(ctx, http.MethodPost, address, "application/vnd.github+json",
		"application/octet-stream", file, expected.Size)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		return fmt.Errorf("GitHub upload %s returned HTTP %d", expected.Name, response.StatusCode)
	}
	return nil
}

func (github githubReleaseClient) deleteStarter(ctx context.Context, asset int64) error {
	response, err := github.send(ctx, http.MethodDelete, fmt.Sprintf("%s/releases/assets/%d", github.api, asset),
		"application/vnd.github+json", "", nil, 0)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("GitHub starter deletion returned HTTP %d", response.StatusCode)
	}
	return nil
}

func (github githubReleaseClient) assetBody(ctx context.Context, asset githubAsset) (io.ReadCloser, error) {
	if asset.ID <= 0 || asset.Size <= 0 || asset.Size >= releaseAssetLimit {
		return nil, fmt.Errorf("invalid GitHub asset identity or size")
	}
	address := fmt.Sprintf("%s/releases/assets/%d", github.api, asset.ID)
	response, err := github.send(ctx, http.MethodGet, address, "application/octet-stream", "", nil, 0)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusFound {
		target, urlErr := response.Location()
		response.Body.Close()
		if urlErr != nil || !github.storageAllowed(target) {
			return nil, fmt.Errorf("GitHub asset %s redirected outside the allowed storage origins", asset.Name)
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("construct storage request for %s", asset.Name)
		}
		response, err = github.client.Do(request)
		if err != nil {
			// The storage request URL can contain a signed grant.
			return nil, fmt.Errorf("download redirected GitHub asset %s failed", asset.Name)
		}
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("download GitHub asset %s returned HTTP %d", asset.Name, response.StatusCode)
	}
	return response.Body, nil
}

func (github githubReleaseClient) assetDigest(ctx context.Context, asset githubAsset) (string, error) {
	body, err := github.assetBody(ctx, asset)
	if err != nil {
		return "", err
	}
	defer body.Close()
	limited := &io.LimitedReader{R: body, N: asset.Size + 1}
	digest, err := hashReader(limited)
	if err != nil {
		return "", err
	}
	if limited.N != 1 {
		return "", fmt.Errorf("downloaded GitHub asset %s has the wrong size", asset.Name)
	}
	return "sha256:" + digest, nil
}

func (github githubReleaseClient) downloadCandidate(ctx context.Context, approved releaseApproval, version, directory string) error {
	var stage githubRelease
	if _, err := github.readJSON(ctx, fmt.Sprintf("/releases/%d", approved.StagingID), &stage); err != nil {
		return err
	}
	if stage.ID != approved.StagingID || !stage.Draft || stage.Tag != "cloud-candidate-"+version || stage.Commit != approved.Commit {
		return fmt.Errorf("approved staging ID does not name the unpublished Cloud candidate draft")
	}
	assets, err := github.assets(ctx, stage.ID)
	if err != nil {
		return err
	}
	expected := make(map[string]bool)
	for _, name := range stagingNames(version) {
		expected[name] = true
	}
	indexed := make(map[string]githubAsset, len(expected))
	seenIDs := make(map[int64]bool, len(expected))
	for _, asset := range assets {
		if !expected[asset.Name] || indexed[asset.Name].ID != 0 || seenIDs[asset.ID] || asset.ID <= 0 ||
			asset.State != "uploaded" || asset.Size <= 0 || asset.Size >= releaseAssetLimit {
			return fmt.Errorf("duplicate, unexpected, or invalid staging asset %q", asset.Name)
		}
		indexed[asset.Name] = asset
		seenIDs[asset.ID] = true
	}
	if len(indexed) != len(expected) {
		return fmt.Errorf("staging draft is missing approved assets")
	}
	receiptAsset := indexed[candidateReceiptName]
	if receiptAsset.Size > receiptLimit {
		return fmt.Errorf("staging candidate receipt is oversized")
	}
	if err := github.downloadFile(ctx, receiptAsset, releaseFile{candidateReceiptName, receiptAsset.Size, approved.CandidateSHA256}, directory); err != nil {
		return err
	}
	receipt, err := readReleaseMetadata(filepath.Join(directory, candidateReceiptName))
	if err != nil {
		return err
	}
	var candidate releaseCandidate
	if err := decodeReleaseJSON(receipt, &candidate); err != nil {
		return err
	}
	if candidate.Tag != approved.Tag || candidate.CloudVersion != version || candidate.CloudCommit != approved.Commit || len(candidate.Files) != len(indexed)-1 {
		return fmt.Errorf("staged receipt disagrees with the approved Cloud tag, commit, or inventory")
	}
	for _, record := range candidate.Files {
		asset := indexed[record.Name]
		if asset.ID == 0 || record.Name == candidateReceiptName || record.Size != asset.Size || !sha256Hex.MatchString(record.SHA256) {
			return fmt.Errorf("staging asset %q disagrees with the approved receipt", record.Name)
		}
		delete(indexed, record.Name)
		if err := github.downloadFile(ctx, asset, record, directory); err != nil {
			return err
		}
	}
	return nil
}

func (github githubReleaseClient) downloadFile(ctx context.Context, asset githubAsset, record releaseFile, directory string) error {
	if asset.Digest != "" && asset.Digest != "sha256:"+record.SHA256 {
		return fmt.Errorf("staging asset %s metadata digest differs from the approved file", record.Name)
	}
	body, err := github.assetBody(ctx, asset)
	if err != nil {
		return err
	}
	defer body.Close()
	filename := filepath.Join(directory, record.Name)
	file, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	size, copyErr := io.Copy(file, io.LimitReader(body, record.Size+1))
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		return fmt.Errorf("stage downloaded file %s: copy=%v close=%v", record.Name, copyErr, closeErr)
	}
	if size != record.Size {
		return fmt.Errorf("staging asset %s download length differs from the approved file", record.Name)
	}
	hash, err := hashFile(filename)
	if err != nil {
		return err
	}
	if hash != record.SHA256 {
		return fmt.Errorf("staging asset %s download digest differs from the approved file", record.Name)
	}
	return nil
}
