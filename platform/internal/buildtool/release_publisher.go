package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type releaseApproval struct {
	Tag, Object, Commit, CandidateSHA256 string
	StagingID                            int64
}

type releaseDestination interface {
	approval(context.Context, string) (releaseApproval, error)
	find(context.Context, string) (githubRelease, error)
	assets(context.Context, int64) ([]githubAsset, error)
	assetDigest(context.Context, githubAsset) (string, error)
	createDraft(context.Context, releaseCandidate, string) error
	upload(context.Context, int64, string, releaseFile, string) error
	deleteStarter(context.Context, int64) error
	publish(context.Context, int64) error
}

type imageDestination interface {
	verify(context.Context, releaseImage, string, bool) (bool, error)
	copy(context.Context, releaseImage, string, string) error
}

type cloudPublisher struct {
	releases releaseDestination
	images   imageDestination
}

type publicationState struct {
	release githubRelease
	assets  map[string]githubAsset
}

func runPublishCloud(args []string) error {
	flags := flag.NewFlagSet("publish-cloud", flag.ContinueOnError)
	tag := flags.String("expected-tag", "", "exact protected Cloud release tag")
	eventObject := flags.String("event-object", "", "object from the push event")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *tag == "" || !gitCommit.MatchString(*eventObject) {
		return fmt.Errorf("publish-cloud requires an exact tag and push-event object")
	}
	if os.Getenv("GITHUB_EVENT_NAME") != "push" || os.Getenv("GITHUB_REPOSITORY") != githubCloudRepository ||
		os.Getenv("GITHUB_REF") != "refs/tags/"+*tag {
		return fmt.Errorf("production publication requires a tag push in the canonical Cloud workflow")
	}
	paths, err := resolveProjectPaths()
	if err != nil {
		return err
	}
	source, err := readCandidateSource(paths, *tag)
	if err != nil {
		return err
	}
	ref, err := commandOutput(paths.repository, nil, "git", "rev-parse", "--verify", "refs/tags/"+*tag+"^{tag}")
	if err != nil {
		return fmt.Errorf("resolve checked-out annotated tag: %w", err)
	}
	ref = strings.TrimSpace(ref)
	// GitHub can identify an annotated push by its peeled commit. In both cases
	// we verify the checked-out tag object and its direct commit against live Git.
	if *eventObject != ref && *eventObject != source.commit {
		return fmt.Errorf("push event does not match the checked-out tag object or commit")
	}
	token, actor := os.Getenv("GH_TOKEN"), os.Getenv("GITHUB_ACTOR")
	if token == "" || actor == "" {
		return fmt.Errorf("publication requires the protected workflow token and actor")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Minute)
	defer cancel()
	github := newGitHubReleaseClient(token)
	approved, err := github.approval(ctx, *tag)
	if err != nil {
		return err
	}
	if approved.Object != ref || approved.Commit != source.commit {
		return fmt.Errorf("live approval does not match the checked-out tag object and Cloud source")
	}
	stage, err := os.MkdirTemp("", "loomspan-approved-release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := github.downloadCandidate(ctx, approved, source.version, stage); err != nil {
		return err
	}
	candidate, digest, err := verifyReleaseCandidate(paths, source, stage)
	if err != nil {
		return err
	}
	if digest != approved.CandidateSHA256 {
		return fmt.Errorf("staged receipt SHA-256 does not match the approved tag")
	}
	registry := newWorkloadReleaseRegistry(actor, token)
	publisher := cloudPublisher{github, registry}
	return publisher.promote(ctx, approved, candidate, stage)
}

