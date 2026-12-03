package cloudconfig

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRetentionConfigSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cloud.yaml")
	writeConfig(t, path, validStartup+`reloadable:
  quota-defaults: {engine-trace-bytes: 15, pack-history-bytes: 25, manual-upload-bytes: 99}
  application-overrides:
    u1-zero: {engine-trace-bytes: 0}
    u2-future: {pack-history-bytes: 0}
    u3-invalid: {manual-upload-bytes: -1}
    NOT-A-NAMESPACE: {engine-trace-bytes: 0}
`)
	_, config, err := ReadStartup(path)
	if err != nil {
		t.Fatal(err)
	}
	oldDefault, oldOverrides, oldSkips := config.RetentionSettings()
	if oldDefault != (RetentionLimits{15, 25}) ||
		!maps.Equal(oldOverrides, map[string]RetentionLimits{"u1-zero": {0, 25}, "u2-future": {15, 0}}) ||
		!slices.Equal(oldSkips, []string{"u3-invalid"}) {
		t.Fatalf("retention projection = %+v %+v %v", oldDefault, oldOverrides, oldSkips)
	}
	oldOverrides["u1-zero"] = RetentionLimits{99, 99}
	oldSkips[0] = "u9-new"
	_, overrides, skips := config.RetentionSettings()
	if overrides["u1-zero"] != (RetentionLimits{0, 25}) || !slices.Equal(skips, []string{"u3-invalid"}) {
		t.Fatal("editing the snapshot changed loaded settings")
	}
	writeConfig(t, path, validStartup+`reloadable:
  quota-defaults: {engine-trace-bytes: 35, pack-history-bytes: 45}
  application-overrides:
    u3-invalid: {engine-trace-bytes: 0}
`)
	next, err := ReadReloadable(path)
	if err != nil {
		t.Fatal(err)
	}
	defaults, accepted, corrected := next.RetentionSettings()
	if defaults != (RetentionLimits{35, 45}) || accepted["u3-invalid"] != (RetentionLimits{0, 45}) ||
		len(corrected) != 0 || overrides["u1-zero"] != (RetentionLimits{0, 25}) || skips[0] != "u3-invalid" {
		t.Fatalf("reloaded settings changed the earlier view or missed a correction: %v %v %v", defaults, accepted, corrected)
	}
}

const validStartup = `startup:
  issuer: https://offline.invalid/auth/v1
  supabase-publishable-key: sb_publishable_fixture
  postgres:
    host: db.invalid
    port: 5432
    database: fixture
    user: fixture
    password-file: /etc/loomspan/postgres/password
    tls:
      mode: verify-full
`

func TestMissionTimeoutStartupConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cloud.yaml")
	for _, test := range []struct {
		name, settings string
		want           MissionTimeoutPolicy
		field          string
	}{
		{"omitted", "", MissionTimeoutPolicy{60 * time.Second, 120 * time.Second}, ""},
		{"default only", "  mission-timeout-default: 90s\n", MissionTimeoutPolicy{90 * time.Second, 120 * time.Second}, ""},
		{"maximum only", "  mission-timeout-maximum: 80s\n", MissionTimeoutPolicy{60 * time.Second, 80 * time.Second}, ""},
		{"equal", "  mission-timeout-default: 90s\n  mission-timeout-maximum: 1m30s\n", MissionTimeoutPolicy{90 * time.Second, 90 * time.Second}, ""},
		{"mixed units", "  mission-timeout-default: 1250ms\n  mission-timeout-maximum: 1m10.125s\n", MissionTimeoutPolicy{1250 * time.Millisecond, 70125 * time.Millisecond}, ""},
		{"maximum below default", "  mission-timeout-maximum: 45s\n", MissionTimeoutPolicy{}, "startup.mission-timeout-maximum"},
		{"default above maximum", "  mission-timeout-default: 150s\n", MissionTimeoutPolicy{}, "startup.mission-timeout-default"},
		{"numeric", "  mission-timeout-default: 90\n", MissionTimeoutPolicy{}, "startup.mission-timeout-default"},
		{"quoted unitless", "  mission-timeout-default: '90'\n", MissionTimeoutPolicy{}, "startup.mission-timeout-default"},
		{"null", "  mission-timeout-default: null\n", MissionTimeoutPolicy{}, "startup.mission-timeout-default"},
		{"malformed", "  mission-timeout-maximum: tomorrow\n", MissionTimeoutPolicy{}, "startup.mission-timeout-maximum"},
		{"zero", "  mission-timeout-default: 0s\n", MissionTimeoutPolicy{}, "startup.mission-timeout-default"},
		{"negative", "  mission-timeout-default: -1s\n", MissionTimeoutPolicy{}, "startup.mission-timeout-default"},
	} {
		t.Run(test.name, func(t *testing.T) {
			writeConfig(t, path, strings.Replace(validStartup, "  issuer:", test.settings+"  issuer:", 1))
			startup, _, err := ReadStartup(path)
			if test.field != "" {
				if err == nil || !strings.Contains(err.Error(), test.field) {
					t.Fatalf("error = %v, want reference to %s", err, test.field)
				}
				return
			}
			if err != nil || startup.MissionTimeout != test.want {
				t.Fatalf("policy = %+v, %v; want %+v", startup.MissionTimeout, err, test.want)
			}
		})
	}
}

