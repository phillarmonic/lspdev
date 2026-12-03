package runner

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/assert"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/jsonpath"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/probe"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// caseRun is one case on one server session.
type caseRun struct {
	*suiteRun
	ws      *workspace
	cl      *client.Client
	eng     *engine.Engine
	out     *Case
	vals    values
	caps    map[string]any
	planner *probe.Planner
	enc     document.Encoding
}

func (r *suiteRun) runCase(ctx context.Context, k *schema.Case, cell clientprofile.Cell) *Case {
	out := &Case{Name: k.Name, Client: cell.Profile, Spec: cell.Spec, Steps: []*Step{}, Violations: []engine.Violation{}}
	if k.Skip != "" {
		out.Status, out.Reason = Skipped, k.Skip
		return out
	}
	start := time.Now()
	defer func() { out.Duration = Millis(time.Since(start)) }()
	timeout := r.timeout
	if k.Timeout != "" {
		timeout, _ = time.ParseDuration(k.Timeout) // validated at load
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	c := &caseRun{suiteRun: r, out: out}
	if err := c.run(ctx, k, cell); err != nil {
		if ctx.Err() != nil && errors.Is(err, context.DeadlineExceeded) {
			err = errclass.Incomplete{Err: fmt.Errorf("the case did not finish within %s", timeout)}
		}
		c.errored(err)
	}
	c.verdict()
	return out
}

// errored marks the case as unable to finish, unless something worse
// already did.
func (c *caseRun) errored(err error) {
	if c.out.Status == Errored {
		return
	}
	c.out.Status, c.out.err, c.out.Reason = Errored, err, c.redact.string(err.Error())
}

func (c *caseRun) run(ctx context.Context, k *schema.Case, cell clientprofile.Cell) error {
	eng, err := engine.New(engine.Options{Version: cell.Spec, Allow: c.s.Conformance.Allow})
	if err != nil {
		return errclass.Usage{Err: err}
	}
	c.eng = eng
	if c.ws, err = newWorkspace(c.s); err != nil {
		return errclass.Internal{Err: fmt.Errorf("prepare the workspace: %w", err)}
	}
	defer c.ws.remove()
	c.vals = c.suiteRun.vals.with(map[string]string{"root_uri": session.FileURI(c.ws.dir), "root_path": c.ws.dir})
	t, err := c.target(c.vals, c.ws.dir)
	if err != nil {
		return err
	}
	t.Spec, t.Client = cell.Spec, cell.Profile
	s, err := session.Open(ctx, t, client.Config{Tap: eng.Tap()})
	if err != nil {
		return err
	}
	c.cl = s.Client
	if err = c.seed(); err != nil {
		s.Abort(ctx)
		return errclass.Internal{Err: fmt.Errorf("read the workspace: %w", err)}
	}
	c.enc = c.cl.Encoding()
	c.out.Encoding = string(c.enc)
	c.caps = serverCapabilities(c.cl.RawInitializeResult())
	rawCaps, _ := json.Marshal(c.caps)
	if c.planner, err = probe.NewPlanner(rawCaps, cell.Spec, c.enc); err != nil {
		s.Abort(ctx)
		return errclass.Internal{Err: err}
	}
	for i := range k.Steps {
		stop, serr := c.step(ctx, i, &k.Steps[i])
		if serr != nil {
			s.Abort(ctx)
			return serr
		}
		if stop {
			break
		}
	}
	st, err := s.Close(ctx)
	if st.Known {
		eng.ObserveExit(st.Code)
	}
	return err
}

// step runs one step. stop ends the case early after a failure that
// later steps would only repeat; err means the session cannot go on.
func (c *caseRun) step(ctx context.Context, i int, st *schema.Step) (stop bool, err error) {
	name, op := st.Operation()
	res := &Step{Index: i, ID: st.ID, Op: name, Assertions: []assert.Result{}}
	c.out.Steps = append(c.out.Steps, res)
	before := len(c.eng.Violations())
	start := time.Now()
	out, err := c.do(ctx, name, op)
	res.Duration = Millis(time.Since(start))
	rpcErr, answered := errors.AsType[*jsonrpc.ResponseError](err)
	if _, failed := errors.AsType[stepFailure](err); failed {
		res.Error = c.redact.string(err.Error())
		c.stepVerdict(res)
		return true, nil
	}
	if err != nil && !answered {
		res.Status, res.Error = Errored, c.redact.string(err.Error())
		return true, session.Classify(err, c.cl.Link().Process())
	}
	defer func() { c.stepVerdict(res) }()
	switch {
	case st.ExpectError != nil:
		res.Assertions = append(res.Assertions, c.redactResult(assert.ExpectError(st.ExpectError, rpcErr)))
		if rpcErr != nil {
			return false, nil
		}
	case answered:
		res.Error = c.redact.string(fmt.Sprintf("the server answered with error %d: %s", rpcErr.Code, rpcErr.Message))
		return true, nil
	}
	result, err := decode(out.result)
	if err != nil {
		res.Error = fmt.Sprintf("the result is not JSON: %v", err)
		return true, nil
	}
	for _, cp := range st.Capture {
		v, err := capture(result, cp.Path)
		if err != nil {
			res.Error = fmt.Sprintf("capture %s: %v", cp.Name, err)
			return true, nil
		}
		c.vals[cp.Name] = v
	}
	actx := &assert.Context{
		Result: result, Docs: caseDocs{c}, Doc: out.doc, Dir: c.s.Dir, Update: c.opts.Update,
		Violations: c.eng.Violations()[before:], Duration: time.Duration(res.Duration),
	}
	for j := range st.Assert {
		a, err := c.vals.assertion(&st.Assert[j])
		if err != nil {
			res.Error = fmt.Sprintf("assertion %d: %v", j, err)
			return true, nil
		}
		res.Assertions = append(res.Assertions, c.redactResult(assert.Eval(a, actx)))
	}
	return false, nil
}

// stepFailure is an error that fails the step without breaking the
// session, such as a method the server does not advertise.
type stepFailure interface {
	error
	StepFailure()
}

// stepVerdict sets a finished step's status from its error and
// assertions, and fails the case when the step failed.
func (c *caseRun) stepVerdict(res *Step) {
	res.Status = Passed
	failed := 0
	for _, a := range res.Assertions {
		if !a.Passed {
			failed++
		}
	}
	switch {
	case res.Error != "":
		res.Status = Failed
		c.fail(fmt.Sprintf("step %d (%s): %s", res.Index+1, res.Op, res.Error))
	case failed > 0:
		res.Status = Failed
		c.fail(fmt.Sprintf("step %d (%s): %d assertion(s) failed", res.Index+1, res.Op, failed))
	}
}

// fail records the case's first assertion failure.
func (c *caseRun) fail(reason string) {
	if c.out.Status == "" {
		c.out.Status, c.out.Reason = Failed, reason
		c.out.err = errclass.Assertion{Err: errors.New(reason)}
	}
}

func (c *caseRun) redactResult(r assert.Result) assert.Result {
	if len(c.redact) == 0 {
		return r
	}
	r.Message, r.Diff = c.redact.string(r.Message), c.redact.string(r.Diff)
	r.Expected, r.Actual = c.redact.value(r.Expected), c.redact.value(r.Actual)
	return r
}

// verdict adds the conformance report and settles the case's status. A
// violation at or above fail_on fails a case that otherwise passed.
func (c *caseRun) verdict() {
	out := c.out
	if c.eng != nil {
		rep := c.eng.Report()
		out.Conformance, out.Suppressed = rep.Counts, rep.Suppressed
		for _, v := range rep.Violations {
			if !c.never && rank(v.Severity) >= rank(c.failOn) {
				v.Message = c.redact.string(v.Message)
				out.Violations = append(out.Violations, v)
			}
		}
		if err := rep.Err(); err != nil && errclass.ExitCode(err) == errclass.ExitInternal {
			c.errored(err)
		}
	}
	if len(out.Violations) > 0 && out.Status == "" {
		v := out.Violations[0]
		out.Status = Failed
		out.Reason = fmt.Sprintf("conformance: %d violation(s) at %s or above, first %s: %s", len(out.Violations), c.failOn, v.Rule, v.Message)
		out.err = errclass.Protocol{Err: errors.New(out.Reason)}
	}
	if out.Status == "" {
		out.Status = Passed
	}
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

// decode turns a raw result into the plain data model assertions read.
// An absent result reads as null.
func decode(raw jsontext.Value) (any, error) {
	if len(raw) == 0 {
		raw = null
	}
	var v any
	err := json.Unmarshal(raw, &v)
	return v, err
}

// capture reads the value at a path as the text ${name} expands to: a
// string as is, anything else as compact JSON.
func capture(result any, path string) (string, error) {
	p, err := jsonpath.Parse(path)
	if err != nil {
		return "", err
	}
	got := p.Select(result)
	var v any
	switch {
	case p.Wild():
		v = got
	case len(got) == 0:
		return "", fmt.Errorf("%s does not exist in the result", p)
	default:
		v = got[0]
	}
	if s, ok := v.(string); ok {
		return s, nil
	}
	b, err := json.Marshal(v, json.Deterministic(true))
	return string(b), err
}

func serverCapabilities(raw jsontext.Value) map[string]any {
	var res struct {
		Capabilities map[string]any `json:"capabilities"`
	}
	_ = json.Unmarshal(raw, &res)
	return res.Capabilities
}

// caseDocs lets assertions resolve the suite's document references
// against the live case.
type caseDocs struct{ c *caseRun }

func (d caseDocs) URI(doc string) string { return d.c.ws.uri(doc) }

func (d caseDocs) Position(doc string, ref schema.PositionRef) (document.Position, error) {
	return d.c.ws.position(doc, ref, d.c.enc)
}

func (d caseDocs) Range(doc string, ref schema.RangeRef) (document.Range, error) {
	return d.c.ws.rangeOf(doc, ref, d.c.enc)
}

// IsPosition reports a {|name} position marker, so a failed range
// assertion can name a position marker compared as a range.
func (d caseDocs) IsPosition(doc, name string) bool {
	f, err := d.c.ws.fixture(doc)
	return err == nil && f.IsPosition(name)
}

// Files is the workspace as the client holds it now, edits included.
func (d caseDocs) Files() (map[string]string, error) {
	out := map[string]string{}
	for uri, text := range d.c.cl.Files() {
		if rel, ok := d.c.ws.rel(uri); ok {
			out[rel] = text
		}
	}
	return out, nil
}

// seed gives the client every text file of the workspace, so an edit
// can reach files no step opened.
func (c *caseRun) seed() error {
	texts, err := c.ws.texts()
	for doc, text := range texts {
		c.cl.Seed(c.ws.uri(doc), text)
	}
	return err
}

func (d caseDocs) Text(doc string) (string, error) {
	if text, ok := d.c.cl.Content(d.c.ws.uri(doc)); ok {
		return text, nil
	}
	f, err := d.c.ws.fixture(doc)
	if err != nil {
		return "", err
	}
	return f.Text(), nil
}
