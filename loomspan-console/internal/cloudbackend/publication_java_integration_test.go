package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/testissuer"
)

func TestPublishRealJavaIntegration(t *testing.T) {
	jar := os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_STAGE_ENGINE_JAR to the packaged pinned engine JAR")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "java_publication")
	tls := makeStageTLS(t)
	peer, logDir := launchStageJava(t, ctx, jar, tls)
	backend := New()
	backend.proxy.expectedVersion = stageFrameworkVersion(t)
	engine := tls.client(t, peer, backend.proxy.expectedVersion)
	initial, err := engine.Probe(ctx, consoleKey(stageKey))
	if err != nil {
		t.Fatalf("authenticate original Java instance: %v", err)
	}
	t.Logf("original JVM had %d namespace observations", len(initial.Namespaces))
	source := func(ctx context.Context, _ *slog.Logger, update podUpdate) {
		pod := publicationPod("java-fixture", false)
		update(map[string]EnginePod{pod.UID: pod}, true)
		<-ctx.Done()
	}
	setStageObserver(backend, engine, source)
	issuer, root := newRESTIssuer(t), t.TempDir()
	base, _ := stageSQLBackend(t, ctx, backend, fixture, root, issuer)
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	namespace := createStageApplication(t, ctx, base, bearer, "sales")
	var original EngineIdentity
	eventually(t, "eligible Java instance with no installed version for the new application", func() bool {
		target, ok := backend.PlacementTarget()
		if ok {
			original = target.Identity
		}
		current := backend.EngineObservations().Current
		return ok && current != nil && !slices.ContainsFunc(current.Instance.Namespaces, func(row applicationclient.NamespacePublication) bool {
			return row.Namespace == namespace && row.PublicationVersion != nil
		})
	})
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("testdata", "staging", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	sample := stageZIPEntries(t, namespace, []stageEntry{
		{"SKILL.md", strings.Replace(read("SKILL.md"), "APPLICATION_NAMESPACE", namespace, 1)},
		{"loomspan/execution.yaml", read("execution.yaml")},
		{"loomspan/skills/echo-authored.yaml", read("echo-authored.yaml")},
	})
	stage := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), bearer, bytes.NewReader(sample))).revision(t, "completed")
	if !stage.Validation.EngineReport.Valid {
		t.Fatalf("real Java did not validate the sample: %+v", stage.Validation.EngineReport)
	}
	post := publicationCall(ctx, http.MethodPost, base, namespace, bearer, stage.RevisionID)
	receipt := post.receipt(t, 200, publicationSucceeded)
	get := publicationCall(ctx, http.MethodGet, base, namespace, bearer, receipt.RequestID)
	get.receipt(t, 200, publicationSucceeded)
	if !bytes.Equal(post.body, get.body) {
		t.Fatalf("actual Java POST / GET differ: %s / %s", post.body, get.body)
	}
	confirmed, err := backend.CurrentConfirmedPublication(ctx, namespace)
	if err != nil || confirmed.Version != receipt.TargetVersion || confirmed.RevisionID != stage.RevisionID || confirmed.Digest != sha256.Sum256(sample) {
		t.Fatalf("actual Java durable current = %+v, %v", confirmed, err)
	}
	retained, err := (packStore{root}).read(namespace, confirmed.Digest)
	if err != nil || !bytes.Equal(retained, sample) {
		t.Fatalf("actual Java retained ZIP differs: %v", err)
	}
	eventually(t, "routing refresh observes Java's installed version on the same Pod/JVM", func() bool {
		current := backend.EngineObservations().Current
		return current != nil && current.Pod.UID == original.PodUID && current.Instance.InstanceID == original.InstanceID &&
			slices.ContainsFunc(current.Instance.Namespaces, func(row applicationclient.NamespacePublication) bool {
				return matchesJavaPublication(row, namespace, confirmed.Version)
			})
	})
	eventually(t, "two Java Validate exchanges and exactly one Install", func() bool {
		return javaValidateCalls(logDir) == 2 && javaInstallCalls(logDir) == 1
	})
	publicationCall(ctx, http.MethodPost, base, namespace, bearer, stage.RevisionID).
		want(t, 200, "already_published", "This revision is already published.")
	if javaValidateCalls(logDir) != 2 || javaInstallCalls(logDir) != 1 {
		t.Fatal("no-op called Java")
	}
	t.Logf("confirmed %s version %s for request %s and retained original ZIP SHA-256 %x", namespace,
		receipt.TargetVersion, receipt.RequestID, confirmed.Digest)
}

func matchesJavaPublication(row applicationclient.NamespacePublication, namespace, version string) bool {
	return row.Namespace == namespace && row.PublicationVersion != nil && *row.PublicationVersion == version &&
		row.TracePersistencePolicy == "ONERROR"
}

func javaInstallCalls(dir string) int {
	logs, _ := filepath.Glob(filepath.Join(dir, "access_log*"))
	count := 0
	for _, name := range logs {
		data, _ := os.ReadFile(name)
		count += bytes.Count(data, []byte("POST /internal/v1/publish "))
	}
	return count
}
