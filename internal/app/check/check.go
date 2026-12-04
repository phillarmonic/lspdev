// Package check runs lspdev's zero-authoring conformance check: it opens a
// workspace on a server, sends every request the server's capabilities
// advertise at sample positions, applies the code actions it offers to a
// sandbox copy of the workspace, runs the whole lifecycle, and judges
// every frame with the conformance rules.
package check

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/probe"
	"github.com/phillarmonic/lspdev/internal/render/sarif"
)

// Defaults for Options.
const (
	DefaultMaxFiles       = 50
	DefaultRequestTimeout = 5 * time.Second
)

// Options tune a check.
type Options struct {
	// Workspace is the directory whose files are opened; it is also the
	// workspace root the server is told about.
	Workspace string
	// FailOn is the lowest severity that fails the check; empty means
	// error.
	FailOn engine.Severity
	// Include keeps the files whose name or path matches a glob.
	Include []string
	// Allow lists rules whose violations are counted as suppressed.
	Allow []string
	// MaxFiles bounds the files opened; zero means DefaultMaxFiles.
	MaxFiles int
	// Identifiers is how many identifiers to sample in each file.
	Identifiers int
	// Seed picks which identifiers; see probe.SampleOptions.
	Seed uint64
	// RequestTimeout bounds each probe; zero means DefaultRequestTimeout.
	RequestTimeout time.Duration
	// Quiet is how long diagnostics must stay unchanged to count as
	// settled after the files open.
	Quiet time.Duration
	// NoCommands skips workspace/executeCommand.
	NoCommands bool
	// Strict makes shape rules treat undeclared members as errors.
	Strict bool
}

// Cell is the check of one client profile against one LSP version.
type Cell struct {
	err      error
	Server   *ServerInfo    `json:"serverInfo,omitzero"`
	Report   *engine.Report `json:"report"`
	Spec     string         `json:"spec"`
	Client   string         `json:"clientProfile"`
	Encoding string         `json:"positionEncoding,omitzero"`
	// Error is why the session ended early, when it did.
	Error    string      `json:"error,omitzero"`
	Files    []string    `json:"files"`
	Coverage []probe.Use `json:"capabilities"`
	Actions  []Action    `json:"codeActions"`
	Requests int         `json:"requests"`
	Timeouts int         `json:"timeouts,omitzero"`
}

// ServerInfo is the server's self-description from initialize.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version,omitzero"`
}

// Action is one code action applied to the sandbox.
type Action struct {
	Title string `json:"title"`
	Kind  string `json:"kind,omitzero"`
	URI   string `json:"uri"`
	// Refused is why the edit could not be applied, when it could not.
	Refused string   `json:"refused,omitzero"`
	Changed []string `json:"changed,omitzero"`
	Applied bool     `json:"applied"`
}

// Result is what check prints.
type Result struct {
	Workspace string        `json:"workspace"`
	FailOn    string        `json:"failOn"`
	Cells     []*Cell       `json:"cells"`
	Counts    engine.Counts `json:"counts"`
	Skipped   int           `json:"skippedFiles,omitzero"`
}

// Run checks the server t names once per cell of the matrix. The error
// carries the exit class: a server that cannot be reached is a
// connection error, a rule that panicked is internal, and a violation at
// or above FailOn, or a broken lifecycle, is a protocol error.
func Run(ctx context.Context, t session.Target, cells []clientprofile.Cell, opts Options) (*Result, error) {
	if opts.FailOn == "" {
		opts.FailOn = engine.SeverityError
	}
	if opts.MaxFiles <= 0 {
		opts.MaxFiles = DefaultMaxFiles
	}
	if opts.RequestTimeout <= 0 {
		opts.RequestTimeout = DefaultRequestTimeout
	}
	files, skippedFiles, err := loadFiles(opts.Workspace, opts.Include, opts.MaxFiles)
	if err != nil {
		return nil, err
	}
	t.Root = opts.Workspace
	r := &Result{Workspace: opts.Workspace, FailOn: string(opts.FailOn), Skipped: skippedFiles, Cells: []*Cell{}}
	for _, cell := range cells {
		if err := ctx.Err(); err != nil {
			return r, errclass.Incomplete{Err: fmt.Errorf("check stopped before %s: %w", cell, err)}
		}
		c, err := runCell(ctx, t, cell, files, opts)
		if err != nil {
			return r, err
		}
		r.Cells = append(r.Cells, c)
		r.Counts.Error += c.Report.Counts.Error
		r.Counts.Warning += c.Report.Counts.Warning
		r.Counts.Info += c.Report.Counts.Info
	}
	return r, r.err(opts.FailOn)
}

// err is the exit class the whole matrix earned, worst first.
func (r *Result) err(failOn engine.Severity) error {
	var connection, protocol error
	failing := 0
	for _, c := range r.Cells {
		if err := c.Report.Err(); err != nil && errclass.ExitCode(err) == errclass.ExitInternal {
			return err
		}
		switch code := errclass.ExitCode(c.err); {
		case c.err == nil:
		case code == errclass.ExitConnection && connection == nil:
			connection = fmt.Errorf("%s@%s: %w", c.Client, c.Spec, c.err)
		case code != errclass.ExitConnection && protocol == nil:
			protocol = fmt.Errorf("%s@%s: %w", c.Client, c.Spec, c.err)
		}
		for _, v := range c.Report.Violations {
			if rank(v.Severity) >= rank(failOn) {
				failing++
			}
		}
	}
	switch {
	case connection != nil:
		return errclass.Connection{Err: connection}
	case failing > 0:
		return errclass.Protocol{Err: fmt.Errorf("%d conformance violation(s) at %s or above", failing, failOn)}
	case protocol != nil:
		if _, ok := errors.AsType[errclass.Classed](protocol); ok {
			return protocol
		}
		return errclass.Protocol{Err: protocol}
	}
	return nil
}

func rank(s engine.Severity) int {
	switch s {
	case engine.SeverityError:
		return 2
	case engine.SeverityWarning:
		return 1
	}
	return 0
}

// SARIF converts every cell's report into one SARIF log, one run per
// cell.
func (r *Result) SARIF(toolVersion string) *sarif.Log {
	var log *sarif.Log
	for _, c := range r.Cells {
		l := c.Report.SARIF(rulesOf(c.Report), toolVersion)
		run := &l.Runs[0]
		if run.Properties == nil {
			run.Properties = map[string]any{}
		}
		run.Properties["clientProfile"] = c.Client
		run.Properties["spec"] = c.Spec
		run.AutomationDetails = &sarif.AutomationDetails{ID: "lspdev/" + c.Client + "/" + c.Spec}
		if log == nil {
			log = l
			continue
		}
		log.Runs = append(log.Runs, *run)
	}
	if log == nil {
		log = sarif.New("lspdev", toolVersion, engine.InformationURI)
	}
	return log
}

// rulesOf describes every rule a report ran, in its order.
func rulesOf(rep *engine.Report) []engine.Meta {
	byID := map[string]engine.Meta{}
	for _, m := range engine.Default.Metas(rep.Spec) {
		byID[m.ID] = m
	}
	out := make([]engine.Meta, len(rep.Rules))
	for i, id := range rep.Rules {
		out[i] = byID[id]
	}
	return out
}
