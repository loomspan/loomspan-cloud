package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

type releaseMemory struct {
	approved                                                                                releaseApproval
	current                                                                                 githubRelease
	files                                                                                   map[string]githubAsset
	observed                                                                                map[string]string
	journal                                                                                 []string
	preflight                                                                               []string
	denyPublic                                                                              bool
	stopAfterCopy, stopAfterAsset, lostDraft, lostUpload, lostPublish, failPublish, starter bool
	nextAsset                                                                               int64
	candidate                                                                               releaseCandidate
	replaceApprovalAt                                                                       int
	approvalReads                                                                           int
}

func publisherFixture(t *testing.T) (*releaseMemory, string) {
	t.Helper()
	directory := t.TempDir()
	product := "1.0.0-beta.11"
	names := append(publicReleaseArchives(product), candidateChecksums)
	candidate := releaseCandidate{
		SchemaVersion: 1, CloudCommit: strings.Repeat("a", 40), CloudVersion: product, Tag: "v" + product,
		FrameworkCommit: strings.Repeat("b", 40), FrameworkVersion: "1.0.0-beta.10-SNAPSHOT", StarterSHA256: strings.Repeat("c", 64),
		Backend:     releaseImage{Reference: publicWorkloads + backendImageName + "@sha256:" + strings.Repeat("d", 64), Archive: backendImageName + ".oci.tar"},
		Engine:      releaseImage{Reference: publicWorkloads + engineImageName + "@sha256:" + strings.Repeat("e", 64), Archive: engineImageName + ".oci.tar"},
		Unnotarized: consoleReleaseAssets(product)[2:],
	}
	for _, name := range names {
		data := []byte("full fixture file " + name)
		writeBundleFixture(t, filepath.Join(directory, name), data)
		candidate.Files = append(candidate.Files, releaseFile{name, int64(len(data)), digestBytes(data)})
	}
	approved := releaseApproval{candidate.Tag, strings.Repeat("9", 40), candidate.CloudCommit, digestBytes(candidate.bytes()), 12}
	return &releaseMemory{approved: approved, files: map[string]githubAsset{}, observed: map[string]string{},
		candidate: candidate, nextAsset: 40}, directory
}

func TestReleasePublisherResumesExactPartialRelease(t *testing.T) {
	state, directory := publisherFixture(t)
	state.stopAfterCopy = true
	ctx := context.Background()
	publisher := cloudPublisher{state, state}
	if err := publisher.promote(ctx, state.approved, state.candidate, directory); err == nil {
		t.Fatal("expected interrupted image promotion")
	}
	if !slices.Equal(state.preflight[:4], []string{"approval", "release", "backend", "engine"}) {
		t.Fatalf("preflight ordering: %v", state.preflight)
	}
	if !slices.Equal(state.journal, []string{"draft", "copy backend"}) || state.current.ID == 0 {
		t.Fatalf("partial image state: %v", state.journal)
	}
	draft, backend := state.current.ID, state.observed[state.candidate.Backend.Reference]
	state.stopAfterAsset = true
	if err := publisher.promote(ctx, state.approved, state.candidate, directory); err == nil {
		t.Fatal("expected interruption after an asset upload")
	}
	first := state.files[state.candidate.assets()[0].Name]
	if first.ID == 0 || len(state.files) != 1 {
		t.Fatalf("partial archive state: %+v", state.files)
	}
	if err := publisher.promote(ctx, state.approved, state.candidate, directory); err != nil {
		t.Fatal(err)
	}
	for _, record := range state.candidate.assets() {
		asset := state.files[record.Name]
		if asset.Size != record.Size || asset.Digest != "sha256:"+record.SHA256 {
			t.Fatalf("lost exact matching file %+v", record)
		}
	}
	if state.current.Draft || state.current.ID != draft || state.observed[state.candidate.Backend.Reference] != backend ||
		state.files[first.Name] != first || len(state.journal) != 11 {
		t.Fatalf("completed retry did not preserve draft, image and asset identities: %v", state.journal)
	}
	t.Logf("retry preserved fixture draft %d and first asset %d; ordered writes %v", draft, first.ID, state.journal)
	before := slices.Clone(state.journal)
	if err := publisher.promote(ctx, state.approved, state.candidate, directory); err != nil || !reflect.DeepEqual(before, state.journal) {
		t.Fatalf("exact completed retry must be read-only: %v, %v", state.journal, err)
	}
}