func TestProductionExample(t *testing.T) {
	startup, reloadable, err := ReadStartup("../../deploy/k3s/cloud.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if startup.Issuer != "https://project-ref.supabase.co/auth/v1" || startup.IssuerOrigin != "https://project-ref.supabase.co" ||
		startup.SupabasePublishableKey != "sb_publishable_replace-me" ||
		startup.Postgres.PasswordFile != PasswordPath || startup.Postgres.TLSMode != "verify-full" ||
		startup.Postgres.Port != 5432 || startup.MissionTimeout != DefaultMissionTimeoutPolicy() ||
		reloadable.SubscriptionPermissionCheckInterval() != 60*time.Second {
		t.Fatalf("wrong example values: %+v", startup)
	}
	for namespace, want := range map[string]Quotas{"u42-sales": {0, 100000000, 100000000}, "u42-other": {100000000, 100000000, 100000000}} {
		if got, ok := reloadable.QuotasFor(namespace); !ok || got != want {
			t.Errorf("QuotasFor(%q) = %+v, %v, want %+v", namespace, got, ok, want)
		}
	}
}

func TestStartupAndReloadValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cloud.yaml")
	cases := []struct{ old, replacement, field string }{
		{"https://offline.invalid/auth/v1", "https://", "startup.issuer"},
		{"https://offline.invalid/auth/v1", "https://offline.invalid:65536", "startup.issuer"},
		{"https://offline.invalid/auth/v1", "'https://offline.invalid:'", "startup.issuer"},
		{"https://offline.invalid/auth/v1", "https://offline.invalid:broken", "startup.issuer"},
		{"https://offline.invalid/auth/v1", "'https://[broken]/'", "startup.issuer"},
		{"https://offline.invalid/auth/v1", "https://::1", "startup.issuer"},
		{"https://offline.invalid/auth/v1", "http://offline.invalid/", "startup.issuer"},
		{"https://offline.invalid/auth/v1", "https://user@offline.invalid/", "startup.issuer"},
		{"https://offline.invalid/auth/v1", "https://offline.invalid/#frag", "startup.issuer"},
		{"https://offline.invalid/auth/v1", "https://offline.invalid/?query", "startup.issuer"},
		{"sb_publishable_fixture", "sb_secret_fixture", "startup.supabase-publishable-key"},
		{"sb_publishable_fixture", "sb_publishable_", "startup.supabase-publishable-key"},
		{"  supabase-publishable-key: sb_publishable_fixture\n", "", "startup.supabase-publishable-key"},
		{"https://offline.invalid/auth/v1", "offline.invalid", "startup.issuer"},
		{"https://offline.invalid/auth/v1", "''", "startup.issuer"},
		{"host: db.invalid", "host: '[::1]'", "startup.postgres.host"},
		{"port: 5432", "port: 0", "startup.postgres.port"},
		{"port: 5432", "port: 65536", "startup.postgres.port"},
		{"port: 5432", "port: '5432'", "startup.postgres.port"},
		{"port: 5432", "port: 5432\n    port: 1234", "startup.postgres.port"},
		{"port: 5432", "port: 5432\n    unknown: value", "startup.postgres"},
		{"port: 5432", "port: 5432\n    password: unused", "startup.postgres"},
		{"mode: verify-full", "mode: require", "startup.postgres.tls.mode"},
		{"mode: verify-full", "mode: disable\n      root-ca-file: /etc/ca.crt", "startup.postgres.tls.root-ca-file"},
		{"password-file: /etc/loomspan/postgres/password", "password-file: relative", "startup.postgres.password-file"},
		{"password-file: /etc/loomspan/postgres/password", "", "startup.postgres.password-file"},
		{"mode: verify-full\n", "mode: verify-full\n---\nreloadable: {}\n", "single YAML document"},
		{"mode: verify-full\n", "mode: verify-full\nstartup: {}\n", "duplicate field"},
		{"mode: verify-full\n", "mode: verify-full\nreloadable: [", "valid YAML document"},
		{"mode: verify-full\n", "mode: verify-full\nreloadable:\n  subscription-permission-check-interval: 0s\n", "interval"},
		{"mode: verify-full\n", "mode: verify-full\nreloadable:\n  quota-defaults:\n    engine-trace-bytes: 9223372036854775808\n", "engine-trace-bytes"},
		{"mode: verify-full\n", "mode: verify-full\nreloadable:\n  quota-defaults:\n    engine-trace-bytes: 1\n    engine-trace-bytes: 2\n", "duplicate field"},
		{"mode: verify-full\n", "mode: verify-full\nreloadable:\n  unknown: 0\n", "reloadable"},
	}
	for _, tc := range cases {
		t.Run(tc.replacement, func(t *testing.T) {
			writeConfig(t, path, strings.Replace(validStartup, tc.old, tc.replacement, 1))
			if _, _, err := ReadStartup(path); err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Errorf("got %v, want error for %q", err, tc.field)
			}
		})
	}
	for _, host := range []string{"::1", "127.0.0.1", "localhost", "Db-2026.example.", strings.Repeat("a", 63) + ".example"} {
		writeConfig(t, path, strings.Replace(validStartup, "host: db.invalid", "host: '"+host+"'", 1))
		if startup, _, err := ReadStartup(path); err != nil || startup.Postgres.Host != host {
			t.Errorf("valid PostgreSQL host %q was rejected or changed: %q, %v", host, startup.Postgres.Host, err)
		}
	}
	writeConfig(t, path, "startup: invalid-on-restart\nreloadable: {subscription-permission-check-interval: 4s}\n")
	if reloadable, err := ReadReloadable(path); err != nil || reloadable.SubscriptionPermissionCheckInterval() != 4*time.Second {
		t.Fatalf("independent reload failed: %v", err)
	}
	if _, _, err := ReadStartup(path); err == nil {
		t.Fatal("restart accepted invalid startup settings")
	}
}

func TestApplicationOverrideIsolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cloud.yaml")
	writeConfig(t, path, validStartup+`reloadable:
  quota-defaults:
    pack-history-bytes: 49
  application-overrides:
    u00042-future: {manual-upload-bytes: 0}
    u42-bad: {manual-upload-bytes: 10, pack-history-bytes: -1}
    u42-dup: {manual-upload-bytes: 1}
    u42-dup: {manual-upload-bytes: 2}
    u42-field: {manual-upload-bytes: 1, manual-upload-bytes: 2}
    u42-typo: {manual-upload-byte: 1}
    u42-overflow: {pack-history-bytes: 9223372036854775808}
    u42-float: {pack-history-bytes: 1.0}
    u42-claude: {}
    u42-é: {}
`)
	_, snapshot, err := ReadStartup(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, namespace := range []string{"u42-bad", "u42-dup", "u42-field", "u42-typo", "u42-overflow", "u42-float", "u42-claude", "u42-é"} {
		if _, ok := snapshot.QuotasFor(namespace); ok {
			t.Errorf("bad override %q was not skipped", namespace)
		}
	}
	if got, ok := snapshot.QuotasFor("u00042-future"); !ok || got != (Quotas{0, defaultQuotaBytes, 49}) {
		t.Fatalf("future literal namespace quotas = %+v, %v", got, ok)
	}
	if got, ok := snapshot.QuotasFor("u42-future"); !ok || got != (Quotas{defaultQuotaBytes, defaultQuotaBytes, 49}) {
		t.Fatalf("different namespace quotas = %+v, %v", got, ok)
	}
	writeConfig(t, path, `reloadable:
  quota-defaults: {manual-upload-bytes: 31}
  application-overrides:
    u42-bad: {pack-history-bytes: 0}
`)
	next, err := ReadReloadable(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := next.QuotasFor("u42-bad"); !ok || got != (Quotas{31, defaultQuotaBytes, 0}) {
		t.Fatalf("corrected override = %+v, %v", got, ok)
	}
	if got, ok := next.QuotasFor("u00042-future"); !ok || got != (Quotas{31, defaultQuotaBytes, defaultQuotaBytes}) {
		t.Fatalf("removed override = %+v, %v", got, ok)
	}
}

func writeConfig(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
