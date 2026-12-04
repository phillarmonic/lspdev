package runner

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// DefaultCaseTimeout bounds a case when neither it nor the suite's
// defaults set a timeout.
const DefaultCaseTimeout = 30 * time.Second

// Options tune a run. The zero value runs the suite as written.
type Options struct {
	// StderrTee receives every server's stderr.
	StderrTee io.Writer
	// Monitor watches every session the cases open.
	Monitor session.Monitor
	// Target replaces the suite's target, as a server command after --
	// does on the command line. Its Root, Spec, and Client are set per
	// case.
	Target *session.Target
	// Profile resolves a target profile from lspdev.toml. A suite that
	// names a profile cannot run without it.
	Profile func(name string) (session.Target, error)
	// Getenv reads secrets; nil means os.Getenv.
	Getenv func(string) string
	// Run keeps only the cases whose name matches.
	Run *regexp.Regexp
	// FailOn replaces the suite's conformance.fail_on.
	FailOn string
	// Clients and Specs replace the suite's matrix.
	Clients []string
	Specs   []string
	// CaseTimeout bounds a case the suite sets no timeout for; zero
	// means DefaultCaseTimeout.
	CaseTimeout time.Duration
	// Update rewrites golden files instead of failing on them.
	Update bool
}

// suiteRun is what every case of one suite shares.
type suiteRun struct {
	s       *schema.Suite
	vals    values
	failOn  engine.Severity
	redact  redactor
	opts    Options
	timeout time.Duration
	settle  time.Duration
	never   bool
}

// Run runs every case of a validated suite in every matrix cell. Cases
// that fail are recorded in the result; the error is set only when the
// suite cannot run at all, such as a missing secret or an unknown
// profile, and it carries the usage class.
func Run(ctx context.Context, s *schema.Suite, file string, opts Options) (*Suite, error) {
	r, err := prepare(s, opts)
	if err != nil {
		return nil, err
	}
	cells, err := r.cells()
	if err != nil {
		return nil, err
	}
	out := &Suite{Name: s.Name, File: file, Cases: []*Case{}}
	for _, cell := range cells {
		for i := range s.Cases {
			kase := &s.Cases[i]
			if opts.Run != nil && !opts.Run.MatchString(kase.Name) {
				continue
			}
			var c *Case
			if err := ctx.Err(); err != nil {
				c = &Case{Name: kase.Name, Client: cell.Profile, Spec: cell.Spec, Status: Errored, Steps: []*Step{}, Violations: []engine.Violation{}}
				c.err = errclass.Incomplete{Err: fmt.Errorf("the run stopped before this case: %w", err)}
				c.Reason = c.err.Error()
			} else {
				c = r.runCase(ctx, kase, cell)
			}
			out.Cases = append(out.Cases, c)
			out.Counts.add(c.Status)
		}
	}
	return out, nil
}

func prepare(s *schema.Suite, opts Options) (*suiteRun, error) {
	r := &suiteRun{s: s, opts: opts, vals: values{}, timeout: opts.CaseTimeout}
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	maps.Copy(r.vals, s.Variables)
	var secrets []string
	for name, sec := range s.Secrets {
		v := getenv(sec.FromEnv)
		if v == "" {
			return nil, errclass.Usage{Msg: fmt.Sprintf("secret %s needs the environment variable %s, which is empty", name, sec.FromEnv)}
		}
		r.vals["secrets."+name] = v
		secrets = append(secrets, v)
	}
	r.redact = newRedactor(secrets)
	failOn := s.Conformance.FailOn
	if opts.FailOn != "" {
		failOn = opts.FailOn
	}
	switch failOn {
	case "", "error":
		r.failOn = engine.SeverityError
	case "warning":
		r.failOn = engine.SeverityWarning
	case "info":
		r.failOn = engine.SeverityInfo
	case "never":
		r.never = true
	default:
		return nil, errclass.Usage{Msg: fmt.Sprintf("fail_on %q must be error, warning, info, or never", failOn)}
	}
	if s.Defaults.Timeout != "" {
		r.timeout, _ = time.ParseDuration(s.Defaults.Timeout) // validated at load
	}
	if r.timeout <= 0 {
		r.timeout = DefaultCaseTimeout
	}
	if s.Defaults.Settle != "" {
		r.settle, _ = time.ParseDuration(s.Defaults.Settle) // validated at load
	}
	if s.Target.Profile != "" && opts.Target == nil && opts.Profile == nil {
		return nil, errclass.Usage{Msg: fmt.Sprintf("the suite names profile %q, and no lspdev.toml is available to resolve it", s.Target.Profile)}
	}
	return r, nil
}

func (r *suiteRun) cells() ([]clientprofile.Cell, error) {
	clients, specs := r.opts.Clients, r.opts.Specs
	if len(clients) == 0 {
		clients = r.s.ClientProfiles
	}
	if len(specs) == 0 {
		specs = r.s.Spec
	}
	cells, err := clientprofile.Matrix(clients, specs)
	if err != nil {
		return nil, errclass.Usage{Msg: err.Error()}
	}
	return cells, nil
}

// target is the server for one case. References to the built-ins see
// the case's own workspace.
func (r *suiteRun) target(vals values, root string) (session.Target, error) {
	var t session.Target
	switch st := r.s.Target; {
	case r.opts.Target != nil:
		t = *r.opts.Target
	case st.Profile != "":
		var err error
		if t, err = r.opts.Profile(st.Profile); err != nil {
			return t, err
		}
	case st.TCP != "":
		t.Transport, t.Address = "tcp", vals.expand(st.TCP)
	default:
		for _, a := range st.Command {
			t.Argv = append(t.Argv, vals.expand(a))
		}
		// The server starts in the suite's directory unless cwd says
		// otherwise, so a relative argv entry is relative to the suite.
		t.Dir = r.s.Dir
		if st.CWD != "" {
			t.Dir = vals.expand(st.CWD)
			if !filepath.IsAbs(t.Dir) {
				t.Dir = filepath.Join(r.s.Dir, t.Dir)
			}
		}
		if len(st.Env) > 0 {
			t.Env = map[string]string{}
			for k, v := range st.Env {
				t.Env[k] = vals.expand(v)
			}
		}
	}
	var err error
	if len(r.s.Settings) > 0 {
		if t.Settings, err = vals.expandJSON(r.s.Settings); err != nil {
			return t, errclass.Usage{Err: err, Msg: "settings"}
		}
	}
	if len(r.s.InitOptions) > 0 {
		if t.InitOptions, err = vals.expandJSON(r.s.InitOptions); err != nil {
			return t, errclass.Usage{Err: err, Msg: "init_options"}
		}
	}
	t.Root = root
	t.StderrTee = r.opts.StderrTee
	t.Monitor = r.opts.Monitor
	return t, nil
}
