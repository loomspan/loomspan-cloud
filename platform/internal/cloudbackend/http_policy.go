package cloudbackend

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
)

const publishBudget = 210 * time.Second

func (backend *Backend) responseBudget(request *http.Request) time.Duration {
	if request.Method != http.MethodPost {
		return 0
	}
	if request.URL.Path == mcpPath {
		return max(publishBudget, backend.publicInvokeBudget())
	}
	path, found := strings.CutPrefix(request.URL.Path, "/api/cloud/v1/applications/")
	if !found {
		return 0
	}
	application, operation, found := strings.Cut(path, "/")
	if !found || application == "" {
		return 0
	}
	switch operation {
	case publicationOperationPublish, publicationOperationRestart:
		return publishBudget
	case "invoke":
		return backend.publicInvokeBudget()
	default:
		return 0
	}
}

func (backend *Backend) publicInvokeBudget() time.Duration {
	if state := backend.runtime.Load(); state != nil {
		return state.Startup.MissionTimeout.PublicInvokeBudget()
	}
	return cloudconfig.DefaultMissionTimeoutPolicy().PublicInvokeBudget()
}

type httpArrivalTimeKey struct{}

func httpRequestArrival(ctx context.Context) time.Time {
	if value, ok := ctx.Value(httpArrivalTimeKey{}).(time.Time); ok {
		return value
	}
	return time.Now()
}

func (backend *Backend) applyHTTPPolicy(next http.Handler) http.Handler {
	return withResponseBudget(next, backend.responseBudget)
}

func withResponseBudget(next http.Handler, classify func(*http.Request) time.Duration) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		arrival := time.Now()
		budget := classify(request)
		if budget == 0 {
			next.ServeHTTP(writer, request)
			return
		}
		ctx, cancel := context.WithDeadline(context.WithValue(request.Context(), httpArrivalTimeKey{}, arrival), arrival.Add(budget))
		defer cancel()
		deadline, _ := ctx.Deadline()
		controller := http.NewResponseController(writer)
		_ = controller.SetReadDeadline(deadline)
		_ = controller.SetWriteDeadline(deadline)
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}