func TestReleasePublisherUsesAnnotatedTargetForAnExistingTag(t *testing.T) {
	state, directory := publisherFixture(t)
	state.setDraft(state.candidate, state.approved)
	// GitHub's target_commitish is only a tag-creation hint. The tag already exists.
	state.current.Commit = "main"
	publisher := cloudPublisher{state, state}
	if err := publisher.promote(t.Context(), state.approved, state.candidate, directory); err != nil {
		t.Fatal(err)
	}
	if state.current.ID != 25 || state.current.Draft || slices.Contains(state.journal, "draft") {
		t.Fatalf("existing approved draft was not resumed: %v", state.journal)
	}
	writes := len(state.journal)
	if err := publisher.promote(t.Context(), state.approved, state.candidate, directory); err != nil || len(state.journal) != writes {
		t.Fatalf("exact retry of the published tag is not read-only: %v, %v", state.journal, err)
	}
}

func TestReleasePublisherConflictsFailBeforeWrites(t *testing.T) {
	for _, test := range []struct {
		name  string
		alter func(*releaseMemory, *releaseCandidate, *releaseApproval)
	}{
		{"new archive receipt", func(_ *releaseMemory, c *releaseCandidate, _ *releaseApproval) {
			c.Files[0].SHA256 = strings.Repeat("f", 64)
		}},
		{"new image receipt", func(_ *releaseMemory, c *releaseCandidate, _ *releaseApproval) { c.Engine.Reference += "different" }},
		{"different Cloud commit", func(_ *releaseMemory, c *releaseCandidate, _ *releaseApproval) {
			c.CloudCommit = strings.Repeat("d", 40)
		}},
		{"different Framework version", func(_ *releaseMemory, c *releaseCandidate, _ *releaseApproval) { c.FrameworkVersion = "2.0.0" }},
		{"changed tag object", func(_ *releaseMemory, _ *releaseCandidate, a *releaseApproval) { a.Object = strings.Repeat("e", 40) }},
		{"stale staging ID", func(_ *releaseMemory, _ *releaseCandidate, a *releaseApproval) { a.StagingID++ }},
		{"image tag conflict", func(s *releaseMemory, c *releaseCandidate, _ *releaseApproval) {
			s.observed[c.Engine.Reference] = "sha256:different"
		}},
		{"asset digest differs", func(s *releaseMemory, c *releaseCandidate, a *releaseApproval) {
			s.setDraft(*c, *a)
			f := c.assets()[0]
			s.files[f.Name] = githubAsset{ID: 19, Name: f.Name, State: "uploaded", Size: f.Size, Digest: "sha256:different"}
		}},
		{"asset size differs", func(s *releaseMemory, c *releaseCandidate, a *releaseApproval) {
			s.setDraft(*c, *a)
			f := c.assets()[0]
			s.files[f.Name] = githubAsset{ID: 19, Name: f.Name, State: "uploaded", Size: 1, Digest: "sha256:" + f.SHA256}
		}},
		{"foreign starter", func(s *releaseMemory, c *releaseCandidate, a *releaseApproval) {
			s.setDraft(*c, *a)
			f := c.assets()[0]
			s.files[f.Name] = githubAsset{ID: 19, Name: f.Name, State: "starter"}
		}},
		{"owned nonzero starter", func(s *releaseMemory, c *releaseCandidate, a *releaseApproval) {
			s.setDraft(*c, *a)
			f := c.assets()[0]
			s.files[f.Name] = githubAsset{ID: 19, Name: f.Name, Label: uploadCandidateLabel(f.Name, a.CandidateSHA256), State: "starter", Size: 1}
		}},
		{"unexpected remote asset", func(s *releaseMemory, c *releaseCandidate, a *releaseApproval) {
			s.setDraft(*c, *a)
			s.files["foreign"] = githubAsset{ID: 19, Name: "foreign", State: "uploaded"}
		}},
		{"changed release notes", func(s *releaseMemory, c *releaseCandidate, a *releaseApproval) {
			s.setDraft(*c, *a)
			s.current.Body += "other approval"
		}},
		{"conflicting existing published release", func(s *releaseMemory, c *releaseCandidate, a *releaseApproval) {
			s.setDraft(*c, *a)
			s.current.Draft = false
			s.current.Immutable = false
		}},
		{"tag changed after preflight", func(s *releaseMemory, _ *releaseCandidate, _ *releaseApproval) { s.replaceApprovalAt = 2 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, directory := publisherFixture(t)
			candidate, approval := state.candidate, state.approved
			candidate.Files = slices.Clone(candidate.Files)
			test.alter(state, &candidate, &approval)
			if err := (cloudPublisher{state, state}).promote(context.Background(), approval, candidate, directory); err == nil || len(state.journal) != 0 {
				t.Fatalf("conflict wrote state: %v, %v", state.journal, err)
			}
		})
	}
}

