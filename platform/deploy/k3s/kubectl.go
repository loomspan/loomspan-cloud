package k3s

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/loomspan/loomspan-cloud/platform/internal/engineguard"
	"io"
	"os/exec"
	"regexp"
	"time"
)

const requestTimeoutFlag = "--request-timeout=10s"

var kubeErrorCategory = regexp.MustCompile(`(?i)\b(forbidden|unauthorized|notfound|alreadyexists|invalid|conflict|timeout)\b`)

type kubectl struct {
	contextName string
	profile     engineguard.Profile
}

func (k kubectl) run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	return k.runWithin(ctx, 30*time.Second, stdin, args...)
}

func (k kubectl) runWithin(ctx context.Context, timeout time.Duration, stdin io.Reader, args ...string) ([]byte, error) {
	// Bound command startup and credential helpers as well as individual API requests.
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	command := exec.CommandContext(ctx, "kubectl", append([]string{"--context", k.contextName}, args...)...)
	command.Stdin = stdin
	command.WaitDelay = time.Second
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err == nil {
		return output, nil
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("kubectl %s: %w", args[0], ctx.Err())
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		category := kubeErrorCategory.Find(stderr.Bytes())
		if category != nil {
			return nil, fmt.Errorf("kubectl %s failed (%s, exit %d)", args[0], category, exitErr.ExitCode())
		}
		return nil, fmt.Errorf("kubectl %s failed (API or command error, exit %d)", args[0], exitErr.ExitCode())
	}
	return nil, fmt.Errorf("run kubectl %s: %w", args[0], err)
}

type kubeResource struct {
	kind, name, namespace string
}

func (r kubeResource) String() string {
	if r.namespace == "" {
		return r.kind + "/" + r.name
	}
	return r.namespace + "/" + r.kind + "/" + r.name
}

func readResource[T any](ctx context.Context, k kubectl, resource kubeResource) (*T, error) {
	args := []string{"get", resource.kind, resource.name, "--ignore-not-found"}
	if resource.namespace != "" {
		args = append(args, "-n", resource.namespace)
	}
	output, err := k.run(ctx, nil, append(args, "-o", "json", requestTimeoutFlag)...)
	if err != nil {
		return nil, err
	}
	output = bytes.TrimSpace(output)
	if len(output) == 0 {
		return nil, nil
	}
	var obj T
	if output[0] != '{' || json.Unmarshal(output, &obj) != nil {
		return nil, errors.New("kubectl returned invalid resource JSON")
	}
	return &obj, nil
}