func (publisher cloudPublisher) promote(ctx context.Context, approved releaseApproval, candidate releaseCandidate, directory string) error {
	if !gitCommit.MatchString(approved.Object) || approved.StagingID <= 0 || candidate.Tag != approved.Tag ||
		candidate.CloudCommit != approved.Commit || digestBytes(candidate.bytes()) != approved.CandidateSHA256 {
		return fmt.Errorf("candidate and release approval disagree")
	}
	if err := publisher.confirmApproval(ctx, approved); err != nil {
		return err
	}
	assets := candidate.assets()
	if len(assets) != 7 {
		return fmt.Errorf("approved candidate lacks the fixed release asset inventory")
	}
	notes := candidate.notes(approved.CandidateSHA256)
	state, err := publisher.inspect(ctx, approved, candidate, assets, notes)
	if err != nil {
		return err
	}
	images := []releaseImage{candidate.Backend, candidate.Engine}
	missing := make([]bool, len(images))
	for index, image := range images {
		missing[index], err = publisher.images.verify(ctx, image, candidate.CloudVersion, false)
		if err != nil {
			return err
		}
	}
	if state.release.ID != 0 && !state.release.Draft {
		if len(state.assets) != len(assets) || missing[0] || missing[1] {
			return fmt.Errorf("published prerelease is missing approved assets or images")
		}
		return publisher.verifyPublicImages(ctx, images, candidate.CloudVersion)
	}

	// Serialize the production writer by version in Actions. Recheck the
	// immutable approval again after all reads before claiming the draft.
	if err := publisher.confirmApproval(ctx, approved); err != nil {
		return err
	}
	if state.release.ID == 0 {
		writeErr := publisher.releases.createDraft(ctx, candidate, notes)
		state, err = publisher.inspect(ctx, approved, candidate, assets, notes)
		if err != nil {
			return errors.Join(writeErr, err)
		}
		if state.release.ID == 0 || !state.release.Draft {
			return errors.Join(writeErr, fmt.Errorf("approved prerelease draft was not confirmed"))
		}
	}
	draftID := state.release.ID
	for index, image := range images {
		if !missing[index] {
			continue
		}
		if err := publisher.confirmApproval(ctx, approved); err != nil {
			return err
		}
		absent, err := publisher.images.verify(ctx, image, candidate.CloudVersion, false)
		if err != nil {
			return err
		}
		if absent {
			copyErr := publisher.images.copy(ctx, image, candidate.CloudVersion, filepath.Join(directory, image.Archive))
			absent, err = publisher.images.verify(ctx, image, candidate.CloudVersion, false)
			if err != nil || absent {
				return errors.Join(copyErr, err, fmt.Errorf("promoted image %s could not be confirmed", image.Reference))
			}
		}
	}
	if err := publisher.verifyPublicImages(ctx, images, candidate.CloudVersion); err != nil {
		return err
	}

	for _, asset := range assets {
		if err := publisher.confirmApproval(ctx, approved); err != nil {
			return err
		}
		state, err = publisher.inspect(ctx, approved, candidate, assets, notes)
		if err != nil {
			return err
		}
		if state.release.ID != draftID || !state.release.Draft {
			return fmt.Errorf("approved prerelease draft changed during upload")
		}
		if err := publisher.ensureAsset(ctx, state, candidate, approved, asset, directory); err != nil {
			return err
		}
	}
	if err := publisher.verifyPublicImages(ctx, images, candidate.CloudVersion); err != nil {
		return err
	}
	state, err = publisher.inspect(ctx, approved, candidate, assets, notes)
	if err != nil {
		return err
	}
	if state.release.ID != draftID || !state.release.Draft || len(state.assets) != len(assets) {
		return fmt.Errorf("approved prerelease draft is incomplete or changed")
	}
	for _, asset := range state.assets {
		if asset.State != "uploaded" {
			return fmt.Errorf("release asset %s is not uploaded", asset.Name)
		}
	}
	if err := publisher.confirmApproval(ctx, approved); err != nil {
		return err
	}
	writeErr := publisher.releases.publish(ctx, draftID)
	state, err = publisher.inspect(ctx, approved, candidate, assets, notes)
	if err != nil {
		return errors.Join(writeErr, err)
	}
	if state.release.ID != draftID || state.release.Draft || len(state.assets) != len(assets) {
		return errors.Join(writeErr, fmt.Errorf("final publication did not confirm the complete approved prerelease"))
	}
	fmt.Printf("Verified published Cloud prerelease %s (release %d)\n", approved.Tag, draftID)
	return nil
}

func (publisher cloudPublisher) verifyPublicImages(ctx context.Context, images []releaseImage, version string) error {
	for _, image := range images {
		missing, err := publisher.images.verify(ctx, image, version, true)
		if err != nil {
			return err
		}
		if missing {
			return fmt.Errorf("approved image %s is unavailable anonymously", image.Reference)
		}
	}
	return nil
}

func (publisher cloudPublisher) confirmApproval(ctx context.Context, expected releaseApproval) error {
	actual, err := publisher.releases.approval(ctx, expected.Tag)
	if err != nil {
		return err
	}
	if actual != expected {
		return fmt.Errorf("protected Cloud tag %s changed before publication", expected.Tag)
	}
	return nil
}

func (publisher cloudPublisher) ensureAsset(ctx context.Context, state publicationState, candidate releaseCandidate, approval releaseApproval, file releaseFile, directory string) error {
	const attempts = 2
	draftID := state.release.ID
	for attempt := 0; attempt < attempts; attempt++ {
		asset, exists := state.assets[file.Name]
		if exists && asset.State == "uploaded" {
			return nil
		}
		if exists {
			// Only a zero-byte starter labeled during this candidate's upload can be
			// repaired. Re-read its exact ID from the same private draft first.
			fresh, err := publisher.inspect(ctx, approval, candidate, candidate.assets(), candidate.notes(approval.CandidateSHA256))
			if err != nil {
				return err
			}
			if !fresh.release.Draft || fresh.release.ID != draftID || fresh.assets[file.Name] != asset {
				return fmt.Errorf("release asset %s starter changed while repairing it", file.Name)
			}
			deleteErr := publisher.releases.deleteStarter(ctx, asset.ID)
			state, err = publisher.inspect(ctx, approval, candidate, candidate.assets(), candidate.notes(approval.CandidateSHA256))
			if err != nil || state.release.ID != draftID || !state.release.Draft || state.assets[file.Name].ID != 0 {
				return errors.Join(deleteErr, err, fmt.Errorf("starter removal for %s could not be confirmed", file.Name))
			}
		}
		label := uploadCandidateLabel(file.Name, approval.CandidateSHA256)
		filename := filepath.Join(directory, file.Name)
		if actual, err := inspectReleaseFile(directory, file.Name); err != nil || actual != file {
			return errors.Join(err, fmt.Errorf("asset %s changed after candidate verification", file.Name))
		}
		uploadErr := publisher.releases.upload(ctx, draftID, filename, file, label)
		var err error
		state, err = publisher.inspect(ctx, approval, candidate, candidate.assets(), candidate.notes(approval.CandidateSHA256))
		if err != nil || state.release.ID != draftID || !state.release.Draft {
			return errors.Join(uploadErr, err, fmt.Errorf("asset %s upload could not be confirmed", file.Name))
		}
		if state.assets[file.Name].State == "uploaded" {
			return nil
		}
		if state.assets[file.Name].State != "starter" {
			return errors.Join(uploadErr, fmt.Errorf("asset %s is still absent after upload", file.Name))
		}
	}
	return fmt.Errorf("asset %s remains incomplete, retry with the same approved candidate", file.Name)
}

