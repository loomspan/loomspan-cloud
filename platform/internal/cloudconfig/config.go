// Package cloudconfig reads the Full Cloud configuration mounted by the installer.
package cloudconfig

import (
	"errors"
	"math"
	"slices"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
)

const (
	DefaultPath            = "/etc/loomspan/config/cloud.yaml"
	PasswordPath           = "/etc/loomspan/postgres/password"
	EngineTLSDir           = "/etc/loomspan/engine-tls"
	EngineClientCert       = EngineTLSDir + "/tls.crt"
	EngineClientKey        = EngineTLSDir + "/tls.key"
	EngineTrustedCA        = EngineTLSDir + "/ca.crt"
	EngineSelector         = "app.kubernetes.io/name=execution-engine"
	PackRoot               = "/var/lib/loomspan/packs"
	ManualUploadsRoot      = "/var/lib/loomspan/manual-uploads"
	ApplicationHistoryPath = "/var/lib/loomspan/application-history/history.sqlite"
	EngineTraceRoot        = "/var/lib/loomspan/engine-traces"

	defaultQuotaBytes = 100_000_000
)

type Startup struct {
	Issuer                 string
	IssuerOrigin           string
	SupabasePublishableKey string
	Postgres               Postgres
	MissionTimeout         MissionTimeoutPolicy
}

type MissionTimeoutPolicy struct {
	Default time.Duration
	Maximum time.Duration
}

func DefaultMissionTimeoutPolicy() MissionTimeoutPolicy {
	return MissionTimeoutPolicy{Default: 60 * time.Second, Maximum: 120 * time.Second}
}

const publicInvokeAllowance = 30 * time.Second

func (policy MissionTimeoutPolicy) EngineInvokeBudget() time.Duration {
	return policy.Maximum + 15*time.Second
}

func (policy MissionTimeoutPolicy) PublicInvokeBudget() time.Duration {
	return policy.Maximum + publicInvokeAllowance
}

func (policy MissionTimeoutPolicy) Validate() error {
	if policy.Default <= 0 {
		return errors.New("startup.mission-timeout-default: expected a positive duration with an explicit unit")
	}
	if policy.Maximum <= 0 || policy.Maximum > math.MaxInt64-publicInvokeAllowance {
		return errors.New("startup.mission-timeout-maximum: expected a positive duration with room for the 30s public Invoke allowance")
	}
	if policy.Default > policy.Maximum {
		return errors.New("startup.mission-timeout-default must not exceed startup.mission-timeout-maximum")
	}
	return nil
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

// RetentionLimits contains only the limits used by scheduled cleanup.
type RetentionLimits struct {
	EngineTraceBytes int64 `json:"engineTraceBytes"`
	PackHistoryBytes int64 `json:"packHistoryBytes"`
}

func (config *Reloadable) RetentionSettings() (RetentionLimits, map[string]RetentionLimits, []string) {
	defaults := RetentionLimits{config.defaults.EngineTraceBytes, config.defaults.PackHistoryBytes}
	overrides := make(map[string]RetentionLimits, len(config.overrides))
	for namespace, quotas := range config.overrides {
		overrides[namespace] = RetentionLimits{quotas.EngineTraceBytes, quotas.PackHistoryBytes}
	}
	skips := make([]string, 0, len(config.skipped))
	for namespace := range config.skipped {
		if cloudidentity.ValidApplicationNamespace(namespace) {
			skips = append(skips, namespace)
		}
	}
	slices.Sort(skips)
	return defaults, overrides, skips
}
