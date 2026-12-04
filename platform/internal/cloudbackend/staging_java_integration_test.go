package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/xml"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func stageJavaLauncher() string {
	launcher := "java"
	if home := os.Getenv("JAVA_HOME"); home != "" {
		launcher = filepath.Join(home, "bin", "java")
		if runtime.GOOS == "windows" {
			launcher += ".exe"
		}
	}
	return launcher
}

func launchStageJava(t *testing.T, ctx context.Context, jar string, tls stageFixtureTLS, traceRoot string, jvmArgs ...string) (string, string, func()) {
	t.Helper()
	return launchStageJavaApplication(t, ctx, jar, tls, traceRoot, true, jvmArgs...)
}

func launchStageJavaApplication(t *testing.T, ctx context.Context, jar string, tls stageFixtureTLS, traceRoot string,
	milestoneFixture bool, jvmArgs ...string,
) (string, string, func()) {
	t.Helper()
	if !filepath.IsAbs(jar) {
		t.Fatal("LOOMSPAN_TEST_STAGE_ENGINE_JAR must be an absolute path")
	}
	dir := t.TempDir()
	if traceRoot == "" {
		traceRoot = filepath.Join(dir, "traces")
	}
	tls.writeServerPEM(t, dir)
	fileURI := func(name string) string {
		path := filepath.ToSlash(filepath.Join(dir, name))
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		return (&url.URL{Scheme: "file", Path: path}).String()
	}
	logPath := filepath.Join(dir, "java.log")
	log, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	runCtx, stop := context.WithCancel(ctx)
	args := append(slices.Clone(jvmArgs), "-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8")
	if milestoneFixture {
		loaderPath := copyStageFixtureClasses(t, filepath.Dir(jar), dir)
		args = append(args, "-Dloader.path="+loaderPath, "-cp", jar,
			"org.springframework.boot.loader.launch.PropertiesLauncher",
			"--spring.profiles.active=k3s,milestone-fixture",
			"--spring.main.sources=ai.loomspan.cloud.engine.fixture.MilestoneExecutorConfiguration")
	} else {
		args = append(args, "-jar", jar, "--spring.profiles.active=k3s")
	}
	cmd := exec.CommandContext(runCtx, stageJavaLauncher(), append(args,
		"--server.address=127.0.0.1", "--server.port=0",
		"--LOOMSPAN_ENGINE_CERTIFICATE="+fileURI("server.pem"), "--LOOMSPAN_ENGINE_PRIVATE_KEY="+fileURI("server.key"),
		"--LOOMSPAN_ENGINE_TRUST_CERTIFICATE="+fileURI("ca.pem"), "--LOOMSPAN_CONSOLE_API_KEY="+stageKey,
		"--loomspan.execution-trace.directory="+traceRoot,
		"--server.tomcat.basedir="+dir, "--server.tomcat.accesslog.enabled=true", "--server.tomcat.accesslog.directory="+dir,
		"--server.tomcat.accesslog.pattern=%m %U %s", "--server.tomcat.accesslog.buffered=false")...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, log, log
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(strings.ToUpper(entry), "=")
		if !strings.HasPrefix(name, "LOOMSPAN_") && !strings.HasPrefix(name, "SPRING_") &&
			name != "JAVA_TOOL_OPTIONS" && name != "JDK_JAVA_OPTIONS" && name != "_JAVA_OPTIONS" {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	if err := cmd.Start(); err != nil {
		stop()
		t.Fatalf("start pinned Java fixture: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	stopAndWait := sync.OnceFunc(func() { stop(); <-done })
	t.Cleanup(stopAndWait)
	port := regexp.MustCompile("Tomcat started on port ([0-9]+)")
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		out, _ := os.ReadFile(logPath)
		if match := port.FindSubmatch(out); len(match) == 2 {
			t.Logf("Pinned Java wrapper started on loopback port %s", match[1])
			return "https://127.0.0.1:" + string(match[1]), dir, stopAndWait
		}
		select {
		case err := <-done:
			done <- err
			out, _ = os.ReadFile(logPath)
			t.Fatalf("Java fixture exited before startup: %v\n%s", err, out)
		case <-time.After(100 * time.Millisecond):
		}
	}
	out, _ := os.ReadFile(logPath)
	t.Fatalf("Java fixture did not start:\n%s", out)
	return "", "", nil
}

func copyStageFixtureClasses(t *testing.T, target, dir string) string {
	t.Helper()
	fixturePackage := filepath.Join("ai", "loomspan", "cloud", "engine", "fixture")
	classes, err := filepath.Glob(filepath.Join(target, "test-classes", fixturePackage, "Milestone*.class"))
	if err != nil || len(classes) == 0 {
		t.Fatal("the pinned wrapper build must supply the compiled MilestoneExecutorConfiguration")
	}
	// Exclude the other tests' Spring application configurations from component scanning.
	loader := filepath.Join(dir, "fixture-classes")
	destination := filepath.Join(loader, fixturePackage)
	if err := os.MkdirAll(destination, 0700); err != nil {
		t.Fatal(err)
	}
	for _, class := range classes {
		data, err := os.ReadFile(class)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(destination, filepath.Base(class)), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return loader
}

func stageSQLBackend(t *testing.T, ctx context.Context, backend *Backend, fixture cloudconfig.Postgres, packRoot string, issuer *restIssuer) (string, func()) {
	t.Helper()
	address, stop := serveFixture(t, ctx, backend, fixture, StartupDependencies{
		IssuerTransport: issuer.server.Client().Transport, PackRoot: packRoot,
	}, slog.New(slog.DiscardHandler), issuer.url)
	waitForStatus(t, ctx, address, http.StatusOK)
	return strings.TrimSuffix(address, ReadinessPath), stop
}

func createStageApplication(t *testing.T, ctx context.Context, base, bearer, slug string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+createApplicationPath, strings.NewReader(fmt.Sprintf("{\"slug\":%q}", slug)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", bearer)
	response := sendStage(http.DefaultClient, req)
	if response.err != nil {
		t.Fatal(response.err)
	}
	return readCreated(t, createHTTPResult{status: response.status, header: response.header, body: response.body})
}

func TestStageRealJavaIntegration(t *testing.T) {
	jar := os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_STAGE_ENGINE_JAR to the packaged pinned engine JAR")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "java")
	tls := makeStageTLS(t)
	peer, logDir, _ := launchStageJava(t, ctx, jar, tls, "")
	backend := New()
	backend.proxy.expectedVersion = stageFrameworkVersion(t)
	engine := tls.client(t, peer, backend.proxy.expectedVersion)
	key := consoleKey(stageKey)
	if _, err := engine.Probe(ctx, key); err != nil {
		log, _ := os.ReadFile(filepath.Join(logDir, "java.log"))
		t.Fatalf("authenticate the Java Console snapshot: %v\n%s", err, log)
	}
	backend.proxy.observer.source = func(ctx context.Context, _ *slog.Logger, update podUpdate) {
		pod := EnginePod{UID: "java-fixture", Name: engineName, Namespace: engineNamespace, IP: "127.0.0.1"}
		update(map[string]EnginePod{pod.UID: pod}, true)
		<-ctx.Done()
	}
	backend.proxy.observer.newClient = func(EnginePod) (*applicationclient.Client, applicationclient.Credential, error) {
		return engine, key, nil
	}
	backend.proxy.observer.wait = waitFor
	issuer := newRESTIssuer(t)
	root := t.TempDir()
	base, _ := stageSQLBackend(t, ctx, backend, fixture, root, issuer)
	eventually(t, "authenticated Java placement", func() bool {
		_, ok := backend.PlacementTarget()
		return ok
	})
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	namespace := createStageApplication(t, ctx, base, bearer, "sales")
	upload := func(data []byte) stageHTTPResult {
		return sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), bearer, bytes.NewReader(data)))
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("testdata", "staging", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	leaf := read("echo-authored.yaml")
	sample := stageZIPEntries(t, namespace, []stageEntry{
		{"SKILL.md", strings.Replace(read("SKILL.md"), "APPLICATION_NAMESPACE", namespace, 1)},
		{"loomspan/execution.yaml", read("execution.yaml")},
		{"loomspan/skills/echo-authored.yaml", leaf},
	})
	first := upload(sample).revision(t, "completed")
	report := first.Validation.EngineReport
	if !report.Valid || len(report.Issues) != 0 || len(report.Skills) != 1 || report.Skills[0].LocalName != "echo" ||
		report.Skills[0].Namespace != namespace || len(first.Validation.MissingVariables) != 0 {
		t.Fatalf("actual Framework valid result = %+v", report)
	}
	digest := sha256.Sum256(sample)
	stored, err := os.ReadFile(filepath.Join(root, namespace, packFilename(digest)))
	if err != nil || !bytes.Equal(stored, sample) {
		t.Fatalf("staged sample did not preserve exact input ZIP: %v", err)
	}
	t.Logf("Framework validated %s:echo and disk SHA-256 is %x", namespace, digest)

	invalidLeaf := strings.Replace(leaf, "milestone-host:echo-release", "missing-executor", 1)
	invalidLeaf = strings.Replace(invalidLeaf, "{release: staged}", "{release: {$var: region}, headers: [{$var: region}, {$var: host}]}", 1)
	invalid := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"loomspan/skills/changed.yaml", invalidLeaf})
	invalidWire := upload(invalid)
	bad := invalidWire.revision(t, "completed")
	missing := []publicationpack.VariableOccurrence{
		{Name: "region", Source: "loomspan/skills/changed.yaml", Path: "config.release"},
		{Name: "region", Source: "loomspan/skills/changed.yaml", Path: "config.headers[0]"},
		{Name: "host", Source: "loomspan/skills/changed.yaml", Path: "config.headers[1]"},
	}
	foundIssue := slices.ContainsFunc(bad.Validation.EngineReport.Issues, func(issue applicationclient.ValidationIssue) bool {
		return issue.SourceName == "loomspan/skills/changed.yaml" && issue.FieldPath != nil && *issue.FieldPath == "executor" && issue.Severity == "ERROR"
	})
	if bad.Validation.EngineReport.Valid || !foundIssue || !slices.Equal(bad.Validation.MissingVariables, missing) ||
		bad.RevisionID == first.RevisionID || len(bad.Validation.EngineReport.Skills) != 0 {
		t.Fatalf("actual Framework invalid response = %s", invalidWire.body)
	}
	db := stateOf(t, backend).DB
	before := readStagedFeedback(t, db, namespace, bad.RevisionID)
	if repeated := upload(invalid); repeated.status != 200 || !bytes.Equal(repeated.body, invalidWire.body) {
		t.Fatalf("exact invalid replay = %s, original = %s", repeated.body, invalidWire.body)
	}

	blankLeaf := strings.Replace(invalidLeaf, "$var: region", "$var: ' '", 1)
	blank := upload(stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"loomspan/skills/changed.yaml", blankLeaf}))
	if blank.status != 400 || !strings.Contains(string(blank.body), "\"reason\":\"blank-name\"") ||
		!strings.Contains(string(blank.body), "\"path\":\"config.release\"") || !strings.Contains(string(blank.body), "loomspan/skills/changed.yaml") {
		t.Fatalf("actual blank marker response = %d %s", blank.status, blank.body)
	}
	if currentStage(t, db, namespace) != bad.RevisionID || readStagedFeedback(t, db, namespace, bad.RevisionID) != before {
		t.Fatal("rejected marker changed the staged pointer or saved report")
	}
	eventually(t, "two recorded Java Validate calls", func() bool { return javaValidateCalls(logDir) == 2 })
	replacementLeaf := strings.Replace(blankLeaf, "$var: ' '", "$var: environment", 1)
	replacement := upload(stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"loomspan/skills/changed.yaml", replacementLeaf})).
		revision(t, "completed")
	if replacement.RevisionID == bad.RevisionID || len(replacement.Validation.MissingVariables) != 3 ||
		replacement.Validation.MissingVariables[0].Name != "environment" {
		t.Fatalf("corrected marker response = %+v", replacement)
	}
	eventually(t, "only three Java Validate calls including corrected marker", func() bool { return javaValidateCalls(logDir) == 3 })
	t.Log("Java returned an independently sourced executor error alongside three ordered missing occurrences. Blank-marker rejection and saved invalid replay made no Java calls.")

	var sharedConfiguration strings.Builder
	fmt.Fprintf(&sharedConfiguration, "loomspan:\n  executor-config:\n    %s:\n      targets:\n        primary: &shared {base-url: {$var: endpoint}}\n", namespace)
	for index := range 51 {
		fmt.Fprintf(&sharedConfiguration, "        replica-%d: *shared\n", index)
	}
	shared := upload(stageArchive(t, namespace, sharedConfiguration.String())).revision(t, "completed")
	matches := shared.Validation.MissingVariables
	if !shared.Validation.EngineReport.Valid || len(matches) != 52 || matches[0].Path != "loomspan.executor-config."+namespace+".targets.primary.base-url" ||
		matches[51].Path != "loomspan.executor-config."+namespace+".targets.replica-50.base-url" {
		t.Fatalf("reused executor configuration did not validate with every authored reference: %+v", shared.Validation)
	}
	eventually(t, "one more real Java Validate call for shared configuration", func() bool { return javaValidateCalls(logDir) == 4 })
}

