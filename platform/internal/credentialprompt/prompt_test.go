package credentialprompt

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

type fakeTerminal struct {
	fd     uintptr
	output bytes.Buffer
}

func (terminal *fakeTerminal) Fd() uintptr                     { return terminal.fd }
func (terminal *fakeTerminal) Write(value []byte) (int, error) { return terminal.output.Write(value) }

func TestPromptRequiresInteractiveTerminalReadsWithoutEchoAndSanitizesFailures(t *testing.T) {
	input := &fakeTerminal{fd: 1}
	output := &fakeTerminal{fd: 2}
	secret := []byte("LOOMSPAN_" + "TEST_APPLICATION_KEY_DO_NOT_LEAK_123456")
	value, err := read(input, output, "Application key", "application-key", functions{
		isTerminal:   func(int) bool { return true },
		readPassword: func(int) ([]byte, error) { return append([]byte(nil), secret...), nil },
	})
	if err != nil || !bytes.Equal(value, secret) {
		t.Fatalf("value was not returned: %v", err)
	}
	if output.output.String() != "Application key: \n" || strings.Contains(output.output.String(), string(secret)) {
		t.Fatalf("unsafe prompt output: %q", output.output.String())
	}
	_, err = read(input, output, "Application key", "application-key", functions{
		isTerminal:   func(int) bool { return true },
		readPassword: func(int) ([]byte, error) { return append([]byte(nil), secret...), errors.New(string(secret)) },
	})
	if err == nil || strings.Contains(err.Error(), string(secret)) {
		t.Fatalf("unsafe read failure: %v", err)
	}
}

func TestVolumePassphrasePrompt(t *testing.T) {
	input, output := &fakeTerminal{fd: 1}, &fakeTerminal{fd: 2}
	secret := []byte("synthetic volume passphrase")
	const label = "Saved Longhorn volume passphrase"
	calls := functions{
		isTerminal:   func(int) bool { return false },
		readPassword: func(int) ([]byte, error) { t.Fatal("read from noninteractive terminal"); return nil, nil },
	}
	if _, err := read(input, output, label, "Longhorn volume passphrase", calls); err == nil || !strings.Contains(err.Error(), "volume passphrase prompt") {
		t.Fatal("noninteractive prompt should identify the volume passphrase")
	}
	calls.isTerminal = func(int) bool { return true }
	calls.readPassword = func(int) ([]byte, error) { return append([]byte(nil), secret...), nil }
	value, err := read(input, output, label, "Longhorn volume passphrase", calls)
	if err != nil || !bytes.Equal(value, secret) || output.output.String() != label+": \n" {
		t.Fatal("volume passphrase must be read without echo")
	}
}