func uploadCandidateLabel(name, digest string) string {
	// GitHub displays the label in place of the filename on the release page.
	return name + " (candidate SHA-256 " + digest + ")"
}

func (publisher cloudPublisher) inspect(ctx context.Context, approved releaseApproval, candidate releaseCandidate, assets []releaseFile, notes string) (publicationState, error) {
	current, err := publisher.releases.find(ctx, candidate.Tag)
	if err != nil {
		return publicationState{}, err
	}
	state := publicationState{current, make(map[string]githubAsset)}
	if current.ID == 0 {
		return state, nil
	}
	// The approved annotated tag binds the commit. GitHub ignores the release's
	// target_commitish when its tag already exists.
	if current.ID <= 0 || current.ID == approved.StagingID || current.Tag != candidate.Tag || current.Name != candidate.Tag ||
		!current.Prerelease || current.Body != notes || (!current.Draft && !current.Immutable) {
		return publicationState{}, fmt.Errorf("existing release %s disagrees with the approved immutable prerelease", candidate.Tag)
	}
	actual, err := publisher.releases.assets(ctx, current.ID)
	if err != nil {
		return publicationState{}, err
	}
	expected := make(map[string]releaseFile, len(assets))
	seen := make(map[int64]bool, len(assets))
	for _, file := range assets {
		expected[file.Name] = file
	}
	for _, asset := range actual {
		record, exists := expected[asset.Name]
		if !exists || asset.ID <= 0 || seen[asset.ID] || state.assets[asset.Name].ID != 0 {
			return publicationState{}, fmt.Errorf("duplicate or unexpected release asset %q", asset.Name)
		}
		seen[asset.ID] = true
		state.assets[asset.Name] = asset
		if current.Draft && asset.State == "starter" && asset.Size == 0 && asset.Digest == "" && asset.Label == uploadCandidateLabel(record.Name, approved.CandidateSHA256) {
			continue
		}
		if asset.Size != record.Size || asset.State != "uploaded" {
			return publicationState{}, fmt.Errorf("release asset %s state or size differs from the approved file", asset.Name)
		}
		digest := asset.Digest
		if digest == "" {
			digest, err = publisher.releases.assetDigest(ctx, asset)
			if err != nil {
				return publicationState{}, err
			}
		}
		if digest != "sha256:"+record.SHA256 {
			return publicationState{}, fmt.Errorf("release asset %s digest differs from the approved file", asset.Name)
		}
	}
	return state, nil
}

func parseReleaseApproval(tag, object, commit, message string) (releaseApproval, error) {
	approval := releaseApproval{Tag: tag, Object: object, Commit: commit}
	for _, line := range strings.Split(message, "\n") {
		switch {
		case strings.HasPrefix(line, "Cloud-Candidate-SHA256:"):
			value := strings.TrimPrefix(line, "Cloud-Candidate-SHA256: ")
			if approval.CandidateSHA256 != "" || !sha256Hex.MatchString(value) {
				return releaseApproval{}, fmt.Errorf("annotated tag needs one exact Cloud-Candidate-SHA256")
			}
			approval.CandidateSHA256 = value
		case strings.HasPrefix(line, "Cloud-Candidate-Draft-ID:"):
			value := strings.TrimPrefix(line, "Cloud-Candidate-Draft-ID: ")
			id, err := strconv.ParseInt(value, 10, 64)
			if approval.StagingID != 0 || err != nil || id <= 0 || strconv.FormatInt(id, 10) != value {
				return releaseApproval{}, fmt.Errorf("annotated tag needs one exact Cloud-Candidate-Draft-ID")
			}
			approval.StagingID = id
		}
	}
	if approval.CandidateSHA256 == "" || approval.StagingID == 0 || !gitCommit.MatchString(object) || !gitCommit.MatchString(commit) {
		return releaseApproval{}, fmt.Errorf("annotated tag does not bind a complete release candidate")
	}
	return approval, nil
}
