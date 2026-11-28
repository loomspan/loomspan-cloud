// Command testissuer serves isolated HTTPS JWKS and mints short-lived fixture users.
package main

import (
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/testissuer"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: testissuer init|serve|mint|rotate -dir <fixture directory>")
	}
	command := args[0]
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	directory := flags.String("dir", "", "fixture state directory")
	issuer := flags.String("issuer", "", "HTTPS issuer URL for init")
	address := flags.String("listen", "127.0.0.1:8443", "HTTPS listening address for serve")
	user := flags.String("user", "owner", "owner or nonowner for mint")
	email := flags.String("email", "", "override the signed fixture email for mint")
	lifetime := flags.Duration("ttl", 5*time.Minute, "token lifetime for mint")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *directory == "" || flags.NArg() != 0 {
		return errors.New("a fixture -dir is required")
	}
	switch command {
	case "init":
		return testissuer.Initialize(*directory, *issuer)
	case "rotate":
		return testissuer.Rotate(*directory)
	case "serve", "mint":
	default:
		return fmt.Errorf("unknown fixture command %q", command)
	}
	installedIssuer, key, err := testissuer.Load(*directory)
	if err != nil {
		return err
	}
	if command == "mint" {
		var token string
		if *email != "" {
			token, err = key.MintEmail(installedIssuer, *email, time.Now(), *lifetime)
		} else {
			token, err = key.Mint(installedIssuer, *user, time.Now(), *lifetime)
		}
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(os.Stdout, token)
		return err
	}
	handler, err := testissuer.JWKSHandler(installedIssuer, key)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: *address, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	return server.ListenAndServeTLS(filepath.Join(*directory, testissuer.LeafFile), filepath.Join(*directory, testissuer.LeafKeyFile))
}
