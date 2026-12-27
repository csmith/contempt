package template

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"text/template"

	"github.com/stretchr/testify/require"
)

func TestProjectOverrides(t *testing.T) {
	engine := NewEngine(slog.New(slog.DiscardHandler), fstest.MapFS{})
	engine.Register(func(BomWriter) template.FuncMap {
		return template.FuncMap{"image": func(name string) string { return "registry/" + name }}
	})

	check := func(overrides, image, output string) {
		t.Helper()
		dir := t.TempDir()
		path := filepath.Join(dir, "Dockerfile.gotpl")
		src := `FROM {{image (or .Base "base")}}
ARG VERSION={{or .Version "latest"}}`
		require.NoError(t, os.WriteFile(path, []byte(src), 0644))
		if overrides != "" {
			require.NoError(t, os.WriteFile(filepath.Join(dir, "OVERRIDE"), []byte(overrides), 0644))
		}

		calls, err := engine.DryRun(path)
		require.NoError(t, err)
		require.Equal(t, [][]any{{image}}, calls["image"])

		var out strings.Builder
		_, err = engine.Execute(&out, path)
		require.NoError(t, err)
		require.Equal(t, output, out.String())
	}

	check("# pinned\r\n\r\nBase = alpine\r\nVersion=3.24\r\n", "alpine", "FROM registry/alpine\nARG VERSION=3.24")
	check("", "base", "FROM registry/base\nARG VERSION=latest")
	check("Base=first\nBase=second\nVersion=a=b", "second", "FROM registry/second\nARG VERSION=a=b")
}

func TestMissingOverridePreservesNilData(t *testing.T) {
	engine := NewEngine(slog.New(slog.DiscardHandler), fstest.MapFS{})
	path := filepath.Join(t.TempDir(), "Containerfile.gotpl")
	require.NoError(t, os.WriteFile(path, []byte(`{{printf "%T" .}}`), 0644))
	var out strings.Builder
	_, err := engine.Execute(&out, path)
	require.NoError(t, err)
	require.Equal(t, "<nil>", out.String())
}

func TestMalformedOverride(t *testing.T) {
	engine := NewEngine(slog.New(slog.DiscardHandler), fstest.MapFS{})
	dir := t.TempDir()
	path := filepath.Join(dir, "Dockerfile.gotpl")
	require.NoError(t, os.WriteFile(path, []byte("FROM scratch"), 0644))
	for _, line := range []string{"missing separator", " =value"} {
		data := []byte("Base=alpine\n" + line)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "OVERRIDE"), data, 0644))
		_, err := engine.DryRun(path)
		require.ErrorContains(t, err, "OVERRIDE:2")
		_, err = engine.Execute(io.Discard, path)
		require.ErrorContains(t, err, "OVERRIDE:2")
	}
}
