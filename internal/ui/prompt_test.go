package ui

import (
	"bufio"
	"strings"
	"testing"
)

func withInput(t *testing.T, input string) {
	t.Helper()
	old := stdin
	stdin = bufio.NewReader(strings.NewReader(input))
	t.Cleanup(func() { stdin = old })
}

func TestPromptKeepsSpaces(t *testing.T) {
	withInput(t, "Jane Doe\nsecond answer\n")
	if got := Prompt("name"); got != "Jane Doe" {
		t.Errorf("Prompt() = %q, want the whole line", got)
	}
	// The remainder of the first line must not leak into the next prompt
	if got := Prompt("again"); got != "second answer" {
		t.Errorf("second Prompt() = %q", got)
	}
}

func TestPromptWithDefault(t *testing.T) {
	withInput(t, "\n  custom value \n")
	if got := PromptWithDefault("x", "fallback"); got != "fallback" {
		t.Errorf("empty answer should use the default, got %q", got)
	}
	if got := PromptWithDefault("x", "fallback"); got != "custom value" {
		t.Errorf("got %q", got)
	}
}

func TestConfirm(t *testing.T) {
	withInput(t, "y\nYES\nn\n\nmaybe\n")
	for i, want := range []bool{true, true, false, false, false} {
		if got := Confirm("ok?"); got != want {
			t.Errorf("answer %d: Confirm() = %v, want %v", i, got, want)
		}
	}
}

func TestPromptAtEOF(t *testing.T) {
	withInput(t, "")
	if got := Prompt("x"); got != "" {
		t.Errorf("Prompt() at EOF = %q", got)
	}
	if Confirm("x") {
		t.Error("Confirm() at EOF must be false")
	}
}

func TestPromptPasswordFallsBackToLineInput(t *testing.T) {
	// stdin is not a terminal under "go test", so the line reader is used
	withInput(t, " ghp_secret_token \n")
	if got := PromptPassword("token"); got != "ghp_secret_token" {
		t.Errorf("PromptPassword() = %q", got)
	}
}

func TestRunSelectorWithoutItems(t *testing.T) {
	if idx, err := RunSelector("t", nil); err == nil || idx != -1 {
		t.Errorf("RunSelector(nil) = %d, %v; want -1 and an error", idx, err)
	}
}

func TestAsciiTitleSpellsGhox(t *testing.T) {
	if !strings.Contains(asciiTitle, "██████╗ ██╗  ██╗ ██████╗ ██╗  ██╗") {
		t.Errorf("banner does not spell GHOX:\n%s", asciiTitle)
	}
}
