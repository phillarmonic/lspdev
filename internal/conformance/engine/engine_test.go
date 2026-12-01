package engine_test

import (
	"bytes"
	json "encoding/json/v2"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// logRule flags every window/logMessage the server sends.
type logRule struct{ versions []string }

func (r logRule) Meta() engine.Meta {
	v := r.versions
	if v == nil {
		v = []string{"3.17", "3.18"}
	}
	return engine.Meta{
		ID: "LSP-TEST-001", Title: "Servers do not log", Severity: engine.SeverityWarning,
		Versions: v, Section: "window_logMessage", Requirements: []string{"3.17/window_logMessage/SHOULD-001", "3.18/window_logMessage/SHOULD-001"},
	}
}

func (logRule) Check(o *engine.Observation) {
	if o.From == engine.Server && o.Method == "window/logMessage" {
		o.Report("/params/message", "server logged %q", "hello")
	}
}

// counting records how often it runs, and is declared for 3.18 only.
type counting struct{ calls *int }

func (c counting) Meta() engine.Meta {
	return engine.Meta{ID: "LSP-NEW-001", Title: "3.18 only", Severity: engine.SeverityError, Versions: []string{"3.18"}, Section: "x"}
}
func (c counting) Check(*engine.Observation) { *c.calls++ }

func event(t *testing.T, seq uint64, dir jsonrpc.Direction, body string) jsonrpc.Event {
	t.Helper()
	m, err := jsonrpc.DecodeMessage([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	return jsonrpc.Event{Seq: seq, Direction: dir, Message: m, Raw: []byte(body)}
}

func newEngine(t *testing.T, opts engine.Options, rules ...engine.Factory) *engine.Engine {
	t.Helper()
	reg := engine.NewRegistry()
	for _, f := range rules {
		reg.Register(f)
	}
	opts.Registry = reg
	e, err := engine.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func feedLogs(t *testing.T, e *engine.Engine) {
	t.Helper()
	log := `{"jsonrpc":"2.0","method":"window/logMessage","params":{"type":3,"message":"hello"}}`
	e.Observe(event(t, 1, jsonrpc.Outbound, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"processId":null,"rootUri":null,"capabilities":{}}}`))
	e.Observe(event(t, 2, jsonrpc.Inbound, log))
	e.Observe(event(t, 3, jsonrpc.Inbound, `{"jsonrpc":"2.0","id":1,"result":{"capabilities":{"positionEncoding":"utf-8"}}}`))
	e.Observe(event(t, 4, jsonrpc.Outbound, log)) // from the client: not flagged
	e.Observe(event(t, 5, jsonrpc.Inbound, log))
}

func TestRuleFiresOncePerMessageInEveryFormat(t *testing.T) {
	e := newEngine(t, engine.Options{}, func() engine.Rule { return logRule{} })
	feedLogs(t, e)
	r := e.Report()
	if len(r.Violations) != 2 || r.Violations[0].Seq != 2 || r.Violations[1].Seq != 5 {
		t.Fatalf("violations = %+v", r.Violations)
	}
	v := r.Violations[0]
	if v.From != engine.Server || v.Method != "window/logMessage" || v.Path != "/params/message" ||
		v.Citation != "https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#window_logMessage" ||
		len(v.Requirements) != 1 || v.Requirements[0] != "3.17/window_logMessage/SHOULD-001" {
		t.Fatalf("violation = %+v", v)
	}
	if r.Counts.Warning != 2 || r.Err() != nil {
		t.Fatalf("counts %+v err %v", r.Counts, r.Err())
	}

	var text bytes.Buffer
	if err := r.Human(&text); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(text.String(), "warning LSP-TEST-001 #"); got != 2 ||
		!strings.Contains(text.String(), "#2 server window/logMessage /params/message: server logged \"hello\"") ||
		!strings.Contains(text.String(), "1 rules, LSP 3.17: 0 errors, 2 warnings, 0 info") {
		t.Fatalf("text:\n%s", text.String())
	}

	b, err := json.Marshal(r, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(b), `"rule":"LSP-TEST-001"`); got != 2 || !strings.Contains(string(b), `"from":"server"`) {
		t.Fatalf("json: %s", b)
	}

	var sarifOut bytes.Buffer
	if err := r.SARIF(e.Rules(), "test").Write(&sarifOut); err != nil {
		t.Fatal(err)
	}
	var log struct {
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Rules []struct {
						ID string `json:"id"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				Properties map[string]any `json:"properties"`
				RuleID     string         `json:"ruleId"`
				Level      string         `json:"level"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(sarifOut.Bytes(), &log); err != nil {
		t.Fatal(err)
	}
	run := log.Runs[0]
	if log.Version != "2.1.0" || len(run.Tool.Driver.Rules) != 1 || len(run.Results) != 2 ||
		run.Results[0].RuleID != "LSP-TEST-001" || run.Results[0].Level != "warning" || run.Results[0].Properties["seq"] != 2.0 {
		t.Fatalf("sarif:\n%s", sarifOut.String())
	}
}

func TestRuleForOtherVersionNeverRuns(t *testing.T) {
	calls := 0
	factory := func() engine.Rule { return counting{&calls} }
	e := newEngine(t, engine.Options{Version: "3.17"}, factory)
	feedLogs(t, e)
	r := e.Report()
	if calls != 0 || len(e.Rules()) != 0 || len(r.Rules) != 0 {
		t.Fatalf("3.17 session: calls %d rules %v", calls, r.Rules)
	}
	e = newEngine(t, engine.Options{Version: "3.18"}, factory)
	feedLogs(t, e)
	if calls != 5 {
		t.Fatalf("3.18 session: calls %d, want 5", calls)
	}
}

func TestSessionState(t *testing.T) {
	var seen *engine.Observation
	probe := func() engine.Rule { return probeRule{func(o *engine.Observation) { seen = o }} }
	e := newEngine(t, engine.Options{}, probe)
	feedLogs(t, e)
	if seen.Session.Encoding != "utf-8" || seen.Session.Phase != engine.PhaseInitialized || string(seen.Session.ServerCapabilities) != `{"positionEncoding":"utf-8"}` {
		t.Fatalf("session = %+v", seen.Session)
	}
	e.Observe(event(t, 6, jsonrpc.Outbound, `{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"file:///a.lab","languageId":"lab","version":1,"text":"let x = 1\n"}}}`))
	e.Observe(event(t, 7, jsonrpc.Outbound, `{"jsonrpc":"2.0","method":"textDocument/didChange","params":{"textDocument":{"uri":"file:///a.lab","version":2},"contentChanges":[{"range":{"start":{"line":0,"character":8},"end":{"line":0,"character":9}},"text":"2"}]}}`))
	e.Observe(event(t, 8, jsonrpc.Outbound, `{"jsonrpc":"2.0","id":2,"method":"textDocument/hover","params":{"textDocument":{"uri":"file:///a.lab"},"position":{"line":0,"character":4}}}`))
	if d, ok := seen.Session.Document("file:///a.lab"); !ok || d.Content() != "let x = 2\n" || d.Version != 2 {
		t.Fatalf("document = %+v", d)
	}
	if p := seen.Session.Pending(); len(p) != 1 || p[0].Seq != 8 {
		t.Fatalf("pending = %+v", p)
	}
	e.Observe(event(t, 9, jsonrpc.Inbound, `{"jsonrpc":"2.0","id":2,"result":null}`))
	if seen.Method != "textDocument/hover" || seen.RequestSeq != 8 || len(seen.Session.Pending()) != 0 {
		t.Fatalf("response observation = method %q seq %d", seen.Method, seen.RequestSeq)
	}
	e.Observe(event(t, 10, jsonrpc.Outbound, `{"jsonrpc":"2.0","id":3,"method":"shutdown"}`))
	e.Observe(event(t, 11, jsonrpc.Outbound, `{"jsonrpc":"2.0","method":"exit"}`))
	if seen.Session.Phase != engine.PhaseExited {
		t.Fatalf("phase = %s", seen.Session.Phase)
	}
}

type probeRule struct{ fn func(*engine.Observation) }

func (probeRule) Meta() engine.Meta {
	return engine.Meta{ID: "LSP-PROBE-001", Title: "probe", Severity: engine.SeverityInfo, Versions: engine.Versions, Section: "x"}
}
func (p probeRule) Check(o *engine.Observation) { p.fn(o) }

func TestAllowAndSuppress(t *testing.T) {
	e := newEngine(t, engine.Options{Allow: []string{"LSP-TEST-001"}}, func() engine.Rule { return logRule{} })
	feedLogs(t, e)
	if r := e.Report(); len(r.Violations) != 0 || r.Suppressed != 2 {
		t.Fatalf("allow: %+v", r)
	}
	uriRule := func() engine.Rule {
		return probeRule{func(o *engine.Observation) {
			if o.Event.Seq == 2 {
				o.ReportURI("file:///gen/a.lab", "", "generated")
				o.ReportURI("file:///src/b.lab", "", "source")
			}
		}}
	}
	e = newEngine(t, engine.Options{Suppress: []engine.Suppression{{Rule: "*", URI: "file:///gen/*"}}}, uriRule)
	feedLogs(t, e)
	if r := e.Report(); len(r.Violations) != 1 || r.Violations[0].URI != "file:///src/b.lab" || r.Suppressed != 1 {
		t.Fatalf("suppress: %+v", r)
	}
	if _, err := engine.New(engine.Options{Registry: engine.NewRegistry(), Allow: []string{"LSP-NOPE-001"}}); errclass.ExitCode(err) != errclass.ExitUsage {
		t.Fatalf("unknown allow: %v", err)
	}
	if _, err := engine.New(engine.Options{Version: "3.16"}); errclass.ExitCode(err) != errclass.ExitUsage {
		t.Fatalf("unknown version: %v", err)
	}
}

type errorRule struct{}

func (errorRule) Meta() engine.Meta {
	return engine.Meta{ID: "LSP-ERR-001", Title: "always", Severity: engine.SeverityError, Versions: engine.Versions, Section: "x"}
}

func (errorRule) Check(o *engine.Observation) {
	if o.Event.Seq == 1 {
		o.Report("", "broken")
	}
}

func (errorRule) Finish(f *engine.Finish) { f.Report(0, "", "and the session too") }

type panicRule struct{}

func (panicRule) Meta() engine.Meta {
	return engine.Meta{ID: "LSP-PANIC-001", Title: "panics", Severity: engine.SeverityError, Versions: engine.Versions, Section: "x"}
}
func (panicRule) Check(*engine.Observation) { panic("boom") }

func TestExitClasses(t *testing.T) {
	e := newEngine(t, engine.Options{}, func() engine.Rule { return errorRule{} })
	feedLogs(t, e)
	r := e.Report()
	if len(r.Violations) != 2 || r.Violations[1].Seq != 0 || errclass.ExitCode(r.Err()) != errclass.ExitProtocol {
		t.Fatalf("report %+v err %v", r, r.Err())
	}
	if again := e.Report(); len(again.Violations) != 2 {
		t.Fatalf("finishers ran twice: %+v", again.Violations)
	}
	e = newEngine(t, engine.Options{}, func() engine.Rule { return panicRule{} })
	feedLogs(t, e)
	if r := e.Report(); len(r.RuleErrors) != 5 || errclass.ExitCode(r.Err()) != errclass.ExitInternal {
		t.Fatalf("panics: %+v", r.RuleErrors)
	}
}

func TestRegisterRejectsBadRules(t *testing.T) {
	bad := map[string]engine.Meta{
		"bad id":     {ID: "LIFE-1", Versions: engine.Versions, Section: "x"},
		"no version": {ID: "LSP-X-001", Section: "x"},
		"no section": {ID: "LSP-X-001", Versions: engine.Versions},
	}
	for name, m := range bad {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			engine.NewRegistry().Register(func() engine.Rule { return metaRule{m} })
		}()
	}
	reg := engine.NewRegistry()
	reg.Register(func() engine.Rule { return logRule{} })
	defer func() {
		if recover() == nil {
			t.Error("duplicate: no panic")
		}
	}()
	reg.Register(func() engine.Rule { return logRule{} })
}

type metaRule struct{ m engine.Meta }

func (r metaRule) Meta() engine.Meta       { return r.m }
func (metaRule) Check(*engine.Observation) {}
