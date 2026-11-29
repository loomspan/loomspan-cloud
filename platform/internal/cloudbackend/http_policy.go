package cloudbackend

import (
	"context"
	"net/http"
	"strings"
	"time"
)

const (
	publishBudget = 210 * time.Second
	invokeBudget  = 90 * time.Second
)

func responseBudget(request *http.Request) time.Duration {
	if request.Method != http.MethodPost {
		return 0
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
	case "publish":
		return publishBudget
	case "invoke":
		return invokeBudget
	default:
		return 0
	}
}

func applyHTTPPolicy(next http.Handler) http.Handler {
	return withResponseBudget(next, responseBudget)
}

func withResponseBudget(next http.Handler, classify func(*http.Request) time.Duration) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		budget := classify(request)
		if budget == 0 {
			next.ServeHTTP(writer, request)
			return
		}
		ctx, cancel := context.WithTimeout(request.Context(), budget)
		defer cancel()
		deadline, _ := ctx.Deadline()
		controller := http.NewResponseController(writer)
		_ = controller.SetReadDeadline(deadline)
		_ = controller.SetWriteDeadline(deadline)
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}
