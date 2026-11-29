package cloudbackend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestApplicationOperationsLogStore(t *testing.T) {
	t.Run("append order and torn lines", func(t *testing.T) {
		log := &operationsLog{root: t.TempDir()}
		filename := filepath.Join(log.root, operationLogFilename(stageNamespace))
		first := operationLogEntry{Actor: "alpha@example.test", At: time.Unix(90, 0).UTC(), Action: "push", StagedRevisionID: "initial"}
		if err := log.appendEntry(stageNamespace, first); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		line, err := json.Marshal(first)
		if err != nil || !bytes.Equal(data, append(line, '\n')) {
			t.Fatalf("first record was not written as one line: %v", err)
		}
		torn := append([]byte("malformed\n"), data...)
		torn = append(torn, []byte(`{"actor":"unfinished`)...)
		if err := os.WriteFile(filename, torn, 0600); err != nil {
			t.Fatal(err)
		}
		entries, err := log.read(stageNamespace)
		if err != nil || !slices.Equal(entries, []operationLogEntry{first}) {
			t.Fatalf("read around damaged bytes: %+v, %v", entries, err)
		}
		preserved, err := os.ReadFile(filename)
		if err != nil || !bytes.Equal(torn, preserved) {
			t.Fatalf("read modified the log: %v", err)
		}
		second := operationLogEntry{Actor: first.Actor, At: time.Unix(30, 0).UTC(), Action: "requests_disabled"}
		if err := log.appendEntry(stageNamespace, second); err != nil {
			t.Fatal(err)
		}
		entries, err = log.read(stageNamespace)
		if err != nil || !slices.Equal(entries, []operationLogEntry{first, second}) {
			t.Fatalf("read did not preserve append order: %+v, %v", entries, err)
		}
		data, err = os.ReadFile(filename)
		if err != nil || !bytes.HasPrefix(data, torn) {
			t.Fatalf("append rewrote existing bytes: %v", err)
		}
	})

	t.Run("concurrent appends and reads", func(t *testing.T) {
		log := &operationsLog{root: t.TempDir()}
		const count = 32
		at := time.Unix(100, 0).UTC()
		makeEntry := func(id string) operationLogEntry {
			return operationLogEntry{Actor: "actor@example.test", At: at, Action: "push", StagedRevisionID: id}
		}
		var writers sync.WaitGroup
		readResults := make(chan []operationLogEntry, count)
		for index := range count {
			writers.Go(func() {
				if err := log.appendEntry(stageNamespace, makeEntry(fmt.Sprint(index))); err != nil {
					t.Error(err)
				}
				entries, err := log.read(stageNamespace)
				if err != nil {
					t.Error(err)
				}
				readResults <- entries
			})
		}
		if err := log.appendEntry("u1-other", makeEntry("other")); err != nil {
			t.Fatal(err)
		}
		writers.Wait()
		close(readResults)
		entries, err := log.read(stageNamespace)
		if err != nil || len(entries) != count {
			t.Fatalf("read %d entries, want %d: %v", len(entries), count, err)
		}
		seen := make(map[operationLogEntry]bool)
		for _, entry := range entries {
			seen[entry] = true
		}
		for index := range count {
			if !seen[makeEntry(fmt.Sprint(index))] {
				t.Fatalf("missing complete line for %d", index)
			}
		}
		for snapshot := range readResults {
			if len(snapshot) > len(entries) || !slices.Equal(snapshot, entries[:len(snapshot)]) {
				t.Fatalf("concurrent read was not a complete prefix: %+v", snapshot)
			}
		}
		other, err := log.read("u1-other")
		if err != nil || !slices.Equal(other, []operationLogEntry{makeEntry("other")}) {
			t.Fatalf("other application log = %+v, %v", other, err)
		}
	})

	t.Run("confined regular file", func(t *testing.T) {
		log := &operationsLog{root: t.TempDir()}
		entry := operationLogEntry{Actor: "actor@example.test", At: time.Now(), Action: "requests_enabled"}
		if _, err := log.read("../other"); err == nil {
			t.Fatal("invalid namespace reached the filesystem")
		}
		if err := log.appendEntry("../other", entry); err == nil {
			t.Fatal("invalid namespace was accepted")
		}
		filename := filepath.Join(log.root, operationLogFilename(stageNamespace))
		if err := os.Mkdir(filename, 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := log.read(stageNamespace); err == nil {
			t.Fatal("directory treated as operations history")
		}
		if err := log.appendEntry(stageNamespace, entry); err == nil {
			t.Fatal("directory accepted as an append target")
		}
		target := filepath.Join(t.TempDir(), "untouched")
		if err := os.WriteFile(target, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(log.root, operationLogFilename("u1-link"))
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("local filesystem does not permit fixture symlinks: %v", err)
		}
		if _, err := log.read("u1-link"); err == nil {
			t.Fatal("symlink accepted as operations history")
		}
		if err := log.appendEntry("u1-link", entry); err == nil {
			t.Fatal("symlink accepted as an append target")
		}
		if data, err := os.ReadFile(target); err != nil || string(data) != "fixture" {
			t.Fatalf("symlink target changed: %v", err)
		}
	})
}
