package cloudbackend

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"slices"
	"time"
)

type retentionTraceCandidate struct {
	name      string
	file      os.FileInfo
	completed time.Time
}

type retentionTraceInventory struct {
	directory os.FileInfo
	files     []retentionTraceCandidate
	bytes     int64
}

type retentionTraces struct {
	reader *retainedRuns
	logger *slog.Logger

	afterSelection func(context.Context, retentionSelection) error
	beforeRemove   func(context.Context, *os.Root, string) error
}

func openRetentionNamespace(root *os.Root, namespace string) (*os.Root, os.FileInfo, error) {
	info, err := root.Lstat(namespace)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		return nil, nil, fmt.Errorf("unsafe engine trace directory: %s", namespace)
	}
	return openRetainedDirectory(root, namespace, info)
}

func (traces retentionTraces) inventory(ctx context.Context, root *os.Root, namespace string) (retentionTraceInventory, error) {
	app, directory, err := openRetentionNamespace(root, namespace)
	if errors.Is(err, os.ErrNotExist) {
		return retentionTraceInventory{}, nil
	}
	if err != nil {
		return retentionTraceInventory{}, err
	}
	defer app.Close()
	inventory := retentionTraceInventory{directory: directory}
	err = walkRetainedEntries(ctx, app, traces.reader.readDir, func(entry os.DirEntry) error {
		matches := retainedName.FindStringSubmatch(entry.Name())
		if matches == nil {
			return nil
		}
		hint := retainedHint{namespace, matches[1], matches[2]}
		run, malformed, err := traces.reader.readCandidate(ctx, app, directory, hint)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, errRetainedChanged) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("inspect %s: %w", entry.Name(), err)
		}
		if malformed != "" {
			traces.logger.Warn("Skipped malformed retained trace", "namespace", namespace, "filename", entry.Name(), "reason", malformed)
		}
		if run.location.file != nil {
			size := run.location.file.Size()
			if size < 0 || size > math.MaxInt64-inventory.bytes {
				return errors.New("engine trace inventory exceeds byte count range")
			}
			inventory.bytes += size
			inventory.files = append(inventory.files, retentionTraceCandidate{entry.Name(), run.location.file, run.StartedAt.Add(run.Elapsed)})
		}
		return nil
	})
	if err != nil {
		return retentionTraceInventory{}, err
	}
	if err := traces.reader.requireNamespace(root, namespace, directory); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return retentionTraceInventory{}, nil
		}
		return retentionTraceInventory{}, err
	}
	return inventory, nil
}

func (traces retentionTraces) unlink(ctx context.Context, root *os.Root, selection retentionSelection,
	directory os.FileInfo, candidate retentionTraceCandidate, check func(context.Context, retentionSelection) error,
) (bool, error) {
	app, opened, err := openRetentionNamespace(root, selection.Namespace)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, errRetainedChanged) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer app.Close()
	if !os.SameFile(directory, opened) {
		return false, nil
	}
	// The name can be reused once Go releases the old row. Past this check,
	// inspect and unlink only through the handle opened before admission.
	if err := check(ctx, selection); err != nil {
		return false, err
	}
	if traces.beforeRemove != nil {
		if err := traces.beforeRemove(ctx, app, candidate.name); err != nil {
			return false, err
		}
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	current, err := app.Lstat(candidate.name)
	if err != nil {
		return false, traces.staleDirectoryError(root, selection.Namespace, directory, err)
	}
	if !sameRetainedFile(candidate.file, current) {
		return false, nil
	}
	err = app.Remove(candidate.name)
	if err != nil {
		return false, traces.staleDirectoryError(root, selection.Namespace, directory, err)
	}
	return true, nil
}

func (traces retentionTraces) staleDirectoryError(root *os.Root, namespace string, directory os.FileInfo, operationErr error) error {
	if errors.Is(operationErr, os.ErrNotExist) {
		return nil
	}
	// A Windows handle to a removed directory can fail with access denied.
	// Keep errors for the current directory and ignore faults on a superseded one.
	if err := traces.reader.requireNamespace(root, namespace, directory); errors.Is(err, os.ErrNotExist) || errors.Is(err, errRetainedChanged) {
		return nil
	}
	return operationErr
}

func (traces retentionTraces) trim(ctx context.Context, root *os.Root, selection retentionSelection,
	limit int64, check func(context.Context, retentionSelection) error,
) (retentionTraceInventory, error) {
	namespace := selection.Namespace
	var removed retentionRemovals
	defer func() {
		if removed.count > 0 {
			traces.logger.Info("Trimmed retained engine traces", "namespace", namespace, "quotaBytes", limit,
				"removedCount", removed.count, "removedBytes", removed.bytes)
		}
	}()
	inventory, err := traces.inventory(ctx, root, namespace)
	if err != nil {
		return retentionTraceInventory{}, err
	}
	slices.SortFunc(inventory.files, func(a, b retentionTraceCandidate) int {
		if order := a.completed.Compare(b.completed); order != 0 {
			return order
		}
		return cmp.Compare(a.name, b.name)
	})
	if traces.afterSelection != nil {
		if err := traces.afterSelection(ctx, selection); err != nil {
			return retentionTraceInventory{}, err
		}
	}
	for _, candidate := range inventory.files {
		if limit != 0 && inventory.bytes <= limit {
			break
		}
		unlinked, err := traces.unlink(ctx, root, selection, inventory.directory, candidate, check)
		if err != nil {
			return retentionTraceInventory{}, fmt.Errorf("remove %s: %w", candidate.name, err)
		}
		inventory.bytes -= candidate.file.Size()
		if unlinked {
			removed.count++
			removed.bytes += candidate.file.Size()
		}
	}
	return traces.inventory(ctx, root, namespace)
}
