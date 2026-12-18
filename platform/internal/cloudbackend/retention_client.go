package cloudbackend

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
)

type retentionRequestContext struct{}

type retentionDial func(context.Context, string, string) (net.Conn, error)

func retryRetentionDial(dial retentionDial) retentionDial {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		// net/http detaches the dial context from request cancellation. A
		// connection here belongs to one exchange, so retain its deadline.
		if request, ok := ctx.Value(retentionRequestContext{}).(context.Context); ok {
			ctx = request
		}
		for attempt := 0; ; attempt++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			conn, err := dial(ctx, network, address)
			if err == nil || attempt == 2 {
				return conn, err
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(250 * time.Millisecond << attempt):
			}
		}
	}
}

type retentionPeer interface {
	snapshot(context.Context) (retentionSnapshot, error)
	check(context.Context, retentionSelection) error
	trimPacks(context.Context, retentionSelection, int64) (retentionObservation, error)
	expireHistory(context.Context, retentionSelection) error
	report(context.Context, retentionSelection, retentionUsage) error
}

type retentionClient struct {
	base string
	http *http.Client
}

func newRetentionClient(base, tlsDirectory string) (retentionClient, error) {
	cert, roots, err := readRetentionTLS(tlsDirectory)
	if err != nil {
		return retentionClient{}, err
	}
	transport := &http.Transport{
		// A fresh connection prevents Transport from retrying a failed exchange.
		// No proxy is selected from the worker's environment.
		DisableKeepAlives: true,
		DialContext:       retryRetentionDial((&net.Dialer{Timeout: 2 * time.Second}).DialContext),
		TLSClientConfig: &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{cert},
			RootCAs:      roots,
			ServerName:   retentionServerName,
		},
	}
	return retentionClient{base, &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (client retentionClient) call(ctx context.Context, method, step string, input, output any, limit int64) error {
	ctx, cancel := context.WithTimeout(ctx, retentionRequestTimeout)
	defer cancel()
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	ctx = context.WithValue(ctx, retentionRequestContext{}, ctx)
	request, err := http.NewRequestWithContext(ctx, method, client.base+retentionPrefix+"/"+step, body)
	if err != nil {
		return err
	}
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusConflict && step == "check" {
		return errRetentionIneligible
	}
	if output == nil && response.StatusCode == http.StatusNoContent {
		return nil
	}
	if output == nil || response.StatusCode != http.StatusOK {
		return fmt.Errorf("retention %s returned HTTP %d", step, response.StatusCode)
	}
	encoded, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return err
	}
	if int64(len(encoded)) > limit {
		return errors.New("retention response exceeds size limit")
	}
	return readRetentionJSON(bytes.NewReader(encoded), output)
}

type requiredRetentionLimits struct {
	EngineTraceBytes *int64 `json:"engineTraceBytes"`
	PackHistoryBytes *int64 `json:"packHistoryBytes"`
}

func (limits requiredRetentionLimits) values() (cloudconfig.RetentionLimits, error) {
	if limits.EngineTraceBytes == nil || limits.PackHistoryBytes == nil {
		return cloudconfig.RetentionLimits{}, errors.New("missing retention limit")
	}
	return cloudconfig.RetentionLimits{EngineTraceBytes: *limits.EngineTraceBytes, PackHistoryBytes: *limits.PackHistoryBytes}, nil
}

func (client retentionClient) snapshot(ctx context.Context) (retentionSnapshot, error) {
	var wire struct {
		Defaults  requiredRetentionLimits            `json:"defaults"`
		Overrides map[string]requiredRetentionLimits `json:"overrides"`
		Skips     []string                           `json:"skips"`
		Creations []retentionSelection               `json:"creations"`
	}
	if err := client.call(ctx, http.MethodGet, "snapshot", nil, &wire, retentionSnapshotLimit); err != nil {
		return retentionSnapshot{}, err
	}
	defaults, err := wire.Defaults.values()
	if err != nil {
		return retentionSnapshot{}, err
	}
	var overrides map[string]cloudconfig.RetentionLimits
	if wire.Overrides != nil {
		overrides = make(map[string]cloudconfig.RetentionLimits, len(wire.Overrides))
	}
	for namespace, limits := range wire.Overrides {
		values, err := limits.values()
		if err != nil {
			return retentionSnapshot{}, err
		}
		overrides[namespace] = values
	}
	snapshot := retentionSnapshot{defaults, overrides, wire.Skips, wire.Creations}
	return snapshot, snapshot.validate()
}

func (client retentionClient) check(ctx context.Context, selection retentionSelection) error {
	return client.call(ctx, http.MethodPost, "check", selection, nil, 0)
}

func (client retentionClient) trimPacks(ctx context.Context, selection retentionSelection, quota int64) (retentionObservation, error) {
	input := retentionPackRequest{selection, &quota}
	// The pack owner names its measurement explicitly in its reply.
	var output struct {
		EligibleBytes *int64    `json:"eligibleBytes"`
		MeasuredAt    time.Time `json:"measuredAt"`
	}
	if err := client.call(ctx, http.MethodPost, "trim-packs", input, &output, retentionMutationLimit); err != nil {
		return retentionObservation{}, err
	}
	observation, ok := (retentionObservationInput{output.EligibleBytes, output.MeasuredAt}).observation()
	if !ok {
		return retentionObservation{}, errors.New("invalid retained pack measurement")
	}
	return observation, nil
}

func (client retentionClient) expireHistory(ctx context.Context, selection retentionSelection) error {
	return client.call(ctx, http.MethodPost, "expire-history", selection, nil, 0)
}

func (client retentionClient) report(ctx context.Context, selection retentionSelection, usage retentionUsage) error {
	return client.call(ctx, http.MethodPost, "report", retentionReportRequest{selection, usage}, nil, 0)
}
