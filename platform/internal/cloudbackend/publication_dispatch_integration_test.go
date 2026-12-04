package cloudbackend

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

const publicationDispatchFixture = "LOOMSPAN_TEST_PUBLICATION_DISPATCH_BOUNDARY"

func TestPublicationDispatchPersistence(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if boundary := os.Getenv(publicationDispatchFixture); boundary != "" {
		dispatchBoundaryChild(t, ctx, boundary)
		return
	}
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "dispatch_boundary")
	db := openFixture(t, ctx, fixture)
	defer db.Close()
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	sqlExec(t, db, "INSERT INTO cloud_owners (email) VALUES ($1)", testissuer.OwnerEmail)
	sqlExec(t, db, "INSERT INTO cloud_applications (namespace, owner_id, slug) VALUES ($1,1,'sales')", stageNamespace)
	packs := packStore{t.TempDir()}
	staging, store := postgresStagingStore{db: db, packs: packs}, postgresPublicationStore{db: db, packs: packs, missionTimeout: cloudconfig.DefaultMissionTimeoutPolicy()}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, boundary := range []string{"before", "after"} {
		t.Run(boundary, func(t *testing.T) {
			data := stageArchive(t, stageNamespace, "loomspan: {}\n", stageEntry{"asset", boundary})
			digest := sha256.Sum256(data)
			revision, _, err := staging.accept(ctx, Application{Namespace: stageNamespace}, testissuer.OwnerEmail, digest, data)
			if err != nil {
				t.Fatal(err)
			}
			intent, err := store.accept(ctx, ctx, Application{Namespace: stageNamespace}, testissuer.OwnerEmail, publishSelection{selectedRevisionID: revision.ID})
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, executable, "-test.run=^TestPublicationDispatchPersistence$")
			cmd.Env = append(os.Environ(), "LOOMSPAN_TEST_PGDB="+fixture.Database,
				publicationDispatchFixture+"="+boundary, "LOOMSPAN_TEST_PUBLICATION_REQUEST="+intent.receipt.RequestID)
			interruptDispatchChild(t, ctx, cmd)

			reopened := openFixture(t, ctx, fixture)
			defer reopened.Close()
			var marked bool
			var savedDigest storedDigest
			var status publicationStatus
			err = reopened.QueryRowContext(ctx, `SELECT status, digest, dispatch_possible FROM cloud_publication_requests
				WHERE namespace=$1 AND request_id=$2`, stageNamespace, intent.receipt.RequestID).Scan(&status, &savedDigest, &marked)
			if err != nil || status != publicationPending || [sha256.Size]byte(savedDigest) != digest || marked != (boundary == "after") {
				t.Fatalf("pending receipt after interruption = %s/%x, dispatch possible %t: %v", status, savedDigest, marked, err)
			}
			wantStatus, wantCode, wantMessage := publicationFailed, http.StatusServiceUnavailable, "Interrupted before dispatch"
			if marked {
				wantStatus, wantCode, wantMessage = publicationUnknown, 0, "Cloud stopped after possible dispatch. The publication may have been applied."
			}
			for range 2 {
				if err := store.classifyInterrupted(ctx); err != nil {
					t.Fatal(err)
				}
				saved, err := readPublicationReceipt(ctx, reopened, stageNamespace, intent.receipt.RequestID)
				if err != nil || saved.Status != wantStatus || saved.failureStatus != wantCode ||
					saved.ConfirmedAt != nil || saved.Message == nil || *saved.Message != wantMessage {
					t.Fatalf("classified receipt = %+v, %v", saved, err)
				}
			}
		})
	}
}

func dispatchBoundaryChild(t *testing.T, ctx context.Context, boundary string) {
	t.Helper()
	db := openFixture(t, ctx, postgresFixtureSettings(t))
	defer db.Close()
	intent := publicationIntent{
		key:     revisionKey{namespace: stageNamespace},
		receipt: publicationReceipt{RequestID: os.Getenv("LOOMSPAN_TEST_PUBLICATION_REQUEST")},
	}
	store := postgresPublicationStore{db: db}
	switch boundary {
	case "before":
	case "after":
		app, err := findApplication(ctx, db, stageNamespace)
		if err != nil {
			t.Fatal(err)
		}
		intent.historyID = app.historyID
		if err := store.recordDispatch(ctx, intent, EngineIdentity{PodUID: "publication-fixture", InstanceID: jvmOne}); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("unknown dispatch boundary")
	}
	fmt.Println("publication dispatch boundary reached")
	// The parent holds the pipe open until the fixture process is killed.
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func interruptDispatchChild(t *testing.T, ctx context.Context, cmd *exec.Cmd) {
	t.Helper()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	reached := make(chan error, 1)
	go func() {
		var output bytes.Buffer
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if scanner.Text() == "publication dispatch boundary reached" {
				reached <- nil
				return
			}
			fmt.Fprintln(&output, scanner.Text())
		}
		reached <- errors.Join(fmt.Errorf("dispatch child exited before reaching the boundary: %s", output.String()), scanner.Err())
	}()
	select {
	case err := <-reached:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	waitErr := cmd.Wait()
	waited = true
	var exit *exec.ExitError
	if !errors.As(waitErr, &exit) {
		t.Fatalf("dispatch child did not exit after termination: %v", waitErr)
	}
}
