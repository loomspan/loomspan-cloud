package cloudbackend

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
)

const retentionLockName = ".loomspan-retention.lock"

type retentionPass struct {
	root   string
	peer   retentionPeer
	traces retentionTraces
	logger *slog.Logger
	now    func() time.Time
}

func openRetentionLock(root *os.Root) (*os.File, bool, error) {
	before, err := root.Lstat(retentionLockName)
	if err == nil && !before.Mode().IsRegular() {
		return nil, false, errors.New("retention lock path is not a regular file")
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, false, err
	}
	file, err := openRetentionLockFile(root)
	if err != nil {
		return nil, false, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || (before != nil && !os.SameFile(before, info)) {
		file.Close()
		return nil, false, errors.Join(err, errors.New("retention lock identity changed"))
	}
	held, err := tryRetentionLock(file)
	if err != nil || !held {
		file.Close()
		return nil, false, err
	}
	current, err := root.Lstat(retentionLockName)
	if err != nil || !current.Mode().IsRegular() || !os.SameFile(info, current) {
		file.Close()
		return nil, false, errors.Join(err, errors.New("retention lock identity changed"))
	}
	return file, true, nil
}

// RunRetentionPass runs the installed one-shot cleanup peer. The returned flag
// indicates whether the command acquired the lock and should honor the slot.
func RunRetentionPass(ctx context.Context, logger *slog.Logger) (bool, error) {
	peer, err := newRetentionClient(RetentionServerURL, RetentionWorkerTLSDir)
	if err != nil {
		return false, err
	}
	return newRetentionPass(cloudconfig.EngineTraceRoot, peer, logger).run(ctx)
}

func newRetentionPass(root string, peer retentionPeer, logger *slog.Logger) retentionPass {
	if logger == nil {
		logger = slog.Default()
	}
	return retentionPass{
		root: root, peer: peer, logger: logger, now: time.Now,
		traces: retentionTraces{reader: newRetainedRuns(root, logger), logger: logger},
	}
}

func (pass retentionPass) run(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	root, err := os.OpenRoot(pass.root)
	if err != nil {
		return false, fmt.Errorf("open engine trace mount: %w", err)
	}
	defer root.Close()
	lock, held, err := openRetentionLock(root)
	if err != nil {
		return false, fmt.Errorf("acquire retention pass lock: %w", err)
	}
	if !held {
		pass.logger.Info("Skipped retention pass", "reason", "another pass is active")
		return false, nil
	}
	defer lock.Close()

	snapshot, err := pass.peer.snapshot(ctx)
	if err == nil {
		err = snapshot.validate()
	}
	if err != nil {
		pass.logger.Warn("Skipped retention pass", "reason", "snapshot unavailable", "error", err)
		return true, nil
	}
	selections := slices.Clone(snapshot.Creations)
	slices.SortFunc(selections, func(a, b retentionSelection) int { return cmp.Compare(a.Namespace, b.Namespace) })
	for _, selection := range selections {
		if err := ctx.Err(); err != nil {
			return true, err
		}
		limits, overridden := snapshot.Overrides[selection.Namespace]
		if !overridden {
			limits = snapshot.Defaults
		}
		step, err := pass.trim(ctx, root, selection, limits.EngineTraceBytes, limits.PackHistoryBytes)
		if err != nil {
			if errors.Is(err, errRetentionIneligible) {
				pass.logger.Info("Skipped ineligible retention creation", "namespace", selection.Namespace, "step", step, "error", err)
			} else {
				pass.logger.Warn("Application retention failed", "namespace", selection.Namespace, "step", step, "error", err)
			}
		}
	}
	return true, ctx.Err()
}

func (pass retentionPass) trim(ctx context.Context, root *os.Root, selection retentionSelection,
	traceLimit, packLimit int64,
) (string, error) {
	if err := pass.peer.check(ctx, selection); err != nil {
		return "check", err
	}
	retained, err := pass.traces.trim(ctx, root, selection, traceLimit, pass.peer.check)
	if err != nil {
		return "engine-traces", err
	}
	engine := retentionObservation{retained.bytes, pass.now().UTC()}
	packs, err := pass.peer.trimPacks(ctx, selection, packLimit)
	if err != nil {
		return "trim-packs", err
	}
	if err := pass.peer.expireHistory(ctx, selection); err != nil {
		return "expire-history", err
	}
	if err := pass.peer.report(ctx, selection, retentionUsage{engine, packs}); err != nil {
		return "report", err
	}
	pass.logger.Info("Measured retained engine traces", "namespace", selection.Namespace,
		"retainedCount", len(retained.files), "retainedBytes", engine.Bytes, "measuredAt", engine.MeasuredAt)
	return "", nil
}