func TestReleasePublisherAmbiguousWriteAndAnonymousRefusal(t *testing.T) {
	ctx := context.Background()
	t.Run("recover owned starter and lost responses", func(t *testing.T) {
		state, directory := publisherFixture(t)
		state.lostDraft, state.starter, state.lostUpload, state.lostPublish = true, true, true, true
		if err := (cloudPublisher{state, state}).promote(ctx, state.approved, state.candidate, directory); err != nil {
			t.Fatal(err)
		}
		start := slices.Index(state.journal, "starter")
		if start < 0 || state.journal[start+1] != "delete starter" || !strings.HasPrefix(state.journal[start+2], "upload ") || state.current.Draft {
			t.Fatalf("missing bounded starter recovery: %v", state.journal)
		}
	})
	t.Run("anonymous access blocks uploads", func(t *testing.T) {
		state, directory := publisherFixture(t)
		state.denyPublic = true
		err := (cloudPublisher{state, state}).promote(ctx, state.approved, state.candidate, directory)
		if err == nil || !state.current.Draft || len(state.files) != 0 || len(state.journal) != 3 {
			t.Fatalf("private resources advanced release: %v, %v", state.journal, err)
		}
	})
	t.Run("failed final update preserves exact draft", func(t *testing.T) {
		state, directory := publisherFixture(t)
		state.failPublish = true
		if err := (cloudPublisher{state, state}).promote(ctx, state.approved, state.candidate, directory); err == nil || !state.current.Draft || len(state.files) != 7 {
			t.Fatalf("update failure did not leave exact complete draft: %v", err)
		}
		files := len(state.journal)
		if err := (cloudPublisher{state, state}).promote(ctx, state.approved, state.candidate, directory); err != nil || !slices.Equal(state.journal[files:], []string{"publish"}) {
			t.Fatalf("retry rewrote draft or artifacts: %v, %v", state.journal, err)
		}
	})
}

func TestReleasePublisherOverlappingDifferentApprovals(t *testing.T) {
	state, directory := publisherFixture(t)
	competing := state.approved
	competing.Object = strings.Repeat("8", 40)
	boundary := &approvalOverlap{releaseMemory: state, waiting: make(chan struct{}), start: make(chan struct{})}
	results := make(chan error, 2)
	for _, approval := range []releaseApproval{state.approved, competing} {
		go func() {
			results <- (cloudPublisher{boundary, state}).promote(context.Background(), approval, state.candidate, directory)
		}()
	}
	<-boundary.waiting
	close(boundary.start)
	first, second := <-results, <-results
	if (first == nil) == (second == nil) || state.current.Draft || len(state.files) != 7 || len(state.journal) != 11 {
		t.Fatalf("overlap did not preserve only approved state: %v %v %v", first, second, state.journal)
	}
}

type approvalOverlap struct {
	*releaseMemory
	mutex          sync.Mutex
	calls          int
	waiting, start chan struct{}
}

func (fixture *approvalOverlap) approval(_ context.Context, _ string) (releaseApproval, error) {
	fixture.mutex.Lock()
	fixture.calls++
	count := fixture.calls
	if count == 2 {
		close(fixture.waiting)
	}
	fixture.mutex.Unlock()
	if count <= 2 {
		<-fixture.start
	}
	return fixture.approved, nil
}

