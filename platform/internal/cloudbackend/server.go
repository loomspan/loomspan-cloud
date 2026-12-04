package cloudbackend

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/webhost"
)

const (
	DefaultListenAddress = ":8080"
	ReadinessPath        = "/readyz"
)

// Serve owns the listener and all Cloud startup work until the context ends.
func (backend *Backend) Serve(ctx context.Context, listener net.Listener, configPath string, logger *slog.Logger, dependencies StartupDependencies) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	internalListener := dependencies.retentionListener
	if internalListener == nil && dependencies.RetentionListenAddress != "" {
		var err error
		internalListener, err = net.Listen("tcp", dependencies.RetentionListenAddress)
		if err != nil {
			listener.Close()
			return fmt.Errorf("open retention listener: %w", err)
		}
	}
	var workers sync.WaitGroup
	traceRoot := dependencies.EngineTraceRoot
	if traceRoot == "" {
		traceRoot = cloudconfig.EngineTraceRoot
	}
	retained := newRetainedRuns(traceRoot, logger)
	retained.afterNamespace = dependencies.retainedAfterNamespace
	retained.afterCandidate = dependencies.retainedAfterCandidate
	retained.ticks = dependencies.retainedTicks
	retained.wrapOriginal = dependencies.retainedWrapOriginal
	backend.proxy.retained.Store(retained)
	defer backend.proxy.retained.Store(nil)
	backend.proxy.observer.retainedCompletion = retained.offer
	defer func() { backend.proxy.observer.retainedCompletion = nil }()
	workers.Go(func() { retained.run(ctx) })
	workers.Go(func() {
		startupLoop{
			path: configPath, logger: logger, deps: dependencies,
			placement: backend.publicationTarget, refresh: backend.RefreshEngine, controller: backend.placement, backend: backend,
		}.run(ctx, &backend.runtime)
	})
	if observer := &backend.proxy.observer; observer.source != nil {
		workers.Go(func() { observer.run(ctx, logger) })
	}

	server := &http.Server{
		Handler:           backend.applyHTTPPolicy(backend.servingHandler()),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	serverCount := 1
	listenerResults := make(chan error, 2)
	go func() { listenerResults <- serveCloudListener(ctx, cancel, server, listener) }()
	if internalListener != nil {
		serverCount++
		internal := &http.Server{
			Handler:      backend.retentionHandler(logger),
			ReadTimeout:  10 * time.Second,
			WriteTimeout: retentionRequestTimeout + 10*time.Second,
			IdleTimeout:  30 * time.Second,
			BaseContext:  func(net.Listener) context.Context { return ctx },
			ErrorLog:     slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
		}
		tlsDir := dependencies.retentionServerTLSDir
		if tlsDir == "" {
			tlsDir = RetentionServerTLSDir
		}
		tlsListener := tls.NewListener(internalListener, retentionServerTLS(tlsDir))
		go func() { listenerResults <- serveCloudListener(ctx, cancel, internal, tlsListener) }()
	}
	var serveErr error
	for range serverCount {
		serveErr = errors.Join(serveErr, <-listenerResults)
	}
	workers.Wait()
	var closeErr error
	if state := backend.runtime.Swap(nil); state != nil {
		state.deletions.waitForShutdown()
		state.staging.waitForShutdown()
		state.publications.waitForShutdown()
		closeErr = errors.Join(state.savedAnalysis.close(), state.history.close(), state.DB.Close())
	}
	return errors.Join(serveErr, closeErr)
}

func serveCloudListener(ctx context.Context, cancel context.CancelFunc, server *http.Server, listener net.Listener) error {
	shutdownDone := make(chan error, 1)
	go func() {
		<-ctx.Done()
		shutdownCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		err := server.Shutdown(shutdownCtx)
		if err != nil {
			err = errors.Join(err, server.Close())
		}
		shutdownDone <- err
	}()
	serveErr := server.Serve(listener)
	cancel()
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	return errors.Join(serveErr, <-shutdownDone)
}

func (backend *Backend) servingHandler() http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if isRetentionPath(request.URL.Path) {
			http.NotFound(writer, request)
			return
		}
		ready := backend.runtime.Load() != nil
		if request.URL.Path == ReadinessPath {
			writer.Header().Set("Cache-Control", "no-store")
			if request.Method != http.MethodGet && request.Method != http.MethodHead {
				writer.Header().Set("Allow", "GET, HEAD")
				writer.WriteHeader(http.StatusMethodNotAllowed)
			} else if ready {
				writer.WriteHeader(http.StatusOK)
			} else {
				writer.WriteHeader(http.StatusServiceUnavailable)
			}
			return
		}
		if !ready {
			_, pattern := backend.api.routes.Handler(request)
			switch pattern {
			case mcpPath, "GET " + mcpMetadataPath, "GET " + protectedResourcePath,
				"GET " + webhost.ProfilePath, "GET " + browserSessionPath,
				"POST " + createApplicationPath, "POST " + stageApplicationPath, "POST " + validateApplicationPath, "POST " + publishApplicationPath,
				"POST " + promotionApplicationPath,
				"POST " + savedUploadsPath, "GET " + savedUploadsPath, "GET " + savedUploadItemPath,
				"GET " + savedUploadRawPath, "DELETE " + savedUploadItemPath, "POST " + savedUploadAnalysisPath,
				"GET " + retainedRunsPath, "GET " + retainedRunPath, "GET " + retainedRunRawPath, "POST " + retainedRunAnalysisPath,
				"GET " + diagnosticExecutionsPath, "GET " + diagnosticExecutionPath, "GET " + diagnosticActivityPath, "POST " + diagnosticStreamPath,
				"GET " + createApplicationPath, "DELETE " + deleteApplicationPath,
				"GET " + applicationMembersPath, "PUT " + applicationMembersPath, "DELETE " + applicationMembersPath,
				"GET " + applicationSkillRolesPath, "PUT " + applicationSkillRolesPath, "DELETE " + applicationSkillRolesPath,
				"GET " + applicationSkillRoleGrantsPath, "PUT " + applicationSkillRoleGrantsPath, "DELETE " + applicationSkillRoleGrantsPath,
				"GET " + applicationIntegrationsPath, "POST " + applicationIntegrationsPath,
				"POST " + applicationIntegrationKeysPath, "DELETE " + applicationIntegrationKeyPath,
				"POST " + restartApplicationPath,
				"GET " + publicationRequestPath, "POST " + invokeApplicationPath,
				"GET " + applicationStatusPath, "GET " + applicationQuotasPath, "GET " + latestOperationPath, "PUT " + requestsSettingsPath,
				"GET " + executionViewsPath, "PUT " + executionViewsPath,
				"GET " + applicationDocumentationPath,
				"GET " + packHistoryPath, "GET " + packDownloadPath, "GET " + operationsLogPath,
				"GET " + invocationHistoryPath,
				"GET " + applicationVariablesPath, "PUT " + applicationVariablesPath, "DELETE " + applicationVariablesPath:
			default:
				http.Error(writer, "service unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		backend.Handler().ServeHTTP(writer, request)
	})
}
