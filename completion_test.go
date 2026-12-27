package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestBashCompletion loads the script in a real bash, as pressing Tab would.
// The last word of each line is the one being completed.
func TestBashCompletion(t *testing.T) {
	h := newHarness(t)
	script, _ := h.run(0, "completion", "bash")
	scriptPath := filepath.Join(t.TempDir(), "completion")
	if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	empty := t.TempDir()
	if err := os.Mkdir(filepath.Join(data, "reseat"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"work", "personal"} {
		if err := os.WriteFile(filepath.Join(data, "reseat", name+".json"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		data  string
		words []string
		want  string
	}{
		{data, []string{""}, "save restore list delete autostart completion help"},
		{data, []string{"re"}, "restore"},
		{data, []string{"restore", ""}, "personal work"},
		{data, []string{"restore", "w"}, "work"},
		{data, []string{"restore", "-"}, "--dry-run"},
		{data, []string{"restore", "work", ""}, "--dry-run"},
		{data, []string{"restore", "--dry-run", ""}, "personal work"},
		{data, []string{"restore", "work", "--dry-run", ""}, ""},
		{data, []string{"save", "--"}, "--force"},
		{data, []string{"delete", ""}, "personal work"},
		{data, []string{"delete", "work", ""}, ""},
		{data, []string{"autostart", ""}, "personal work --off"},
		{data, []string{"autostart", "work", ""}, ""},
		{data, []string{"completion", ""}, "bash"},
		{data, []string{"list", ""}, ""},
		{empty, []string{"restore", ""}, ""},
	}
	for _, test := range tests {
		cmd := exec.Command("bash", append([]string{"--norc", "-c", `
source "$1"; shift
COMP_WORDS=(reseat "$@"); COMP_CWORD=$#
_reseat
echo "${COMPREPLY[*]}"`, "bash", scriptPath}, test.words...)...)
		cmd.Env = append(os.Environ(), "XDG_DATA_HOME="+test.data)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%q: %v: %s", test.words, err, out)
		}
		if got := strings.TrimSpace(string(out)); got != test.want {
			t.Errorf("reseat %s<Tab>: got %q, want %q", strings.Join(test.words, " "), got, test.want)
		}
	}
}

func TestCompletionUsage(t *testing.T) {
	h := newHarness(t)
	h.run(2, "completion")
	h.run(2, "completion", "fish")
}