func (s *releaseMemory) approval(context.Context, string) (releaseApproval, error) {
	s.preflight = append(s.preflight, "approval")
	s.approvalReads++
	approval := s.approved
	if s.replaceApprovalAt == s.approvalReads {
		approval.Object = strings.Repeat("7", 40)
	}
	return approval, nil
}

func (s *releaseMemory) find(context.Context, string) (githubRelease, error) {
	s.preflight = append(s.preflight, "release")
	return s.current, nil
}

func (s *releaseMemory) assets(context.Context, int64) ([]githubAsset, error) {
	assets := make([]githubAsset, 0, len(s.files))
	for _, f := range s.files {
		assets = append(assets, f)
	}
	return assets, nil
}

func (s *releaseMemory) assetDigest(_ context.Context, asset githubAsset) (string, error) {
	return asset.Digest, nil
}

func (s *releaseMemory) setDraft(c releaseCandidate, a releaseApproval) {
	s.current = githubRelease{ID: 25, Tag: c.Tag, Name: c.Tag, Commit: c.CloudCommit, Body: c.notes(a.CandidateSHA256), Draft: true, Prerelease: true}
}

func (s *releaseMemory) createDraft(_ context.Context, c releaseCandidate, _ string) error {
	s.journal = append(s.journal, "draft")
	s.setDraft(c, s.approved)
	if s.lostDraft {
		return errors.New("draft committed but response lost")
	}
	return nil
}

func (s *releaseMemory) upload(_ context.Context, _ int64, filename string, f releaseFile, label string) error {
	data, err := os.ReadFile(filename)
	if err != nil || digestBytes(data) != f.SHA256 || int64(len(data)) != f.Size {
		return fmt.Errorf("unexpected upload bytes")
	}
	s.nextAsset++
	if s.starter {
		s.starter = false
		s.files[f.Name] = githubAsset{ID: s.nextAsset, Name: f.Name, Label: label, State: "starter"}
		s.journal = append(s.journal, "starter")
		return errors.New("502 upload intermediary error")
	}
	if s.stopAfterAsset && len(s.files) == 1 {
		s.stopAfterAsset = false
		return errors.New("fixture stopped after first asset")
	}
	s.files[f.Name] = githubAsset{ID: s.nextAsset, Name: f.Name, Label: label, State: "uploaded", Size: f.Size, Digest: "sha256:" + f.SHA256}
	s.journal = append(s.journal, "upload "+f.Name)
	if s.lostUpload {
		s.lostUpload = false
		return errors.New("upload committed but response lost")
	}
	return nil
}

func (s *releaseMemory) deleteStarter(_ context.Context, id int64) error {
	for name, f := range s.files {
		if f.ID == id && f.State == "starter" && f.Size == 0 {
			delete(s.files, name)
			s.journal = append(s.journal, "delete starter")
			return nil
		}
	}
	return fmt.Errorf("unknown starter")
}

func (s *releaseMemory) publish(context.Context, int64) error {
	if s.failPublish {
		s.failPublish = false
		return errors.New("fixture final update refused")
	}
	s.journal = append(s.journal, "publish")
	s.current.Draft = false
	s.current.Immutable = true
	if s.lostPublish {
		return errors.New("publication committed but response lost")
	}
	return nil
}

func (s *releaseMemory) verify(_ context.Context, image releaseImage, _ string, anonymous bool) (bool, error) {
	short := "engine"
	if image.Reference == s.candidate.Backend.Reference {
		short = "backend"
	}
	s.preflight = append(s.preflight, short)
	if anonymous && s.denyPublic {
		return false, errors.New("anonymous access denied")
	}
	value, exists := s.observed[image.Reference]
	if exists && value != image.Reference {
		return false, fmt.Errorf("conflicting image tag")
	}
	return !exists, nil
}

func (s *releaseMemory) copy(_ context.Context, image releaseImage, _ string, _ string) error {
	short := "engine"
	if image.Reference == s.candidate.Backend.Reference {
		short = "backend"
	}
	if s.stopAfterCopy && short == "engine" {
		s.stopAfterCopy = false
		return errors.New("fixture stopped after backend image")
	}
	s.journal = append(s.journal, "copy "+short)
	s.observed[image.Reference] = image.Reference
	return nil
}
