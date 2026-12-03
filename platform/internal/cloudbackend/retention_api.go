package cloudbackend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
)

const (
	retentionPrefix         = "/internal/v1/retention"
	retentionSnapshotLimit  = 16 << 20
	retentionMutationLimit  = 4096
	retentionRequestTimeout = 2 * time.Minute
)

type retentionRemovals struct {
	count int
	bytes int64
}

type retentionSelection struct {
	Namespace  string `json:"namespace"`
	CreationID string `json:"creationId"`
}

func (selection retentionSelection) creation() retentionCreation {
	return retentionCreation{selection.Namespace, selection.CreationID}
}

type retentionSnapshot struct {
	Defaults  cloudconfig.RetentionLimits            `json:"defaults"`
	Overrides map[string]cloudconfig.RetentionLimits `json:"overrides"`
	Skips     []string                               `json:"skips"`
	Creations []retentionSelection                   `json:"creations"`
}

func (snapshot retentionSnapshot) validate() error {
	if snapshot.Overrides == nil || snapshot.Skips == nil || snapshot.Creations == nil ||
		snapshot.Defaults.EngineTraceBytes < 0 || snapshot.Defaults.PackHistoryBytes < 0 {
		return errors.New("invalid retention snapshot sections or defaults")
	}
	for namespace, limits := range snapshot.Overrides {
		if !cloudidentity.ValidApplicationNamespace(namespace) || limits.EngineTraceBytes < 0 || limits.PackHistoryBytes < 0 {
			return errors.New("invalid retention snapshot override")
		}
	}
	names := make(map[string]bool, len(snapshot.Skips)+len(snapshot.Creations))
	for _, namespace := range snapshot.Skips {
		_, override := snapshot.Overrides[namespace]
		if !cloudidentity.ValidApplicationNamespace(namespace) || names[namespace] || override {
			return errors.New("invalid retention snapshot skip")
		}
		names[namespace] = true
	}
	ids := make(map[string]bool, len(snapshot.Creations))
	for _, entry := range snapshot.Creations {
		if entry.creation().validate() != nil || names[entry.Namespace] || ids[entry.CreationID] {
			return errors.New("invalid retention snapshot creation")
		}
		names[entry.Namespace], ids[entry.CreationID] = true, true
	}
	return nil
}

