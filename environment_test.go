package pufferpanel

import (
	"bytes"
	"errors"
	"testing"
)

type testRunningEnvironment struct {
	EnvironmentImpl
	running bool
}

func (e testRunningEnvironment) IsRunningImpl(*Environment) (bool, error) {
	return e.running, nil
}

type testConsole struct {
	bytes.Buffer
}

func (*testConsole) Start()       {}
func (*testConsole) Close() error { return nil }

func TestExecuteInMainProcess(t *testing.T) {
	env := &Environment{Implementation: testRunningEnvironment{running: true}}
	if err := env.ExecuteInMainProcess("stop"); !errors.Is(err, ErrConsoleUnavailable) {
		t.Fatalf("expected unavailable console error, got %v", err)
	}

	console := &testConsole{}
	env.Console = console
	if err := env.ExecuteInMainProcess("stop"); err != nil {
		t.Fatal(err)
	}
	if got := console.String(); got != "stop\n" {
		t.Fatalf("console received %q", got)
	}

	env.Implementation = testRunningEnvironment{}
	if err := env.ExecuteInMainProcess("stop"); !errors.Is(err, ErrServerOffline) {
		t.Fatalf("expected offline error, got %v", err)
	}
}
