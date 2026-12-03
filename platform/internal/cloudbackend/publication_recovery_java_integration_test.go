package cloudbackend

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestPublicationRecoveryRealJava(t *testing.T) {
	jar := os.Getenv("LOOMSPAN_TEST_STAGE_ENGINE_JAR")
	if jar == "" {
		t.Skip("set LOOMSPAN_TEST_STAGE_ENGINE_JAR to the packaged pinned engine JAR")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 55*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "restore_java")
	tls := makeStageTLS(t)
	firstAddress, firstLogs, _ := launchStageJava(t, ctx, jar, tls, "")
	secondAddress, secondLogs, _ := launchStageJava(t, ctx, jar, tls, "")
	backend := New()
	backend.proxy.expectedVersion = stageFrameworkVersion(t)
	first := tls.client(t, firstAddress, backend.proxy.expectedVersion)
	second := tls.client(t, secondAddress, backend.proxy.expectedVersion)
	source := make(publicationPodSource)
	setStageObserver(backend, first, source.run)
	backend.proxy.observer.newClient = func(pod EnginePod) (*applicationclient.Client, applicationclient.Credential, error) {
		if pod.UID == "replacement-java" {
			return second, consoleKey(stageKey), nil
		}
		return first, consoleKey(stageKey), nil
	}
	issuer := newRESTIssuer(t)
	base, _ := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	pod := publicationPod("original-java", false)
	pod.Ready = true
	source.update(t, pod)
	waitStagePlacement(t, backend)
	leaf, err := os.ReadFile(filepath.Join("testdata", "staging", "echo-authored.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	authored := strings.Replace(string(leaf), "release: staged", "release: {$var: release}", 1)
	save := func(namespace, value string) {
		settingRequest(t, ctx, base, namespace, bearer, "/variables", `{"name":"release","value":"`+value+`"}`).want(t, 204)
	}
	publish := func(slug, value string) (string, publicationReceipt) {
		namespace := createStageApplication(t, ctx, base, bearer, slug)
		save(namespace, value)
		pack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"loomspan/skills/echo-authored.yaml", authored})
		stage := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), bearer, bytes.NewReader(pack))).revision(t, "completed")
		return namespace, publicationCall(ctx, http.MethodPost, base, namespace, bearer, stage.RevisionID).receipt(t, 200, publicationSucceeded)
	}
	sales, salesReceipt := publish("sales", "sales-original")
	records, recordsReceipt := publish("records", "records-original")
	deleting, _ := publish("retired", "retired-original")
	settingRequest(t, ctx, base, sales, bearer, "/settings/trace-policy", `{"tracePersistencePolicy":"ALWAYS"}`).want(t, 204)
	settingRequest(t, ctx, base, records, bearer, "/settings/mission-timeout", `{"override":"29s"}`).want(t, 204)
	save(records, "records-restored")
	db := stateOf(t, backend).DB
	sqlExec(t, db, "DELETE FROM cloud_application_variables WHERE namespace=$1", sales)
	sqlExec(t, db, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", deleting)
	if javaPublishCalls(firstLogs) != 3 {
		t.Fatal("fixture did not send three original publications")
	}
	replacement := publicationPod("replacement-java", false)
	replacement.Ready = true
	source.update(t, replacement)
	eventually(t, "Java restores records independently", func() bool {
		target, ok := backend.InvokeTarget(records)
		return ok && target.Pod.UID == replacement.UID
	})
	eventually(t, "missing sales variable produces restore diagnostic", func() bool {
		diagnostic := backend.placement.restoreDiagnostic(sales, salesReceipt.TargetVersion)
		return diagnostic != nil && strings.Contains(*diagnostic, "nonblank")
	})
	salesStatus := readLifecycleStatus(t, ctx, base, sales, bearer)
	recordsStatus := readLifecycleStatus(t, ctx, base, records, bearer)
	if salesStatus.ServingStatus != "temporarily_unavailable" || salesStatus.RestoreFailure == nil ||
		!strings.Contains(salesStatus.RestoreFailure.Message, "nonblank") ||
		salesStatus.MissionTimeout.Active != nil || salesStatus.TracePersistence.Active != nil ||
		salesStatus.TracePersistence.Saved != "ALWAYS" {
		t.Fatalf("failed restore status = %+v", salesStatus)
	}
	if recordsStatus.ServingStatus != "serving" || recordsStatus.RestoreFailure != nil ||
		recordsStatus.MissionTimeout.Active == nil || *recordsStatus.MissionTimeout.Active != "29s" {
		t.Fatalf("independently restored status = %+v", recordsStatus)
	}
	invoke := func(namespace, result string) {
		response := invokeCall(ctx, base, namespace, bearer, strings.NewReader(`{"skill":"echo","input":{"text":"new"}}`))
		response.want(t, 200, result)
	}
	invoke(records, "records-restored/new")
	if _, admitted := backend.InvokeTarget(sales); admitted || javaPublishCalls(secondLogs) != 1 || javaValidateCalls(secondLogs) != 0 {
		t.Fatal("failed or Deleting namespace dispatched restore or received invocation routing")
	}
	save(sales, "sales-repaired")
	history := reviewedPackFixture{ctx: ctx, base: base, owner: bearer, namespace: sales}
	restarted := reviewedPublicationResponse(sendStage(http.DefaultClient, history.request(ctx, sales, "/restart", ""))).
		operationReceipt(t, 200, publicationSucceeded, publicationOperationRestart)
	if restarted.TargetVersion != salesReceipt.TargetVersion {
		t.Fatalf("Restart changed the original version: %+v", restarted)
	}
	if diagnostic := backend.placement.restoreDiagnostic(sales, salesReceipt.TargetVersion); diagnostic != nil {
		t.Fatal("Restart confirmation left the prior restore diagnostic")
	}
	repaired := readLifecycleStatus(t, ctx, base, sales, bearer)
	if repaired.ServingStatus != "serving" || repaired.RestoreFailure != nil ||
		repaired.LatestOperation == nil || repaired.LatestOperation.RequestID != restarted.RequestID ||
		repaired.TracePersistence.Active == nil || *repaired.TracePersistence.Active != "ALWAYS" ||
		repaired.MissionTimeout.Active == nil || *repaired.MissionTimeout.Active != "60s" {
		t.Fatalf("repaired restore status = %+v", repaired)
	}
	invoke(sales, "sales-repaired/new")
	invoke(records, "records-restored/new")
	snapshot, err := second.Probe(ctx, consoleKey(stageKey))
	if err != nil {
		t.Fatal(err)
	}
	var sawSales, sawRecords bool
	for _, row := range snapshot.Namespaces {
		switch row.Namespace {
		case sales:
			sawSales = row.TracePersistencePolicy == "ALWAYS" && row.PublicationVersion != nil && *row.PublicationVersion == salesReceipt.TargetVersion
		case records:
			sawRecords = row.MissionTimeout == "29s" && row.PublicationVersion != nil && *row.PublicationVersion == recordsReceipt.TargetVersion
		case deleting:
			t.Fatal("replacement served a Deleting application")
		}
	}
	if !sawSales || !sawRecords || javaPublishCalls(secondLogs) != 2 || javaValidateCalls(secondLogs) != 0 {
		t.Fatal("replacement did not preserve independent version and runtime settings")
	}
	assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests", 4)
}
