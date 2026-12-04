package cloudbackend

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
)

type applicationDeletions struct {
	ctx         context.Context
	backend     *Backend
	state       *RuntimeState
	uploadsRoot string
	retained    *retainedRuns
	mu          sync.Mutex
	closed      bool
	workers     sync.WaitGroup
}

func (deletions *applicationDeletions) start(app Application) {
	deletions.mu.Lock()
	defer deletions.mu.Unlock()
	if deletions.closed || deletions.ctx.Err() != nil {
		return
	}
	deletions.workers.Go(func() { deletions.run(app) })
}

func (deletions *applicationDeletions) waitForShutdown() {
	deletions.mu.Lock()
	deletions.closed = true
	deletions.mu.Unlock()
	deletions.workers.Wait()
}

func (deletions *applicationDeletions) run(app Application) {
	ctx, state := deletions.ctx, deletions.state
	steps := []struct {
		name string
		work func() error
	}{
		{"writer proof", func() error { return deletions.proveWriters(app) }},
		{"history producers", func() error { return state.Applications.admissions.waitHistory(ctx, app.historyID) }},
		{"creation check", func() error { return requireDeletingCreation(ctx, state.DB, app) }},
		{"packs", func() error { return removeDeletionDirectory(state.retention.packs.root, app.Namespace) }},
		{"saved uploads", func() error {
			leaf, ok := savedupload.NamespaceDirectory(app.Namespace)
			if !ok {
				return errors.New("invalid saved upload namespace")
			}
			return removeDeletionDirectory(deletions.uploadsRoot, leaf)
		}},
		{"engine traces", func() error {
			if err := removeDeletionDirectory(deletions.retained.root, app.Namespace); err != nil {
				return err
			}
			deletions.retained.dropNamespace(app.Namespace)
			state.retentionUsage.discard(retentionCreation{namespace: app.Namespace, historyID: app.historyID})
			return nil
		}},
		{"history", func() error { return state.history.purgeCreation(ctx, app.historyID) }},
		{"release", func() error { return releaseDeletedApplication(ctx, state.DB, app) }},
	}
	for _, step := range steps {
		if ctx.Err() != nil {
			return
		}
		if err := step.work(); err != nil {
			if ctx.Err() == nil {
				state.logger.Error("Application deletion failed", "namespace", app.Namespace, "stage", step.name, "error", err)
			}
			return
		}
	}
	state.logger.Info("Application deletion completed", "namespace", app.Namespace, "creationId", app.historyID)
}

type deletionWriter struct {
	identity     EngineIdentity
	gate         *namespaceDrainGate
	resolved     bool
	activityTail uint64
}

func (deletions *applicationDeletions) proveWriters(app Application) error {
	ctx, state := deletions.ctx, deletions.state
	identities, complete, err := applicationWriters(ctx, state.DB, app)
	if err != nil {
		return err
	}
	if !complete {
		return errors.New("the application's earlier engine writers could not be attributed")
	}
	pack, err := publicationpack.DeletionEmptyPack(app.Namespace)
	if err != nil {
		return err
	}
	request := applicationclient.PublicationRequest{
		Namespace: app.Namespace, PublicationVersion: rand.Text(), CreationID: app.historyID, Deletion: true,
		RuntimeSettings: effectivePublicationSettings(app, state.Startup.MissionTimeout), VariableValues: map[string]string{},
	}
	writers := make([]deletionWriter, 0, len(identities))
	for _, identity := range identities {
		writers = append(writers, deletionWriter{identity: identity})
	}
	defer func() {
		for _, writer := range writers {
			if writer.gate != nil {
				writer.gate.close()
			}
		}
	}()
	observer := &deletions.backend.proxy.observer
	for ctx.Err() == nil {
		changed := observer.changesChannel()
		target, eligible := deletions.backend.PlacementTarget()
		if len(writers) == 0 && eligible {
			writers = append(writers, deletionWriter{identity: target.Identity})
		}
		resolved := len(writers) != 0
		for index := range writers {
			writer := &writers[index]
			if writer.resolved {
				continue
			}
			if err := deletions.resolveWriter(app, writer, target, eligible, request, pack); err != nil {
				return err
			}
			resolved = resolved && writer.resolved
		}
		if resolved {
			cutoffs := make(map[EngineIdentity]uint64)
			for _, writer := range writers {
				if writer.activityTail > 0 {
					cutoffs[writer.identity] = writer.activityTail
				}
			}
			observer.diagnostics.clearDeletedCreation(app, cutoffs)
			return nil
		}
		timer := time.NewTimer(250 * time.Millisecond)
		select {
		case <-ctx.Done():
		case <-changed:
		case <-timer.C:
		}
		timer.Stop()
	}
	return ctx.Err()
}