func stageFrameworkVersion(t *testing.T) string {
	t.Helper()
	pom, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "pom.xml"))
	if err != nil {
		t.Fatal(err)
	}
	var artifact struct {
		Version string `xml:"version"`
	}
	if err := xml.Unmarshal(pom, &artifact); err != nil {
		t.Fatal(err)
	}
	if err := release.ValidateProductVersion(artifact.Version); err != nil {
		t.Fatal(err)
	}
	return artifact.Version
}

func javaValidateCalls(dir string) int {
	logs, _ := filepath.Glob(filepath.Join(dir, "access_log*"))
	count := 0
	for _, name := range logs {
		data, _ := os.ReadFile(name)
		count += bytes.Count(data, []byte("POST /internal/v1/validate "))
	}
	return count
}

func currentStage(t *testing.T, db *sql.DB, namespace string) string {
	t.Helper()
	var id string
	if err := db.QueryRowContext(t.Context(), "SELECT current_staged_revision FROM cloud_applications WHERE namespace=$1", namespace).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func readStagedFeedback(t *testing.T, db *sql.DB, namespace, id string) string {
	t.Helper()
	var saved string
	if err := db.QueryRowContext(t.Context(), "SELECT completed_report::text FROM cloud_staged_revisions WHERE namespace=$1 AND revision_id=$2",
		namespace, id).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	return saved
}
