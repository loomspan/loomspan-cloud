package cloudbackend

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
)

type retentionTestPeer struct {
	retentionPeer
	fetch func(context.Context) (retentionSnapshot, error)
}

func (peer retentionTestPeer) snapshot(ctx context.Context) (retentionSnapshot, error) {
	return peer.fetch(ctx)
}

func emptyRetentionSnapshot() retentionSnapshot {
	return retentionSnapshot{
		Overrides: map[string]cloudconfig.RetentionLimits{},
		Skips:     []string{}, Creations: []retentionSelection{},
	}
}

func TestRetentionPassOverlap(t *testing.T) {
	root := t.TempDir()
	logger := slog.New(slog.DiscardHandler)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for _, interruption := range []bool{false, true} {
		started, released := make(chan struct{}), make(chan struct{})
		owner, stop := context.WithCancel(ctx)
		var snapshots atomic.Int32
		peer := retentionTestPeer{fetch: func(ctx context.Context) (retentionSnapshot, error) {
			if snapshots.Add(1) == 1 {
				close(started)
				select {
				case <-released:
				case <-ctx.Done():
					return retentionSnapshot{}, ctx.Err()
				}
			}
			return emptyRetentionSnapshot(), nil
		}}
		first := make(chan error, 1)
		go func() {
			held, err := newRetentionPass(root, peer, logger).run(owner)
			if !held {
				err = errors.Join(err, errors.New("owner did not acquire pass lock"))
			}
			first <- err
		}()
		select {
		case <-started:
		case err := <-first:
			stop()
			t.Fatalf("pass exited before acquiring lock: %v", err)
		case <-ctx.Done():
			stop()
			t.Fatal(ctx.Err())
		}
		before, err := os.Lstat(filepath.Join(root, retentionLockName))
		if err != nil {
			stop()
			t.Fatal(err)
		}
		held, err := newRetentionPass(root, peer, logger).run(ctx)
		if held || err != nil || snapshots.Load() != 1 {
			stop()
			t.Fatalf("contender acquired lock or attempted to fetch a snapshot: %v, %v, %d", held, err, snapshots.Load())
		}
		probe := func(want string) {
			t.Helper()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRetentionLockHelperProcess$")
			cmd.Env = append(os.Environ(), "LOOMSPAN_FIXTURE_RETENTION_LOCK_ROOT="+root, "LOOMSPAN_FIXTURE_RETENTION_LOCK_EXPECT="+want)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("separate lock contender: %v %s", err, output)
			}
		}
		probe("busy")
		if interruption {
			stop()
		} else {
			close(released)
		}
		if err := <-first; err != nil {
			stop()
			t.Fatal(err)
		}
		stop()
		probe("open")
		if held, err := newRetentionPass(root, peer, logger).run(ctx); !held || err != nil || snapshots.Load() != 2 {
			t.Fatalf("next pass did not take a fresh snapshot: %v, %v, %d", held, err, snapshots.Load())
		}
		if after, err := os.Lstat(filepath.Join(root, retentionLockName)); err != nil || !os.SameFile(before, after) {
			t.Fatalf("lock identity did not survive release: %v", err)
		}
	}
}

func TestRetentionLockHelperProcess(t *testing.T) {
	directory := os.Getenv("LOOMSPAN_FIXTURE_RETENTION_LOCK_ROOT")
	if directory == "" {
		return
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	file, acquired, err := openRetentionLock(root)
	if file != nil {
		file.Close()
	}
	if err != nil || acquired != (os.Getenv("LOOMSPAN_FIXTURE_RETENTION_LOCK_EXPECT") == "open") {
		t.Fatalf("lock held=%v err=%v", acquired, err)
	}
}

func TestRetentionUnsafeLock(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, retentionLockName)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	peer := retentionTestPeer{fetch: func(context.Context) (retentionSnapshot, error) {
		t.Fatal("unsafe lock reached snapshot")
		return retentionSnapshot{}, nil
	}}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if held, err := newRetentionPass(root, peer, logger).run(t.Context()); held || err == nil {
		t.Fatalf("directory lock did not fail closed: held=%v error=%v", held, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "other")
	if err := os.WriteFile(other, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, path); err != nil {
		t.Logf("symlink fixture unavailable: %v", err)
		return
	}
	if held, err := newRetentionPass(root, peer, logger).run(t.Context()); held || err == nil {
		t.Fatalf("symlink lock did not fail closed: held=%v error=%v", held, err)
	}
	requireRetentionContents(t, other, "untouched")
}
