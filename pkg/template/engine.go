package template

import (
	"errors"
	"fmt"
	"github.com/csmith/contempt/pkg/materials"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"text/template"
)

// Engine is responsible for evaluating templates and producing outputs.
type Engine struct {
	logger    *slog.Logger
	functions template.FuncMap
	bom       materials.BOM
	includes  fs.FS
}

// NewEngine creates a new templating engine that will read template includes
// from the given file system.
func NewEngine(logger *slog.Logger, includes fs.FS) *Engine {
	return &Engine{
		logger:    logger.With("component", "template.Engine"),
		includes:  includes,
		functions: make(template.FuncMap),
	}
}

// Register registers functions for use in templates. The FunctionSource is
// given a BomWriter that it should call whenever functions are called that
// depend on some material.
//
// If Register is called with sources that return functions with conflicting
// names, later instances of the functions replace earlier ones.
func (e *Engine) Register(source FunctionSource) {
	functions := source(e.writeMaterial)

	for i := range functions {
		e.logger.Debug("registered template function", "name", i)
		e.functions[i] = functions[i]
	}
}

// DryRun parses and executes the template at the given path, but wraps all
// registered functions with no-ops that simply record their arguments.
func (e *Engine) DryRun(path string) (map[string][][]any, error) {
	e.logger.Debug("dry run of template", "path", path)
	tpl := template.New(filepath.Base(path))
	dryFuncs := template.FuncMap{}
	calls := make(map[string][][]any)

	for f := range e.functions {
		out := reflect.ValueOf(e.functions[f]).Type().Out(0).Kind()
		if out == reflect.String {
			dryFuncs[f] = func(args ...any) string {
				calls[f] = append(calls[f], args)
				return ""
			}
		} else if out == reflect.Slice {
			dryFuncs[f] = func(args ...any) []string {
				calls[f] = append(calls[f], args)
				return nil
			}
		} else if out == reflect.Map {
			dryFuncs[f] = func(args ...any) map[string]string {
				calls[f] = append(calls[f], args)
				return nil
			}
		} else if out == reflect.Int {
			dryFuncs[f] = func(args ...any) int {
				calls[f] = append(calls[f], args)
				return 0
			}
		} else {
			return nil, fmt.Errorf("template function %s has unsupported return type: %v", f, out)
		}
	}

	tpl.Funcs(dryFuncs)

	// Parse includes
	if _, err := tpl.ParseFS(e.includes, "*.gotpl"); err != nil {
		if !strings.Contains(err.Error(), "pattern matches no files") {
			// Urgh.
			e.logger.Error("failed to parse included templates", "err", err, "dry-run", true)
			return nil, err
		}
	}

	// Parse the actual template
	if _, err := tpl.ParseFiles(path); err != nil {
		e.logger.Error("failed to parse template", "path", path, "err", err, "dry-run", true)
		return nil, err
	}

	// Reset the BOM and execute the template
	e.bom = make(materials.BOM)
	err := executeTemplate(tpl, io.Discard, path)
	if err != nil {
		e.logger.Error("failed to execute template", "path", path, "err", err, "dry-run", true)
		return nil, err
	}

	return calls, err
}

// Execute parses the template at the given path, executes it, and writes it to
// the given writer.
//
// As the template is being executed, functions registered with [Register] may
// call their [BomWriter] to add material to the bill. These materials are
// collated and returned once the template has been executed.
//
// Because of the way materials are gathered, the Execute method is not thread
// safe.
func (e *Engine) Execute(out io.Writer, path string) (materials.BOM, error) {
	e.logger.Debug("executing template", "path", path)
	tpl := template.New(filepath.Base(path))
	tpl.Funcs(e.functions)

	// Parse includes
	if _, err := tpl.ParseFS(e.includes, "*.gotpl"); err != nil {
		if !strings.Contains(err.Error(), "pattern matches no files") {
			// Urgh.
			e.logger.Error("failed to parse included templates", "err", err)
			return nil, err
		}
	}

	// Parse the actual template
	if _, err := tpl.ParseFiles(path); err != nil {
		e.logger.Error("failed to parse template", "path", path, "err", err)
		return nil, err
	}

	// Reset the BOM and execute the template
	e.bom = make(materials.BOM)
	err := executeTemplate(tpl, out, path)
	if err != nil {
		e.logger.Error("failed to execute template", "path", path, "err", err)
		return nil, err
	}

	return e.bom, err
}

// Use the same project-local fields for dependency discovery and rendering.
func executeTemplate(tpl *template.Template, out io.Writer, path string) error {
	name := filepath.Base(path)
	overrides := filepath.Join(filepath.Dir(path), "OVERRIDE")
	data, err := os.ReadFile(overrides)
	if errors.Is(err, fs.ErrNotExist) {
		return tpl.ExecuteTemplate(out, name, nil)
	}
	if err != nil {
		return err
	}

	fields := make(map[string]string)
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return fmt.Errorf("%s:%d: expected key=value", overrides, i+1)
		}
		fields[key] = strings.TrimSpace(value)
	}
	return tpl.ExecuteTemplate(out, name, fields)
}

func (e *Engine) writeMaterial(material, version string) {
	e.logger.Debug("gathered material", "material", material, "version", version)
	e.bom[material] = version
}

type FunctionSource = func(BomWriter) template.FuncMap

type BomWriter = func(material, version string)
