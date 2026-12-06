package k3s

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const usage = `Usage:
  loomspan-installer check --context CONTEXT --cluster-issuer ISSUER
  loomspan-installer prepare --context CONTEXT

check inspects cluster prerequisites.
prepare applies the Loomspan namespaces.
`

var objectName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)

// Run executes an installer command and returns its process exit code.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	name := args[0]
	switch name {
	case "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	case "check", "prepare":
	default:
		fmt.Fprintf(stderr, "Unknown command %q.\n%s", name, usage)
		return 2
	}

	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Usage of loomspan-installer %s:\n", name)
		flags.PrintDefaults()
	}
	clusterContext := flags.String("context", "", "kubectl context (required)")
	var issuer string
	if name == "check" {
		flags.StringVar(&issuer, "cluster-issuer", "", "cert-manager ClusterIssuer name (required)")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "Unexpected positional argument %q.\n", flags.Arg(0))
		return 2
	}
	if strings.TrimSpace(*clusterContext) == "" {
		fmt.Fprintln(stderr, "--context is required.")
		return 2
	}
	if name == "check" {
		if issuer == "" {
			fmt.Fprintln(stderr, "--cluster-issuer is required.")
			return 2
		}
		if len(issuer) > 253 || !objectName.MatchString(issuer) {
			fmt.Fprintln(stderr, "--cluster-issuer must be a valid Kubernetes object name.")
			return 2
		}
	}

	fmt.Fprintf(stdout, "Context: %s\n", *clusterContext)
	kube := kubectl{contextName: *clusterContext}
	if name == "check" {
		return check(ctx, kube, issuer, stdout)
	}
	if err := prepare(ctx, kube); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, "Prepared namespaces loomspan-management and loomspan-engine.")
	return 0
}
