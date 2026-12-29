package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/csmith/contempt/pkg/materials"
)

type changeSummary struct {
	rows strings.Builder
}

func (s *changeSummary) add(project string, changes []materials.Change) {
	// The BOM is a map, so its changes have no stable order.
	slices.SortFunc(changes, func(a, b materials.Change) int {
		return strings.Compare(a.Material, b.Material)
	})
	for _, change := range changes {
		fmt.Fprintf(&s.rows, "| %s | %s | %s | %s |\n",
			summaryCell(project), summaryCell(change.Material),
			summaryCell(change.Old), summaryCell(change.New))
	}
}

var cellReplacer = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "|", "\\|")

func summaryCell(value string) string {
	if value == "" {
		return "—"
	}

	// Keep names and versions in a single table cell, even with embedded backticks.
	value = cellReplacer.Replace(value)
	fence := strings.Repeat("`", strings.Count(value, "`")+1)
	return fence + " " + value + " " + fence
}

func (s *changeSummary) write(path string, stdout io.Writer) error {
	body := "No material changes detected.\n"
	if s.rows.Len() > 0 {
		body = "| Project | Material | Previous | Current |\n" +
			"| --- | --- | --- | --- |\n" + s.rows.String()
	}
	text := "## Contempt changes\n\n" + body
	if path == "" {
		_, err := io.WriteString(stdout, text)
		return err
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	// Other commands in this step may already have written to the summary.
	_, err = file.WriteString("\n" + text)
	return errors.Join(err, file.Close())
}
