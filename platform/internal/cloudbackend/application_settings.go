package cloudbackend

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
)

var errInvalidTracePolicy = errors.New("Trace persistence policy must be NEVER, ONERROR, or ALWAYS.")
var errInvalidMissionTimeout = errors.New("The override must have an explicit unit and be positive and below the Framework maximum.")

func setRequestsEnabled(ctx context.Context, db *sql.DB, admitted Application, enabled bool) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	namespace := admitted.Namespace
	app, err := lockAdmittedApplication(ctx, tx, admitted)
	if err != nil || app.RequestsEnabled == enabled {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE cloud_applications SET requests_enabled = $2 WHERE namespace = $1", namespace, enabled); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func setTracePersistencePolicy(ctx context.Context, db *sql.DB, admitted Application, policy string) error {
	switch policy {
	case "NEVER", "ONERROR", "ALWAYS":
	default:
		return errInvalidTracePolicy
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := lockAdmittedApplication(ctx, tx, admitted); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE cloud_applications SET trace_persistence = $2 WHERE namespace = $1", admitted.Namespace, policy); err != nil {
		return err
	}
	return tx.Commit()
}

func setMissionTimeoutOverride(ctx context.Context, db *sql.DB, admitted Application, policy cloudconfig.MissionTimeoutPolicy, input *string) error {
	var override *time.Duration
	if input != nil {
		duration, err := time.ParseDuration(*input)
		if err != nil || duration <= 0 || duration >= policy.Maximum {
			return errInvalidMissionTimeout
		}
		override = &duration
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := lockAdmittedApplication(ctx, tx, admitted); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE cloud_applications SET mission_timeout_override_ns = $2 WHERE namespace = $1", admitted.Namespace, override); err != nil {
		return err
	}
	return tx.Commit()
}

func effectiveMissionTimeout(policy cloudconfig.MissionTimeoutPolicy, override *time.Duration) time.Duration {
	if override == nil {
		return policy.Default
	}
	return min(*override, policy.Maximum)
}

// Spring's simple duration parser requires an integer followed by its unit.
func missionTimeoutString(duration time.Duration) string {
	if duration%time.Second == 0 {
		return strconv.FormatInt(int64(duration/time.Second), 10) + "s"
	}
	if duration%time.Millisecond == 0 {
		return strconv.FormatInt(duration.Milliseconds(), 10) + "ms"
	}
	return strconv.FormatInt(duration.Nanoseconds(), 10) + "ns"
}

type missionTimeoutStatus struct {
	Override     *string `json:"override"`
	Maximum      string  `json:"maximum"`
	Effective    string  `json:"effective"`
	AboveMaximum bool    `json:"aboveMaximum"`
	Active       *string `json:"active"`
}

func applicationMissionTimeoutStatus(app Application, policy cloudconfig.MissionTimeoutPolicy,
	active *applicationclient.NamespacePublication,
) missionTimeoutStatus {
	result := missionTimeoutStatus{
		Maximum:   missionTimeoutString(policy.Maximum),
		Effective: missionTimeoutString(effectiveMissionTimeout(policy, app.MissionTimeoutOverride)),
	}
	if app.MissionTimeoutOverride != nil {
		override := missionTimeoutString(*app.MissionTimeoutOverride)
		result.Override = &override
		result.AboveMaximum = *app.MissionTimeoutOverride > policy.Maximum
	}
	if active != nil {
		result.Active = &active.MissionTimeout
	}
	return result
}
