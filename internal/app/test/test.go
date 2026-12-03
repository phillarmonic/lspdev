// Package test runs scenario suites for lspdev test: it loads every suite
// first, so an invalid one stops the run before any server starts, then
// runs each and reports the cases as text, JSON, or JUnit XML.
package test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/render/junit"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// Expand turns the command's arguments into suite files: a file as is,
// and a directory as every .yaml, .yml, and .json file directly in it,
// sorted. A file in a directory that holds a server snapshot rather than a
// suite is skipped, so a baseline kept beside the suites does not stop the
// run; naming one as an argument still reports what it is.
func Expand(args []string) ([]string, error) {
	var files []string
	for _, a := range args {
		info, err := os.Stat(a)
		if err != nil {
			return nil, errclass.Usage{Err: err, Msg: "suite"}
		}
		if !info.IsDir() {
			files = append(files, a)
			continue
		}
		entries, err := os.ReadDir(a)
		if err != nil {
			return nil, errclass.Usage{Err: err, Msg: "suite directory"}
		}
		var found, snapshots []string
		for _, e := range entries {
			switch strings.ToLower(filepath.Ext(e.Name())) {
			case ".yaml", ".yml", ".json":
				if !e.Type().IsRegular() {
					continue
				}
				p := filepath.Join(a, e.Name())
				// #nosec G304 -- a suite or snapshot in the directory the user named
				b, err := os.ReadFile(p)
				if err == nil && schema.IsSnapshot(b) {
					snapshots = append(snapshots, p)
					continue
				}
				found = append(found, p)
			}
		}
		if len(found) == 0 {
			switch len(snapshots) {
			case 0:
				return nil, errclass.Usage{Msg: a + " holds no .yaml, .yml, or .json suite"}
			case 1:
				return nil, errclass.Usage{Msg: a + " holds no suite; " + snapshots[0] + " is a server snapshot, not a scenario suite"}
			default:
				return nil, errclass.Usage{Msg: a + " holds no suite; these are server snapshots, not scenario suites: " + strings.Join(snapshots, ", ")}
			}
		}
		slices.Sort(found)
		files = append(files, found...)
	}
	if len(files) == 0 {
		return nil, errclass.Usage{Msg: "name at least one suite file or directory"}
	}
	return files, nil
}

// Run loads every file, then runs each suite in turn. The error is a
// usage error when a suite does not load or cannot start, and otherwise
// the exit class the cases earned.
func Run(ctx context.Context, files []string, opts runner.Options) (*runner.Result, error) {
	suites := make([]*schema.Suite, 0, len(files))
	var problems []error
	for _, f := range files {
		s, err := schema.LoadFile(f)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		suites = append(suites, s)
	}
	if len(problems) > 0 {
		return nil, errclass.Usage{Err: errors.Join(problems...)}
	}
	r := &runner.Result{Suites: []*runner.Suite{}}
	for i, s := range suites {
		out, err := runner.Run(ctx, s, files[i], opts)
		if err != nil {
			return r, fmt.Errorf("%s: %w", files[i], err)
		}
		r.Add(out)
	}
	return r, r.Err()
}

// JUnit converts a run to JUnit XML: one testsuite per suite file, one
// testcase per case and matrix cell, named "case [profile@spec]".
func JUnit(r *runner.Result) *junit.Suites {
	out := &junit.Suites{Name: "lspdev", Suites: []junit.Suite{}}
	for _, s := range r.Suites {
		js := junit.Suite{Name: s.Name, File: s.File, Cases: []junit.Case{}}
		for _, c := range s.Cases {
			jc := junit.Case{Name: fmt.Sprintf("%s [%s@%s]", c.Name, c.Client, c.Spec), Classname: s.Name, Time: junit.Seconds(c.Duration)}
			switch c.Status {
			case runner.Failed:
				kind := "assertion"
				if len(c.Violations) > 0 && strings.HasPrefix(c.Reason, "conformance") {
					kind = "conformance"
				}
				jc.Failure = &junit.Problem{Message: c.Reason, Type: kind, Text: details(c)}
			case runner.Errored:
				jc.Error = &junit.Problem{Message: c.Reason, Text: details(c)}
			case runner.Skipped:
				jc.Skipped = &junit.Skip{Message: c.Reason}
			}
			js.Cases = append(js.Cases, jc)
		}
		out.Add(js)
	}
	return out
}

// details is the case as the text report prints it.
func details(c *runner.Case) string {
	var b strings.Builder
	_ = runner.CaseText(&b, c)
	return b.String()
}
