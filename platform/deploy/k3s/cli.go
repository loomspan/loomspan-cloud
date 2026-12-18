package k3s

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/loomspan/loomspan-cloud/platform/internal/engineguard"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/credentialprompt"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
)

const usage = `Usage:
  loomspan-installer --version
  loomspan-installer check --context CONTEXT --cluster-issuer ISSUER
  loomspan-installer prepare --context CONTEXT
  loomspan-installer initialize --context CONTEXT --help
  loomspan-installer reconcile --context CONTEXT
  loomspan-installer recover --context CONTEXT --help

check inspects cluster prerequisites.
prepare applies namespaces and the guarded RuntimeClass.
render-egress prints the desired engine policy for planned maintenance.
verify-nodes probes the candidates in --network-profile before administrator labeling.
initialize bootstraps and deploys Full Cloud, then waits for both workloads.
reconcile updates an existing Full Cloud installation and waits for both workloads.
recover attaches restored Full Cloud storage and waits for both workloads.
`

var objectName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)

// DeploymentImages contains the immutable workload references supplied by the build.
type DeploymentImages struct {
	Backend, Engine string
}

// Run executes an installer command and returns its process exit code.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, defaults DeploymentImages) int {
	return run(ctx, args, stdout, stderr, defaults, func() ([]byte, error) {
		return credentialprompt.ReadInterruptible(ctx, os.Stdin, os.Stderr, "Saved Longhorn volume passphrase", "Longhorn volume passphrase")
	})
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, defaults DeploymentImages, prompt func() ([]byte, error)) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	name := args[0]
	switch name {
	case "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	case "--version":
		if len(args) != 1 {
			fmt.Fprintln(stderr, "--version accepts no arguments")
			return 2
		}
		fmt.Fprintln(stdout, release.ProductVersion())
		return 0
	case "render-egress", "verify-nodes", "check", "prepare", "initialize", "reconcile", "recover":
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
	network := flags.String("network-profile", os.Getenv("LOOMSPAN_NETWORK_PROFILE"), "administrator network profile JSON")
	clusterContext := flags.String("context", "", "kubectl context (required)")
	var issuer string
	requiresIssuer := name == "check" || name == "initialize" || name == "recover"
	if requiresIssuer {
		flags.StringVar(&issuer, "cluster-issuer", "", "cert-manager ClusterIssuer name (required)")
	}
	var options initializeOptions
	var recovery recoverOptions
	if name == "initialize" {
		options.flags(flags)
	}
	if name == "recover" {
		recovery.flags(flags, &options)
	}
	needsImages := name == "initialize" || name == "reconcile" || name == "recover"
	if needsImages {
		options.runtimeFlags(flags)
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
	if requiresIssuer {
		if issuer == "" {
			fmt.Fprintln(stderr, "--cluster-issuer is required.")
			return 2
		}
		if !validResourceName(issuer) {
			fmt.Fprintln(stderr, "--cluster-issuer must be a valid Kubernetes object name.")
			return 2
		}
	}
	if name == "initialize" {
		options.Issuer = issuer
		if err := options.validate(); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	if name == "recover" {
		options.Issuer = issuer
		if err := recovery.validate(flags, &options); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	if needsImages {
		if err := options.selectRuntime(flags, defaults); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}

	if name != "render-egress" {
		fmt.Fprintf(stdout, "Context: %s\n", *clusterContext)
	}
	kube := kubectl{contextName: *clusterContext}
	if name != "prepare" {
		profile, e := engineguard.Read(*network)
		if e != nil {
			fmt.Fprintln(stderr, "--network-profile:", e)
			return 1
		}
		kube.profile = profile
	}
	if name == "render-egress" {
		policy, err := engineEgressManifest(kube.profile)
		if err == nil {
			err = json.NewEncoder(stdout).Encode(policy)
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if name == "verify-nodes" {
		if e := networkPreflight(ctx, kube, true); e != nil {
			fmt.Fprintln(stderr, e)
			return 1
		}
		fmt.Fprintf(stdout, "Verified candidates. Administrator eligibility label %s=%s\n", engineguard.Label, kube.profile.Selector())
		return 0
	}
	if name == "check" {
		return check(ctx, kube, issuer, stdout)
	}
	if name == "initialize" {
		if _, err := initialize(ctx, kube, options, prompt); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := deployInitialized(ctx, kube, options); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "Full Cloud is ready. Console URL: https://%s\n", options.Hostname)
		return 0
	}
	if name == "reconcile" {
		hostname, err := reconcile(ctx, kube, options)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "Full Cloud is ready. Console URL: https://%s\n", hostname)
		return 0
	}
	if name == "recover" {
		if err := recoverCluster(ctx, kube, options, recovery, prompt); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "Cluster recovery complete\nConsole URL: https://%s\nOpen the Console and verify each application's Serving status.\n", options.Hostname)
		return 0
	}
	if err := prepare(ctx, kube); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, "Prepared namespaces loomspan-management and loomspan-engine.")
	return 0
}
