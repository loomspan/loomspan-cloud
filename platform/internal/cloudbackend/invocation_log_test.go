package cloudbackend

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const invocationTestNamespace = "u41-history"

func testInvocationLog(t *testing.T, now func() time.Time) *invocationLog {
	t.Helper()
	return &invocationLog{root: t.TempDir(), logger: slog.New(slog.DiscardHandler), clock: now}
}

func fixtureInvocationEntry(at time.Time, skill string) invocationLogEntry {
	return invocationLogEntry{
		At: at, Skill: skill, Arguments: json.RawMessage(`{}`), Files: []invocationLogFile{},
		RoutingDecision: invocationEngineSelected, Interface: invocationREST, Email: "user@example.test",
	}
}

func TestInvocationLogStore(t *testing.T) {
	now := time.Now().UTC()
	log := testInvocationLog(t, func() time.Time { return now })
	path := filepath.Join(log.root, invocationLogFilename(invocationTestNamespace))
	empty, err := log.page(invocationTestNamespace, nil)
	if err != nil || empty.Entries == nil || len(empty.Entries) != 0 || empty.NextCursor != nil {
		t.Fatalf("missing file history = %+v, %v", empty, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read created a file: %v", err)
	}
	var writers sync.WaitGroup
	const writes = 24
	failures := make(chan error, writes)
	for i := range writes {
		writers.Go(func() {
			other := &invocationLog{root: log.root}
			failures <- other.appendEntry(invocationTestNamespace, fixtureInvocationEntry(now, fmt.Sprintf("parallel-%d", i)))
		})
	}
	writers.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	original := readInvocationFixtureFile(t, path)
	if bytes.Count(original, []byte{'\n'}) != writes {
		t.Fatalf("concurrent line count = %d", bytes.Count(original, []byte{'\n'}))
	}
	// Corruption, a valid line later in the same file, then an unfinished write.
	big := fixtureInvocationEntry(now, "large")
	big.Arguments = json.RawMessage(`{"ordinary":{"secret":"` + strings.Repeat("a", 70<<10) + `","values":[9007199254740993,null]}}`)
	encoded, err := json.Marshal(big)
	if err != nil {
		t.Fatal(err)
	}
	withTail := bytes.Join([][]byte{original, []byte("invalid\n{\"at\":\"2026-11-30T15:00:00Z\"}\n"), encoded, []byte("\n{\"unfinished\":")}, nil)
	if err := os.WriteFile(path, withTail, 0600); err != nil {
		t.Fatal(err)
	}
	page, err := log.page(invocationTestNamespace, nil)
	if err != nil || len(page.Entries) != writes+1 || page.Entries[0].Skill != big.Skill ||
		!bytes.Equal(page.Entries[0].Arguments, big.Arguments) {
		t.Fatalf("history did not preserve complete records after corruption, count=%d, err=%v", len(page.Entries), err)
	}
	seen := map[string]bool{}
	for _, entry := range page.Entries {
		if seen[entry.Skill] {
			t.Fatalf("duplicated invocation %q", entry.Skill)
		}
		seen[entry.Skill] = true
	}
	if !bytes.Equal(readInvocationFixtureFile(t, path), withTail) {
		t.Fatal("reading history changed the file")
	}
	if err := log.appendEntry(invocationTestNamespace, fixtureInvocationEntry(now, "after-tail")); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(readInvocationFixtureFile(t, path), append(withTail, '\n')) {
		t.Fatal("append failed to preserve the previous bytes and separate the tail")
	}
	page, err = log.page(invocationTestNamespace, nil)
	if err != nil || len(page.Entries) != writes+2 || page.Entries[0].Skill != "after-tail" {
		t.Fatalf("append after tail = %d records, %v", len(page.Entries), err)
	}
	if err := log.appendEntry("../escape", big); err == nil {
		t.Fatal("accepted a path instead of a namespace")
	}
	path = filepath.Join(log.root, invocationLogFilename("u42-directory"))
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := log.appendEntry("u42-directory", big); err == nil {
		t.Fatal("accepted a directory as the namespace log")
	}
}

func TestInvocationLogPaging(t *testing.T) {
	at := time.Now().UTC()
	now := at.Add(invocationRetention - 2*time.Nanosecond)
	log := testInvocationLog(t, func() time.Time { return now })
	add := func(when time.Time, skill string) {
		t.Helper()
		if err := log.appendEntry(invocationTestNamespace, fixtureInvocationEntry(when, skill)); err != nil {
			t.Fatal(err)
		}
	}
	const ties = 103
	add(at.Add(2*time.Second), "newer-first-write")
	for i := range ties {
		add(at, fmt.Sprintf("tie-%d", i))
	}
	add(at.Add(time.Second), "newer-last-write")
	add(at.Add(-time.Nanosecond), "older-original")
	add(at.Add(-time.Second), "expired")
	first, err := log.page(invocationTestNamespace, nil)
	if err != nil || len(first.Entries) != 50 || first.NextCursor == nil ||
		first.Entries[0].Skill != "newer-first-write" || first.Entries[1].Skill != "newer-last-write" ||
		first.Entries[2].Skill != "tie-102" || first.Entries[49].Skill != "tie-55" {
		t.Fatalf("wrong first page: %d entries, %v", len(first.Entries), err)
	}
	add(at, "new-tie")
	add(at.Add(-time.Nanosecond), "older-delayed-write")
	add(at.Add(time.Second/2), "later-arrival")
	reopened := &invocationLog{root: log.root, clock: log.clock}
	remaining := 56
	for next := first.NextCursor; next != nil; {
		page, err := reopened.page(invocationTestNamespace, next)
		if err != nil || len(page.Entries) != min(invocationPageSize, remaining) {
			t.Fatalf("unexpected continuation length %d, %v", len(page.Entries), err)
		}
		for _, entry := range page.Entries {
			remaining--
			want := "older-original"
			if remaining > 0 {
				want = fmt.Sprintf("tie-%d", remaining-1)
			}
			if entry.Skill != want {
				t.Fatalf("snapshot included a later append, skipped or duplicated an entry: %q", entry.Skill)
			}
		}
		next = page.NextCursor
	}
	if remaining != 0 {
		t.Fatalf("continuation left %d entries", remaining)
	}
	refreshed, err := reopened.page(invocationTestNamespace, nil)
	if err != nil || len(refreshed.Entries) != invocationPageSize || refreshed.Entries[2].Skill != "later-arrival" ||
		refreshed.Entries[3].Skill != "new-tie" {
		t.Fatalf("fresh history omitted later appends: %v", err)
	}
	now = at.Add(invocationRetention - time.Nanosecond)
	justBefore, err := reopened.page(invocationTestNamespace, nil)
	if err != nil || justBefore.Entries[3].Skill != "new-tie" {
		t.Fatalf("record vanished before reaching the cutoff: %v", err)
	}
	afterOlderExpiry, err := reopened.page(invocationTestNamespace, first.NextCursor)
	if err != nil || len(afterOlderExpiry.Entries) != invocationPageSize || afterOlderExpiry.NextCursor == nil {
		t.Fatalf("a newer entry below the cursor vanished as the older entry expired: %v", err)
	}
	tail, err := reopened.page(invocationTestNamespace, afterOlderExpiry.NextCursor)
	if err != nil || len(tail.Entries) != 5 || tail.Entries[4].Skill != "tie-0" || tail.NextCursor != nil {
		t.Fatalf("continuation lost eligible rows or retained the expired older row: %+v, %v", tail, err)
	}
	now = at.Add(invocationRetention)
	expiredContinuation, err := reopened.page(invocationTestNamespace, first.NextCursor)
	if err != nil || len(expiredContinuation.Entries) != 0 || expiredContinuation.NextCursor != nil {
		t.Fatalf("expired records below cursor survived: %v", err)
	}
	exact, err := reopened.page(invocationTestNamespace, nil)
	if err != nil || len(exact.Entries) != 3 {
		t.Fatalf("retention cutoff returned %d entries, %v", len(exact.Entries), err)
	}
	now = now.Add(3 * time.Second)
	terminal, err := reopened.page(invocationTestNamespace, nil)
	if err != nil || terminal.Entries == nil || len(terminal.Entries) != 0 || terminal.NextCursor != nil {
		t.Fatalf("final expiry page = %+v, %v", terminal, err)
	}
	cursor, err := readInvocationLogCursor(*first.NextCursor, invocationTestNamespace)
	if err != nil {
		t.Fatal(err)
	}
	encodeCursor := func(value invocationLogCursor) string {
		t.Helper()
		body, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(body)
	}
	wrongVersion, badOffset, badPrefix := cursor, cursor, cursor
	wrongVersion.Version, badOffset.Offset, badPrefix.Prefix = 2, -1, 1<<50
	for _, raw := range []string{"", "!", strings.Repeat("a", 513), encodeCursor(wrongVersion), encodeCursor(badOffset), encodeCursor(badPrefix)} {
		if _, err := reopened.page(invocationTestNamespace, &raw); !errors.Is(err, errInvocationHistoryCursor) {
			t.Fatalf("invalid cursor returned %v", err)
		}
	}
	if _, err := reopened.page("u42-missing", first.NextCursor); !errors.Is(err, errInvocationHistoryCursor) {
		t.Fatalf("cross-namespace cursor returned %v", err)
	}
	cursor.Namespace = "u42-missing"
	missing := encodeCursor(cursor)
	if _, err := reopened.page("u42-missing", &missing); !errors.Is(err, errInvocationHistoryCursor) {
		t.Fatalf("missing file cursor returned %v", err)
	}
}

func TestInvocationLogPagingLargeEntries(t *testing.T) {
	now := time.Now().UTC()
	log := testInvocationLog(t, func() time.Time { return now })
	write := func(skill, value string) {
		t.Helper()
		entry := fixtureInvocationEntry(now, skill)
		entry.Arguments = json.RawMessage(`{"value":"` + value + `","number":9007199254740993}`)
		if err := log.appendEntry(invocationTestNamespace, entry); err != nil {
			t.Fatal(err)
		}
	}
	ordinary := strings.Repeat("x", 11<<20)
	write("old", ordinary)
	write("middle", ordinary)
	// JSON encoding expands angle brackets in string values. This entry is
	// valid even though the encoded record exceeds the incoming body limit.
	escaped := strings.Repeat("<", 4<<20)
	write("new", escaped)

	var cursor *string
	for _, record := range []struct{ skill, value string }{{"new", escaped}, {"middle", ordinary}, {"old", ordinary}} {
		page, err := log.page(invocationTestNamespace, cursor)
		if err != nil || len(page.Entries) != 1 || page.Entries[0].Skill != record.skill {
			t.Fatalf("page for %q contains %d entries, error=%v", record.skill, len(page.Entries), err)
		}
		var args struct {
			Value  string
			Number json.Number
		}
		if err := json.Unmarshal(page.Entries[0].Arguments, &args); err != nil ||
			args.Value != record.value || args.Number != "9007199254740993" {
			t.Fatalf("argument changed for %q, error=%v", record.skill, err)
		}
		cursor = page.NextCursor
		if (cursor == nil) != (record.skill == "old") {
			t.Fatalf("unexpected terminal status after %q", record.skill)
		}
	}
}

func TestInvocationLogLockCrossProcess(t *testing.T) {
	if root := os.Getenv("LOOMSPAN_INVOCATION_TEST_LOCK_ROOT"); root != "" {
		dir, err := os.OpenRoot(root)
		if err != nil {
			t.Fatal(err)
		}
		defer dir.Close()
		file, err := openInvocationLogFile(dir, invocationLogFilename(invocationTestNamespace), true)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err := acquireInvocationLogLock(file); err != nil {
			t.Fatal(err)
		}
		fmt.Println("invocation lock acquired")
		if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
			t.Fatal(err)
		}
		if err := releaseInvocationLogLock(file); err != nil {
			t.Fatal(err)
		}
		log := &invocationLog{root: root}
		if err := log.appendEntry(invocationTestNamespace, fixtureInvocationEntry(time.Now(), "child")); err != nil {
			t.Fatal(err)
		}
		return
	}
	log := testInvocationLog(t, nil)
	entry := fixtureInvocationEntry(time.Now(), "before")
	if err := log.appendEntry(invocationTestNamespace, entry); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, executable, "-test.run=^TestInvocationLogLockCrossProcess$")
	child.Env = append(os.Environ(), "LOOMSPAN_INVOCATION_TEST_LOCK_ROOT="+log.root)
	input, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var diagnostics bytes.Buffer
	child.Stderr = &diagnostics
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			cancel()
			_ = child.Wait()
		}
	}()
	reader := bufio.NewReader(output)
	if ready, err := reader.ReadString('\n'); err != nil || strings.TrimSpace(ready) != "invocation lock acquired" {
		t.Fatalf("child did not acquire the lock: %q, %v", ready, err)
	}
	path := filepath.Join(log.root, invocationLogFilename(invocationTestNamespace))
	before := readInvocationFixtureFile(t, path)
	if err := log.appendEntry("u42-independent", entry); err != nil {
		t.Fatalf("unrelated namespace blocked: %v", err)
	}
	if page, err := log.page(invocationTestNamespace, nil); err != nil || len(page.Entries) != 1 {
		t.Fatalf("reading completed lines under the lock: entries=%d error=%v", len(page.Entries), err)
	}
	start := time.Now()
	if err := log.appendEntry(invocationTestNamespace, entry); err == nil || time.Since(start) < time.Second ||
		time.Since(start) > 4*time.Second || !bytes.Equal(readInvocationFixtureFile(t, path), before) {
		t.Fatalf("contended append must wait about one second without writing, elapsed=%v error=%v", time.Since(start), err)
	}
	parent := make(chan error, 1)
	beginning := make(chan struct{})
	entry.Skill = "parent"
	go func() {
		close(beginning)
		parent <- log.appendEntry(invocationTestNamespace, entry)
	}()
	<-beginning
	select {
	case err := <-parent:
		t.Fatalf("retry finished before the child released the lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := input.Close(); err != nil {
		t.Fatal(err)
	}
	if result, err := io.ReadAll(reader); err != nil || !bytes.Contains(result, []byte("PASS")) {
		t.Fatalf("cross-process writer result = %q, %v", result, err)
	}
	err = child.Wait()
	waited = true
	if err != nil {
		t.Fatalf("child writer failed: %v %s", err, diagnostics.String())
	}
	if err := <-parent; err != nil {
		t.Fatalf("append after releasing the lock failed: %v", err)
	}
	page, err := log.page(invocationTestNamespace, nil)
	if err != nil || len(page.Entries) != 3 {
		t.Fatalf("shared file must contain two untorn new lines: %d, %v", len(page.Entries), err)
	}
	seen := map[string]bool{}
	for _, record := range page.Entries {
		seen[record.Skill] = true
	}
	if !seen["before"] || !seen["parent"] || !seen["child"] {
		t.Fatalf("cross-process writer lost a record: %v", seen)
	}
}

func readInvocationFixtureFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
