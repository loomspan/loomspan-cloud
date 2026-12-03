package traceanalysis

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func TestRetainedSummaryBoundaries(t *testing.T) {
	const first = `{"recordType":"TRACE_STARTED","sessionId":"session","traceId":"trace","timestamp":23.999999999,"metadata":{"entryNamespace":"u1-app","entrySkill":"u1-app:echo","tracePath":"old.in-progress"}}` + "\n"
	const middle = `{"recordType":"FRAME_STARTED","metadata":{"executingNamespace":"u2-other"}}` + "\n" + "damaged middle record\n"
	terminal := func(policy, errored, outcome string) string {
		return fmt.Sprintf(`{"recordType":"TRACE_COMPLETED","sessionId":"session","traceId":"trace","timestamp":24.000000001,"metadata":{"outcome":%q,"persistencePolicy":%q,"errored":%s}}`+"\n", outcome, policy, errored)
	}
	for _, tc := range []struct {
		policy, errored, outcome string
		want                     RetainedEvidence
	}{
		{"ALWAYS", "true", "ABORTED", RetainedEligible},
		{"ALWAYS", "false", "FAILED", RetainedEligible},
		{"ONERROR", "true", "SUCCEEDED", RetainedEligible},
		{"ONERROR", "false", "FAILED", RetainedIneligible},
		{"NEVER", "true", "ABORTED", RetainedIneligible},
	} {
		t.Run(tc.policy+"/"+tc.errored, func(t *testing.T) {
			raw := first + middle + terminal(tc.policy, tc.errored, tc.outcome)
			summary, verdict, reason, err := ReadRetainedSummary(t.Context(), strings.NewReader(raw), int64(len(raw)), "u1-app", "session", "trace")
			if err != nil || reason != "" || verdict != tc.want ||
				summary != (RetainedSummary{"u1-app:echo", time.Unix(23, 999999999).UTC(), 2 * time.Nanosecond, tc.outcome}) {
				t.Fatalf("summary = %+v, verdict = %v, reason = %q, error = %v", summary, verdict, reason, err)
			}
		})
	}
	last := terminal("ALWAYS", "true", "SUCCEEDED")
	for name, raw := range map[string]string{
		"missing terminal":        first + middle,
		"partial terminal":        first + strings.TrimSuffix(last, "\n"),
		"null errored":            first + terminal("ALWAYS", "null", "SUCCEEDED"),
		"missing errored":         first + strings.Replace(last, `,"errored":true`, "", 1),
		"nonboolean errored":      first + terminal("ALWAYS", `"true"`, "SUCCEEDED"),
		"unknown policy":          first + terminal("always", "true", "SUCCEEDED"),
		"unknown outcome":         first + terminal("ALWAYS", "true", "PENDING"),
		"malformed":               first + "{invalid}\n",
		"record after completion": first + last + "{}\n",
		"blank after completion":  first + last + "\n",
		"wrong terminal IDs":      first + strings.Replace(last, `"trace"`, `"other"`, 1),
		"wrong start IDs":         strings.Replace(first, `"session"`, `"other"`, 1) + last,
		"wrong entry namespace":   strings.Replace(first, "u1-app", "u2-app", 1) + last,
		"blank entry skill":       strings.Replace(first, "u1-app:echo", " ", 1) + last,
		"invalid UTF-8":           strings.Replace(first, "u1-app:echo", "echo\xff", 1) + last,
		"inverted elapsed":        first + strings.Replace(last, "24.000000001", "1.000000001", 1),
		"overflowed elapsed":      first + strings.Replace(last, "24.000000001", "9999999999.000000001", 1),
		"string timestamp":        first + strings.Replace(last, "24.000000001", `"24.000000001"`, 1),
		"long start":              strings.Repeat(" ", maxPhysicalLineBytes) + first + last,
		"long last":               first + strings.Repeat(" ", maxPhysicalLineBytes) + last,
	} {
		t.Run(name, func(t *testing.T) {
			_, verdict, reason, err := ReadRetainedSummary(t.Context(), strings.NewReader(raw), int64(len(raw)), "u1-app", "session", "trace")
			if err != nil || verdict != RetainedMalformed || reason == "" {
				t.Fatalf("verdict = %v, reason = %q, error = %v", verdict, reason, err)
			}
		})
	}
	for _, raw := range []string{
		strings.Repeat(" ", maxPhysicalLineBytes+1-len(first)) + first + last,
		first + strings.Repeat(" ", maxPhysicalLineBytes+1-len(last)) + last,
	} {
		if _, verdict, reason, err := ReadRetainedSummary(t.Context(), strings.NewReader(raw), int64(len(raw)), "u1-app", "session", "trace"); err != nil || verdict != RetainedEligible {
			t.Fatalf("record at the allowed boundary: verdict = %v, reason = %q, error = %v", verdict, reason, err)
		}
	}
	const total = 3 << 30
	file := &retainedSparseReader{t: t, size: total, head: first, tail: "\n" + last}
	if _, verdict, reason, err := ReadRetainedSummary(t.Context(), file, total, "u1-app", "session", "trace"); err != nil || verdict != RetainedEligible || file.sampled > 8192 {
		t.Fatalf("sampled %d bytes, verdict = %v, reason = %q, error = %v", file.sampled, verdict, reason, err)
	}
}

type retainedSparseReader struct {
	t          *testing.T
	size       int64
	head, tail string
	sampled    int
}

func (file *retainedSparseReader) ReadAt(dst []byte, offset int64) (int, error) {
	file.t.Helper()
	file.sampled += len(dst)
	clear(dst)
	switch {
	case offset == 0:
		copy(dst, file.head)
	case offset+int64(len(dst)) == file.size:
		copy(dst[len(dst)-len(file.tail):], file.tail)
	default:
		file.t.Errorf("read traversed payload at offset %d", offset)
		return 0, io.ErrUnexpectedEOF
	}
	return len(dst), nil
}
