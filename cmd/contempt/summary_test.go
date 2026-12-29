package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/csmith/contempt/pkg/materials"
)

func TestMarkdownSummary(t *testing.T) {
	var summary changeSummary
	summary.add("unchanged", nil)
	summary.add("base", []materials.Change{
		{Material: "z", Old: "1", New: "2"},
		{Material: "a", New: "2026.01.01-rc1"},
	})
	summary.add("app", []materials.Change{{Material: "image", Old: "v1", New: "v2"}})

	var stdout strings.Builder
	if err := summary.write("", &stdout); err != nil {
		t.Fatal(err)
	}
	want := "## Contempt changes\n\n" +
		"| Project | Material | Previous | Current |\n" +
		"| --- | --- | --- | --- |\n" +
		"| ` base ` | ` a ` | — | ` 2026.01.01-rc1 ` |\n" +
		"| ` base ` | ` z ` | ` 1 ` | ` 2 ` |\n" +
		"| ` app ` | ` image ` | ` v1 ` | ` v2 ` |\n"
	if stdout.String() != want {
		t.Fatalf("unexpected summary:\n%s", stdout.String())
	}
}

func TestMarkdownSummaryAppendsToStepFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "summary.md")
	if err := os.WriteFile(path, []byte("Previous output\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var summary changeSummary
	var stdout strings.Builder
	if err := summary.write(path, &stdout); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "Previous output\n\n## Contempt changes\n\nNo material changes detected.\n"
	if string(got) != want || stdout.Len() != 0 {
		t.Fatalf("step file = %q, stdout = %q", got, stdout.String())
	}
}

func TestSummaryCell(t *testing.T) {
	if got := summaryCell("a|b\r\nc`d"); got != "`` a\\|b c`d ``" {
		t.Fatalf("unexpected cell %q", got)
	}
}
