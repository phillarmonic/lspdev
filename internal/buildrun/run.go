package buildrun

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// Class is why a build finished.
type Class string

// Classes.
const (
	ClassOK       Class = "ok"
	ClassNotFound Class = "command_not_found"
	ClassNonzero  Class = "nonzero"
	ClassTimeout  Class = "timeout"
	ClassCanceled Class = "canceled"
	ClassUsage    Class = "usage"
)

// OutPlaceholder in a build argv is replaced with the staging path, so
// the build writes there instead of over the last good artifact.
const OutPlaceholder = "{out}"

// Spec is one build. Argv is never passed through a shell.
type Spec struct {
	// LookPath and Run replace exec.LookPath and running the command, for
	// tests.
	LookPath func(string) (string, error)
	Run      func(ctx context.Context, argv []string, dir string, env []string, stdout, stderr io.Writer) error
	Env      map[string]string
	Dir      string
	// Artifact is where the good build lives. When set, the build writes
	// to Artifact plus ".next" through {out}, and the file is renamed over
	// Artifact only when the build succeeds.
	Artifact    string
	Argv        []string
	Timeout     time.Duration
	OutputLimit int
}

// Staging is where a build of spec writes before it is promoted.
func (s Spec) Staging() string {
	if s.Artifact == "" {
		return ""
	}
	return s.Artifact + ".next"
}

// Result is one classified build.
type Result struct {
	Err           error
	Stdout        string
	Stderr        string
	Class         Class
	Duration      time.Duration
	ExitCode      int
	StdoutDropped int
	StderrDropped int
	// Promoted is true when a new artifact replaced the last good one.
	Promoted bool
}

// OK reports whether the build succeeded.
func (r Result) OK() bool { return r.Class == ClassOK }

// Log is the build's output, stdout then stderr.
func (r Result) Log() string { return r.Stdout + r.Stderr }

// Run builds spec. When ctx ends, the build and every process it started
// are killed before Run returns.
func Run(ctx context.Context, spec Spec) Result {
	started := time.Now()
	var out Result
	if len(spec.Argv) == 0 || strings.TrimSpace(spec.Argv[0]) == "" {
		out.Class, out.Err = ClassUsage, errors.New("the build command is empty")
		return finish(out, started)
	}
	if spec.Artifact != "" && !slices.ContainsFunc(spec.Argv, hasOut) {
		out.Class, out.Err = ClassUsage, errors.New("the build command must write to "+OutPlaceholder+" so a failed build cannot replace the artifact")
		return finish(out, started)
	}
	argv := make([]string, len(spec.Argv))
	for i, a := range spec.Argv {
		argv[i] = strings.ReplaceAll(a, OutPlaceholder, spec.Staging())
	}
	lookPath := spec.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if !strings.ContainsRune(argv[0], os.PathSeparator) {
		resolved, err := lookPath(argv[0])
		if err != nil {
			out.Class, out.Err = ClassNotFound, err
			return finish(out, started)
		}
		argv[0] = resolved
	}
	if spec.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, spec.Timeout)
		defer cancel()
	}
	stdout, stderr := newBoundWriter(spec.OutputLimit), newBoundWriter(spec.OutputLimit)
	run := spec.Run
	if run == nil {
		run = defaultRun
	}
	err := run(ctx, argv, spec.Dir, mergeEnv(spec.Env), stdout, stderr)
	out.Stdout, out.Stderr = stdout.String(), stderr.String()
	out.StdoutDropped, out.StderrDropped = stdout.Dropped(), stderr.Dropped()
	out.Err = err
	out.Class = classify(ctx, err)
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		out.ExitCode = ee.ExitCode()
	}
	if out.Class != ClassOK {
		discard(spec.Staging())
		return finish(out, started)
	}
	if spec.Artifact != "" {
		if _, serr := os.Stat(spec.Staging()); serr != nil {
			out.Class, out.Err = ClassNonzero, errors.New("the build succeeded but wrote nothing to "+OutPlaceholder)
			return finish(out, started)
		}
		if perr := promote(spec.Staging(), spec.Artifact); perr != nil {
			out.Class, out.Err = ClassNonzero, perr
			discard(spec.Staging())
			return finish(out, started)
		}
		out.Promoted = true
	}
	return finish(out, started)
}

func hasOut(a string) bool { return strings.Contains(a, OutPlaceholder) }

func finish(out Result, started time.Time) Result {
	out.Duration = time.Since(started)
	return out
}

func classify(ctx context.Context, err error) Class {
	switch {
	case err == nil:
		return ClassOK
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		return ClassTimeout
	case errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled):
		return ClassCanceled
	case errors.Is(err, exec.ErrNotFound):
		return ClassNotFound
	}
	if _, ok := errors.AsType[*exec.Error](err); ok {
		return ClassNotFound
	}
	return ClassNonzero
}

// defaultRun starts the build in its own process group, and kills the
// whole group when ctx ends, so a compiler the build tool started dies
// with it.
func defaultRun(ctx context.Context, argv []string, dir string, env []string, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) // #nosec G204 -- the build argv is the user's configuration, never shell-joined
	cmd.Dir, cmd.Env = dir, env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.WaitDelay = 2 * time.Second
	group(cmd)
	err := cmd.Run()
	if ctx.Err() != nil {
		// The leader may be gone while the rest of its group still runs.
		killGroup(cmd)
		return ctx.Err()
	}
	return err
}

func mergeEnv(extra map[string]string) []string {
	values := map[string]string{}
	for _, pair := range os.Environ() {
		if k, v, ok := strings.Cut(pair, "="); ok {
			values[k] = v
		}
	}
	maps.Copy(values, extra)
	out := make([]string, 0, len(values))
	for _, k := range slices.Sorted(maps.Keys(values)) {
		out = append(out, k+"="+values[k])
	}
	return out
}
