package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestReleaseGitHubApprovalPaginationAndStorageRedirect(t *testing.T) {
	ctx := context.Background()
	tag := "v1.0.0-beta.11"
	sha, commit := strings.Repeat("a", 40), strings.Repeat("b", 40)
	receiptHash := strings.Repeat("c", 64)
	var calls int
	store := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "" {
			t.Errorf("storage redirected GitHub credential")
		}
		if request.URL.Path != "/download" {
			t.Errorf("unexpected storage path %s", request.URL.Path)
		}
		_, _ = response.Write([]byte("approved"))
	}))
	defer store.Close()
	var service *httptest.Server
	service = httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		calls++
		if request.Header.Get("Authorization") != "Bearer loopback-test-token" || request.Method != http.MethodGet {
			t.Errorf("unexpected authenticated request: %s %s", request.Method, request.URL.Path)
		}
		write := func(data any) { _, _ = response.Write(workloadFixtureJSON(t, data)) }
		switch request.URL.Path {
		case "/git/ref/tags/" + tag:
			write(map[string]any{"ref": "refs/tags/" + tag, "object": githubObject{"tag", sha}})
		case "/git/tags/" + sha:
			write(map[string]any{"tag": tag, "sha": sha, "object": githubObject{"commit", commit},
				"message": "Reviewed release\n\nCloud-Candidate-SHA256: " + receiptHash + "\nCloud-Candidate-Draft-ID: 81\n"})
		case "/releases":
			switch request.URL.Query().Get("page") {
			case "1":
				response.Header().Set("Link", "<"+service.URL+"/releases?page=2&per_page=50>; rel=\"next\"")
				write([]githubRelease{{ID: 1, Tag: "prior"}})
			case "2":
				write([]githubRelease{{ID: 2, Tag: tag}})
			default:
				t.Errorf("unexpected page %s", request.URL)
			}
		case "/releases/assets/42":
			if request.Header.Get("Accept") != "application/octet-stream" {
				t.Error("did not request binary asset bytes")
			}
			http.Redirect(response, request, store.URL+"/download", http.StatusFound)
		case "/releases/assets/43":
			http.Redirect(response, request, service.URL+"/credential-trap", http.StatusFound)
		default:
			t.Errorf("unexpected API path %s", request.URL.Path)
			http.NotFound(response, request)
		}
	}))
	defer service.Close()
	client := newGitHubReleaseClient("loopback-test-token")
	client.api = service.URL
	client.storageAllowed = func(target *url.URL) bool { return target.String() == store.URL+"/download" }
	approval, err := client.approval(ctx, tag)
	if err != nil || approval != (releaseApproval{tag, sha, commit, receiptHash, 81}) {
		t.Fatalf("parse approval: %+v, %v", approval, err)
	}
	release, err := client.find(ctx, tag)
	if err != nil || release.ID != 2 {
		t.Fatalf("paginated release: %+v, %v", release, err)
	}
	hash, err := client.assetDigest(ctx, githubAsset{ID: 42, Name: "fixture.zip", Size: 8})
	if err != nil || hash != "sha256:"+digestBytes([]byte("approved")) {
		t.Fatalf("redirected asset digest: %s, %v", hash, err)
	}
	if _, err := client.assetDigest(ctx, githubAsset{ID: 43, Name: "fixture.zip", Size: 8}); err == nil || calls != 6 {
		t.Fatalf("followed unapproved redirect: %d, %v", calls, err)
	}
}

