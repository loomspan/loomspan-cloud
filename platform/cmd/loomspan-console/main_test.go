package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/console"
)

func TestRunRejectsInvalidReleaseBeforeListen(t *testing.T) {
	listened := false
	err := run(context.Background(), nil, &bytes.Buffer{}, runtimeDependencies{
		version: "development",
		verify:  func() error { return nil },
		serve: func(context.Context, console.Options) error {
			listened = true
			return nil
		},
	})
	if err == nil || listened {
		t.Fatalf("error=%v listened=%v", err, listened)
	}
}

func TestRunRejectsInvalidAssetsBeforeListen(t *testing.T) {
	listened := false
	sentinel := errors.New("invalid assets")
	err := run(context.Background(), nil, &bytes.Buffer{}, runtimeDependencies{
		version:              "1.0.0-beta.11",
		compatibilityVersion: "1.0.0-beta.10-SNAPSHOT",
		verify:               func() error { return sentinel },
		serve: func(context.Context, console.Options) error {
			listened = true
			return nil
		},
	})
	if !errors.Is(err, sentinel) || listened {
		t.Fatalf("error=%v listened=%v", err, listened)
	}
}

func TestRunRejectsUnresolvedFrameworkVersionBeforeListen(t *testing.T) {
	err := run(t.Context(), nil, &bytes.Buffer{}, runtimeDependencies{
		version: "1.0.0-beta.11", compatibilityVersion: "development",
		verify: func() error { return nil },
		serve: func(context.Context, console.Options) error {
			t.Fatal("started serving with an unresolved Framework compatibility version")
			return nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "Framework compatibility version") {
		t.Fatalf("unresolved Framework version error = %v", err)
	}
}

func TestRunStartsOnlyAfterAssetValidation(t *testing.T) {
	validated := false
	err := run(context.Background(), []string{"--listen", "127.0.0.1:0"}, &bytes.Buffer{}, runtimeDependencies{
		version:              "1.0.0-beta.11",
		compatibilityVersion: "1.0.0-beta.10-SNAPSHOT",
		verify: func() error {
			validated = true
			return nil
		},
		serve: func(context.Context, console.Options) error {
			if !validated {
				t.Fatal("listener invoked before asset validation")
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestVersionFlagPrintsInjectedProductVersion(t *testing.T) {
	var output bytes.Buffer
	listened := false
	err := run(context.Background(), []string{"--version"}, &output, runtimeDependencies{
		version:              "1.0.0-beta.11",
		compatibilityVersion: "1.0.0-beta.10-SNAPSHOT",
		verify:               func() error { return nil },
		serve: func(context.Context, console.Options) error {
			listened = true
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if output.String() != "1.0.0-beta.11\n" || listened {
		t.Fatalf("output=%q listened=%v", output.String(), listened)
	}
}

func TestVersionFlagCanAssertFrameworkCompatibility(t *testing.T) {
	const productVersion = "1.0.0-beta.11"
	const frameworkVersion = "1.0.0-beta.10-SNAPSHOT"
	const flag = "--expected-framework-compatibility-version"
	for _, test := range []struct {
		name      string
		arguments []string
		wantError string
	}{
		{"exact match", []string{"--version", flag, frameworkVersion}, ""},
		{"different linked version", []string{"--version", flag, productVersion}, "does not match expected"},
		{"blank assertion", []string{"--version", flag, ""}, "value must be nonblank"},
		{"requires version mode", []string{flag, frameworkVersion}, "requires --version"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			err := run(t.Context(), test.arguments, &output, runtimeDependencies{
				version:              productVersion,
				compatibilityVersion: frameworkVersion,
				verify:               func() error { return nil },
				serve: func(context.Context, console.Options) error {
					t.Fatal("a Framework compatibility assertion must not start the service")
					return nil
				},
			})
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) || output.Len() != 0 {
					t.Fatalf("output=%q error=%v; want only error containing %q", output.String(), err, test.wantError)
				}
			} else if err != nil || output.String() != productVersion+"\n" {
				t.Fatalf("output=%q error=%v; want product version", output.String(), err)
			}
		})
	}
}

func TestRunPassesCLIOverridesToService(t *testing.T) {
	var options console.Options
	applicationKey := "APPLICATION_KEY_12345678901234567890"
	err := run(context.Background(), []string{
		"--config", "profile.yaml",
		"--work-dir", "work",
		"--listen", "127.0.0.1:0",
		"--development-origin", "http://127.0.0.1:5173",
		"--no-open-browser",
		"--prompt-for-application-key",
		"--target-address", "http://127.0.0.1:8080/context",
	}, &bytes.Buffer{}, runtimeDependencies{
		version:              "1.0.0-beta.11",
		compatibilityVersion: "1.0.0-beta.10-SNAPSHOT",
		verify:               func() error { return nil },
		serve: func(_ context.Context, received console.Options) error {
			options = received
			return nil
		},
		lookupEnv: func(name string) string {
			if name != "LOOMSPAN_OBSERVABILITY_API_KEY" {
				t.Fatalf("unexpected environment lookup %q", name)
			}
			return applicationKey
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if options.ConfigPath != "profile.yaml" || options.WorkDirectory != "work" ||
		options.ListenOverride != "127.0.0.1:0" ||
		options.DevelopmentOrigin != "http://127.0.0.1:5173" ||
		options.TargetAddressDefault != "http://127.0.0.1:8080/context" ||
		options.ApplicationKeyDefault != applicationKey ||
		!options.NoOpenBrowser || !options.PromptForApplicationKey {
		t.Fatalf("options=%#v", options)
	}
}

func TestRunRejectsInvalidTargetFormDefaultsBeforeService(t *testing.T) {
	for _, test := range []struct {
		name      string
		arguments []string
		key       string
	}{
		{name: "address", arguments: []string{"--target-address", "localhost:8080"}},
		{name: "application key", key: "too-short"},
	} {
		t.Run(test.name, func(t *testing.T) {
			served := false
			err := run(context.Background(), test.arguments, &bytes.Buffer{}, runtimeDependencies{
				version:              "1.0.0-beta.11",
				compatibilityVersion: "1.0.0-beta.10-SNAPSHOT",
				verify:               func() error { return nil },
				serve: func(context.Context, console.Options) error {
					served = true
					return nil
				},
				lookupEnv: func(string) string { return test.key },
			})
			if err == nil || served {
				t.Fatalf("error=%v served=%v", err, served)
			}
		})
	}
}

func TestRunRejectsDevelopmentOriginBeforeService(t *testing.T) {
	served := false
	err := run(context.Background(), []string{"--development-origin", "http://localhost:5173"}, &bytes.Buffer{}, runtimeDependencies{
		version:              "1.0.0-beta.11",
		compatibilityVersion: "1.0.0-beta.10-SNAPSHOT",
		verify:               func() error { return nil },
		serve: func(context.Context, console.Options) error {
			served = true
			return nil
		},
	})
	if err == nil || served {
		t.Fatalf("error=%v served=%v", err, served)
	}
}