func loadRetentionSnapshot(ctx context.Context, state *RuntimeState) (retentionSnapshot, error) {
	defaults, overrides, skips := state.Reloadable.RetentionSettings()
	snapshot := retentionSnapshot{defaults, overrides, skips, make([]retentionSelection, 0)}
	skipped := make(map[string]bool, len(skips))
	for _, namespace := range skips {
		skipped[namespace] = true
	}
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	rows, err := state.DB.QueryContext(ctx, `
		SELECT namespace, history_id::text FROM cloud_applications WHERE lifecycle_state = 'Active'
	`)
	if err != nil {
		return retentionSnapshot{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var entry retentionSelection
		if err := rows.Scan(&entry.Namespace, &entry.CreationID); err != nil {
			return retentionSnapshot{}, err
		}
		if !skipped[entry.Namespace] {
			snapshot.Creations = append(snapshot.Creations, entry)
		}
	}
	if err := rows.Err(); err != nil {
		return retentionSnapshot{}, err
	}
	if err := snapshot.validate(); err != nil {
		return retentionSnapshot{}, err
	}
	return snapshot, nil
}

func checkRetentionCreation(ctx context.Context, db *sql.DB, creation retentionCreation) error {
	ctx, cancel := context.WithTimeout(ctx, reportSQLTimeout)
	defer cancel()
	var active bool
	err := db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM cloud_applications
		WHERE namespace = $1 AND history_id = $2::uuid AND lifecycle_state = 'Active')
	`, creation.namespace, creation.historyID).Scan(&active)
	if err == nil && !active {
		return errRetentionIneligible
	}
	return err
}

func isRetentionPath(path string) bool {
	return path == retentionPrefix || strings.HasPrefix(path, retentionPrefix+"/")
}

type retentionPackRequest struct {
	retentionSelection
	Limit *int64 `json:"limit"`
}

type retentionObservationInput struct {
	Bytes      *int64    `json:"bytes"`
	MeasuredAt time.Time `json:"measuredAt"`
}

func (input retentionObservationInput) observation() (retentionObservation, bool) {
	if input.Bytes == nil || *input.Bytes < 0 || input.MeasuredAt.IsZero() {
		return retentionObservation{}, false
	}
	return retentionObservation{*input.Bytes, input.MeasuredAt}, true
}

type retentionReportRequest struct {
	retentionSelection
	retentionUsage
}

type retentionReportInput struct {
	retentionSelection
	Engine retentionObservationInput `json:"engine"`
	Packs  retentionObservationInput `json:"packs"`
}

var errInvalidRetentionRequest = errors.New("invalid retention request")
var errOlderRetentionReport = errors.New("retention measurements are older than the accepted report")

func readRetentionJSON(reader io.Reader, dst any) error {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return errors.New("unexpected data after retention JSON")
	}
	return nil
}

func (backend *Backend) retentionHandler(logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+retentionPrefix+"/snapshot", func(w http.ResponseWriter, r *http.Request) {
		state := backend.runtime.Load()
		if state == nil {
			writeMessage(w, http.StatusServiceUnavailable, "Retention snapshot unavailable.")
			return
		}
		snapshot, err := loadRetentionSnapshot(r.Context(), state)
		if err != nil {
			logger.Warn("Retention snapshot unavailable", "error", err)
			writeMessage(w, http.StatusServiceUnavailable, "Retention snapshot unavailable.")
			return
		}
		// Encode the entire projection before exposing any part of it.
		body, err := json.Marshal(snapshot)
		if err != nil || len(body) > retentionSnapshotLimit {
			logger.Warn("Retention snapshot exceeds encoding bounds", "error", err)
			writeMessage(w, http.StatusServiceUnavailable, "Retention snapshot unavailable.")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
	for _, step := range []string{"check", "trim-packs", "expire-history", "report"} {
		mux.HandleFunc("POST "+retentionPrefix+"/"+step, func(w http.ResponseWriter, r *http.Request) {
			state := backend.runtime.Load()
			if state == nil {
				writeMessage(w, http.StatusServiceUnavailable, "Retention service unavailable.")
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), retentionRequestTimeout)
			defer cancel()
			body := http.MaxBytesReader(w, r.Body, retentionMutationLimit)
			selection, result, err := runRetentionMutation(ctx, state, logger, step, body)
			switch {
			case err == nil && result == nil:
				w.WriteHeader(http.StatusNoContent)
			case err == nil:
				writeJSON(w, http.StatusOK, result)
			case errors.Is(err, errInvalidRetentionRequest):
				writeMessage(w, http.StatusBadRequest, "Invalid retention request.")
			case errors.Is(err, errRetentionIneligible), errors.Is(err, errOlderRetentionReport):
				writeMessage(w, http.StatusConflict, err.Error()+".")
			default:
				logger.Warn("Retention operation failed", "namespace", selection.Namespace, "step", step, "error", err)
				writeMessage(w, http.StatusInternalServerError, "Retention operation failed.")
			}
		})
	}
	return mux
}

func runRetentionMutation(ctx context.Context, state *RuntimeState, logger *slog.Logger,
	step string, body io.Reader,
) (retentionSelection, any, error) {
	switch step {
	case "check", "expire-history":
		var selection retentionSelection
		if readRetentionJSON(body, &selection) != nil || selection.creation().validate() != nil {
			return retentionSelection{}, nil, errInvalidRetentionRequest
		}
		if step == "check" {
			return selection, nil, checkRetentionCreation(ctx, state.DB, selection.creation())
		}
		return selection, nil, state.retention.expireHistory(ctx, selection.creation())
	case "trim-packs":
		var request retentionPackRequest
		if readRetentionJSON(body, &request) != nil || request.creation().validate() != nil ||
			request.Limit == nil || *request.Limit < 0 {
			return retentionSelection{}, nil, errInvalidRetentionRequest
		}
		measurement, err := state.retention.trimPacks(ctx, request.creation(), *request.Limit)
		if measurement.removed.count > 0 {
			logger.Info("Trimmed retained packs", "namespace", request.Namespace, "quotaBytes", *request.Limit,
				"removedCount", measurement.removed.count, "removedBytes", measurement.removed.bytes)
		}
		return request.retentionSelection, measurement, err
	case "report":
		var request retentionReportInput
		if readRetentionJSON(body, &request) != nil || request.creation().validate() != nil {
			return retentionSelection{}, nil, errInvalidRetentionRequest
		}
		engine, okEngine := request.Engine.observation()
		packs, okPacks := request.Packs.observation()
		if !okEngine || !okPacks {
			return retentionSelection{}, nil, errInvalidRetentionRequest
		}
		err := state.retention.withCreation(ctx, request.creation(), func(attempt context.Context, _ *sql.Tx) error {
			if err := attempt.Err(); err != nil {
				return err
			}
			if !state.retentionUsage.record(request.creation(), retentionUsage{engine, packs}) {
				return errOlderRetentionReport
			}
			return nil
		})
		return request.retentionSelection, nil, err
	default:
		return retentionSelection{}, nil, fmt.Errorf("unknown retention step %q", step)
	}
}