func TestReleaseGitHubRejectsAmbiguousMetadata(t *testing.T) {
	tag := "v1.0.0-beta.11"
	hash := strings.Repeat("a", 64)
	for _, message := range []string{
		"Cloud-Candidate-SHA256: " + hash,
		"Cloud-Candidate-SHA256: " + hash + "\nCloud-Candidate-Draft-ID: 0",
		"Cloud-Candidate-SHA256: " + hash + "\nCloud-Candidate-SHA256: " + hash + "\nCloud-Candidate-Draft-ID: 1",
		"Cloud-Candidate-SHA256: " + hash + "\nCloud-Candidate-Draft-ID: 1\nCloud-Candidate-Draft-ID: 2",
	} {
		if _, err := parseReleaseApproval(tag, strings.Repeat("a", 40), strings.Repeat("b", 40), message); err == nil {
			t.Fatalf("accepted incomplete or ambiguous approval %q", message)
		}
	}
	for _, link := range []string{
		"<https://another.invalid/releases?page=2&per_page=50>; rel=\"next\"",
		"<https://api.github.com/repos/loomspan/loomspan-cloud/abc?page=2&per_page=50>; rel=\"next\"",
		"<https://api.github.com/repos/loomspan/loomspan-cloud/releases?page=3&per_page=50>; rel=\"next\"",
		"<https://api.github.com/repos/loomspan/loomspan-cloud/releases?page=2&page=3&per_page=50>; rel=\"next\"",
	} {
		if _, err := releaseNextPage(http.Header{"Link": {link}}, "https://api.github.com/repos/loomspan/loomspan-cloud/releases", 2, 50); err == nil {
			t.Fatalf("accepted unexpected pagination redirect %q", link)
		}
	}
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusBadGateway} {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(status) }))
		t.Cleanup(server.Close)
		client := newGitHubReleaseClient("loopback-test-token")
		client.api = server.URL
		if _, err := client.find(context.Background(), tag); err == nil {
			t.Errorf("treated HTTP %d as a missing release", status)
		}
	}
}

func TestReleaseGitHubDownloadsOnlyReceiptFiles(t *testing.T) {
	state, directory := publisherFixture(t)
	candidate := state.candidate
	for _, name := range []string{candidate.Backend.Archive, candidate.Engine.Archive, workloadReceiptName, engineProofName} {
		data := []byte("multi-file staging fixture")
		writeBundleFixture(t, filepath.Join(directory, name), data)
		candidate.Files = append(candidate.Files, releaseFile{name, int64(len(data)), digestBytes(data)})
	}
	approved := state.approved
	approved.CandidateSHA256 = digestBytes(candidate.bytes())
	body := make(map[string][]byte)
	assets := make([]githubAsset, 0, len(candidate.Files)+1)
	add := func(name string, data []byte) {
		id := int64(1 + len(assets))
		key := "/releases/assets/" + formatFixtureID(id)
		body[key] = data
		assets = append(assets, githubAsset{ID: id, Name: name, Size: int64(len(data)), State: "uploaded", Digest: "sha256:" + digestBytes(data)})
	}
	add(candidateReceiptName, candidate.bytes())
	for _, record := range candidate.Files {
		add(record.Name, readBundleFixture(t, filepath.Join(directory, record.Name)))
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/releases/" + formatFixtureID(approved.StagingID):
			_, _ = w.Write(workloadFixtureJSON(t, githubRelease{ID: approved.StagingID, Tag: "cloud-candidate-" + candidate.CloudVersion, Draft: true, Commit: candidate.CloudCommit}))
		case "/releases/" + formatFixtureID(approved.StagingID) + "/assets":
			_, _ = w.Write(workloadFixtureJSON(t, assets))
		default:
			if data, exists := body[request.URL.Path]; exists {
				_, _ = w.Write(data)
				return
			}
			http.NotFound(w, request)
		}
	}))
	defer server.Close()
	client := newGitHubReleaseClient("loopback-test-token")
	client.api = server.URL
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out := t.TempDir()
	if err := client.downloadCandidate(ctx, approved, candidate.CloudVersion, out); err != nil {
		t.Fatal(err)
	}
	if err := verifyFlatFiles(out, stagingNames(candidate.CloudVersion)); err != nil {
		t.Fatal(err)
	}
	approved.CandidateSHA256 = strings.Repeat("0", 64)
	if err := client.downloadCandidate(ctx, approved, candidate.CloudVersion, t.TempDir()); err == nil {
		t.Fatal("accepted staging receipt from a different approved candidate")
	}
}

func formatFixtureID(id int64) string { return strconv.FormatInt(id, 10) }
