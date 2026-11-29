// Package cloudconfig reads the Full Cloud configuration mounted by the installer.
package cloudconfig

import "time"

const (
	DefaultPath      = "/etc/loomspan/config/cloud.yaml"
	PasswordPath     = "/etc/loomspan/postgres/password"
	EngineTLSDir     = "/etc/loomspan/engine-tls"
	EngineClientCert = EngineTLSDir + "/tls.crt"
	EngineClientKey  = EngineTLSDir + "/tls.key"
	EngineTrustedCA  = EngineTLSDir + "/ca.crt"
	EngineSelector   = "app.kubernetes.io/name=execution-engine"
	PackRoot         = "/var/lib/loomspan/packs"
	EngineTraceRoot  = "/var/lib/loomspan/engine-traces"

	defaultQuotaBytes = 100_000_000
)

type Startup struct {
	Issuer         string
	Postgres       Postgres
	MissionTimeout MissionTimeoutPolicy
}

type MissionTimeoutPolicy struct {
	Default time.Duration
	Maximum time.Duration
}

func DefaultMissionTimeoutPolicy() MissionTimeoutPolicy {
	return MissionTimeoutPolicy{Default: 60 * time.Second, Maximum: 120 * time.Second}
}

type Postgres struct {
	Host         string
	Port         uint16
	Database     string
	User         string
	TLSMode      string
	RootCAFile   string
	PasswordFile string
}

type Quotas struct {
	ManualUploadBytes int64
	EngineTraceBytes  int64
	PackHistoryBytes  int64
}

// Reloadable is an immutable snapshot. QuotasFor returns false for a skipped namespace.
type Reloadable struct {
	interval  time.Duration
	defaults  Quotas
	overrides map[string]Quotas
	skipped   map[string]error
}

func (config *Reloadable) SubscriptionPermissionCheckInterval() time.Duration {
	return config.interval
}

func (config *Reloadable) QuotasFor(namespace string) (Quotas, bool) {
	if _, skipped := config.skipped[namespace]; skipped {
		return Quotas{}, false
	}
	if override, exists := config.overrides[namespace]; exists {
		return override, true
	}
	return config.defaults, true
}

func (config *Reloadable) InvalidOverrides(report func(string, error)) {
	for namespace, err := range config.skipped {
		report(namespace, err)
	}
}