func (deletions *applicationDeletions) resolveWriter(app Application, writer *deletionWriter, target EngineTarget, eligible bool,
	request applicationclient.PublicationRequest, pack []byte,
) error {
	ctx, state := deletions.ctx, deletions.state
	exited, err := writerExited(ctx, state.DB, writer.identity)
	if err != nil {
		return err
	}
	var proof namespaceDrainObservation
	if !exited && eligible && target.Identity == writer.identity {
		if writer.gate == nil {
			writer.gate, _ = deletions.backend.beginNamespaceDrain(ctx, target, app.Namespace, app.historyID, request.PublicationVersion)
		}
		if writer.gate != nil && writer.gate.claimEmptyPublication(target) {
			request.ExpectedInstanceID = writer.identity.InstanceID
			result := target.Client.Publish(ctx, request, pack)
			switch result.Disposition {
			case applicationclient.PublishUnsent:
				writer.gate.publicationUnsent(target)
				state.logger.Warn("Could not reach original writer for application deletion, awaiting a reconnect or engine exit",
					"namespace", app.Namespace, "podUID", writer.identity.PodUID, "instanceId", writer.identity.InstanceID)
			case applicationclient.PublishRejected:
				if result.Status != http.StatusServiceUnavailable {
					return fmt.Errorf("original writer rejected the empty publication (HTTP %d): %s", result.Status, result.Message)
				}
				state.logger.Warn("Original writer unavailable for application deletion, awaiting engine exit",
					"namespace", app.Namespace, "podUID", writer.identity.PodUID, "instanceId", writer.identity.InstanceID)
			}
		}
	}
	if !exited && writer.gate != nil {
		proof = writer.gate.check(ctx)
	}
	if exited || proof.result == namespaceDrainWriterExited {
		state.logger.Warn("Application deletion proceeding after engine exit; in-flight work may have been interrupted",
			"namespace", app.Namespace, "podUID", writer.identity.PodUID, "instanceId", writer.identity.InstanceID)
		writer.resolved = true
		return nil
	}
	if proof.result == namespaceDrainMatched {
		writer.activityTail = proof.activityTail
		writer.resolved = true
	}
	return nil
}

func requireDeletingCreation(ctx context.Context, db *sql.DB, app Application) error {
	query, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	current, err := findApplication(query, db, app.Namespace)
	if err != nil {
		return err
	}
	if current.State != ApplicationDeleting || current.historyID != app.historyID || current.OwnerID != app.OwnerID {
		return errors.New("the original deleting application is unavailable")
	}
	return nil
}

func releaseDeletedApplication(ctx context.Context, db *sql.DB, app Application) error {
	query, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	result, err := db.ExecContext(query, `DELETE FROM cloud_applications
		WHERE namespace = $1 AND owner_id = $2 AND history_id = $3 AND lifecycle_state = 'Deleting'`,
		app.Namespace, app.OwnerID, app.historyID)
	if err == nil {
		var count int64
		count, err = result.RowsAffected()
		if err == nil {
			if count != 1 {
				return fmt.Errorf("application release affected %d rows", count)
			}
			return nil
		}
	}
	resolve, stop := context.WithTimeout(context.WithoutCancel(ctx), reportSQLTimeout)
	defer stop()
	current, readErr := findApplication(resolve, db, app.Namespace)
	if errors.Is(readErr, sql.ErrNoRows) || readErr == nil && current.historyID != app.historyID {
		return nil
	}
	return errors.Join(err, readErr)
}

func removeDeletionDirectory(rootPath, leaf string) error {
	namespace := strings.TrimPrefix(leaf, "ns-")
	rootPath = filepath.Clean(rootPath)
	if !cloudidentity.ValidApplicationNamespace(namespace) || !filepath.IsAbs(rootPath) || filepath.Dir(rootPath) == rootPath {
		return errors.New("invalid deletion root or namespace directory")
	}
	before, err := os.Lstat(rootPath)
	if err != nil {
		return err
	}
	if !before.IsDir() {
		return errors.New("deletion root must be a real directory")
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil {
		return err
	}
	if !os.SameFile(before, opened) {
		return errors.New("deletion root changed while opening")
	}
	info, err := root.Lstat(leaf)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("application deletion target must be a real directory")
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	names, err := dir.Readdirnames(-1)
	closeErr := dir.Close()
	if err := errors.Join(err, closeErr); err != nil {
		return err
	}
	for _, name := range names {
		if name == leaf {
			return root.RemoveAll(leaf)
		}
	}
	return errors.New("application deletion target has noncanonical spelling")
}
