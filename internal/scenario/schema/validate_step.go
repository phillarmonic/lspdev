package schema

import (
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/phillarmonic/lspdev/internal/document"
)

// runnerMethods are sent by the runner around every case; a raw step may
// not send them.
var runnerMethods = map[string]bool{"initialize": true, "initialized": true, "shutdown": true, "exit": true}

var diagnosticModes = []string{"", "push", "pull"}

// caseScope is what earlier steps of a case made known to later ones.
type caseScope struct {
	captured map[string]string
	ids      map[string]int
	state    *docState
}

func (v *validator) step(p string, st *Step, cs *caseScope) {
	if st.ID != "" {
		switch prev, dup := cs.ids[st.ID]; {
		case !identRE.MatchString(st.ID):
			v.add(p+"/id", "must be an identifier")
		case dup:
			v.add(p+"/id", "duplicate step id %q (also step %d)", st.ID, prev)
		default:
			cs.ids[st.ID] = indexOf(p)
		}
	}
	ops := st.operations()
	switch len(ops) {
	case 0:
		v.add(p, "needs exactly one operation: %s", strings.Join(OperationNames, ", "))
	case 1:
	default:
		names := make([]string, len(ops))
		for i, o := range ops {
			names[i] = o.name
		}
		v.add(p, "has %d operations (%s); a step runs exactly one", len(ops), strings.Join(names, ", "))
	}
	doc := ""
	for _, o := range ops {
		v.operation(p+"/"+o.name, o.value, cs)
		if d := opDoc(o.value); d != "" && doc == "" {
			doc = d
		}
	}
	if st.ExpectError != nil {
		v.interp(p+"/expect_error/message", st.ExpectError.Message, cs)
	}
	for i := range st.Assert {
		v.assertion(index(p+"/assert", i), &st.Assert[i], doc, cs)
	}
	// Captures bind after the step, so its own assertions cannot use them.
	for i, c := range st.Capture {
		cp := index(p+"/capture", i)
		_, isVar := v.s.Variables[c.Name]
		_, isSecret := v.s.Secrets[c.Name]
		switch prev, dup := cs.captured[c.Name]; {
		case !identRE.MatchString(c.Name):
			v.add(cp+"/name", "must be an identifier")
		case isVar || isSecret || builtins[c.Name]:
			v.add(cp+"/name", "%q is already a variable, secret, or built-in", c.Name)
		case dup:
			v.add(cp+"/name", "already captured at %s", prev)
		default:
			cs.captured[c.Name] = cp
		}
		v.jsonPath(cp+"/path", c.Path, true)
	}
}

// opDoc returns an operation's doc field, if it has one.
func opDoc(op any) string {
	rv := reflect.ValueOf(op)
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	if f := rv.FieldByName("Doc"); f.IsValid() {
		return f.String()
	}
	return ""
}

func (v *validator) operation(p string, op any, cs *caseScope) {
	if reflect.ValueOf(op).Elem().FieldByName("Doc").IsValid() {
		v.doc(p+"/doc", opDoc(op))
	}
	switch o := op.(type) {
	case *ChangeOp:
		v.change(p, o, cs)
	case *PositionOp:
		v.position(p+"/at", o.Doc, o.At, cs)
	case *CompletionOp:
		v.position(p+"/at", o.Doc, o.At, cs)
		if o.TriggerCharacter != "" && utf8.RuneCountInString(o.TriggerCharacter) != 1 {
			v.add(p+"/trigger_character", "must be one character")
		}
	case *ReferencesOp:
		v.position(p+"/at", o.Doc, o.At, cs)
	case *RenameOp:
		v.position(p+"/at", o.Doc, o.At, cs)
		if strings.TrimSpace(o.NewName) == "" {
			v.add(p+"/new_name", "required")
		}
		v.interp(p+"/new_name", o.NewName, cs)
	case *RangeOp:
		v.optionalRange(p+"/range", o.Doc, o.Range, cs)
	case *FormattingOp:
		v.optionalRange(p+"/range", o.Doc, o.Range, cs)
		if o.Options.TabSize < 0 {
			v.add(p+"/options/tab_size", "must not be negative")
		}
	case *CodeActionOp:
		v.codeAction(p, o, cs)
	case *WorkspaceSymbolOp:
		v.interp(p+"/query", o.Query, cs)
	case *ExecuteCommandOp:
		if strings.TrimSpace(o.Command) == "" {
			v.add(p+"/command", "required")
		}
		v.interp(p+"/arguments", string(o.Arguments), cs)
	case *DiagnosticsOp:
		if !slices.Contains(diagnosticModes, o.Mode) {
			v.add(p+"/mode", "must be push or pull")
		}
		v.duration(p+"/settle", o.Settle)
		if o.Mode == "pull" && o.Settle != "" {
			v.add(p+"/settle", "only applies to pushed diagnostics")
		}
	case *RawOp:
		v.raw(p, o, cs)
	}
}

func (v *validator) doc(p, doc string) {
	switch {
	case strings.TrimSpace(doc) == "":
		v.add(p, "required")
	case !cleanRelative(doc):
		v.add(p, "must be a relative path inside the workspace, with / separators")
	case !v.docs.exists(doc):
		v.add(p, "%s is not in the workspace", doc)
	}
}

func (v *validator) change(p string, o *ChangeOp, cs *caseScope) {
	if (o.Text != nil) == (len(o.Edits) > 0) {
		v.add(p, "exactly one of text or edits is required")
	}
	for i, e := range o.Edits {
		v.rangeRef(index(p+"/edits", i)+"/range", o.Doc, e.Range, cs)
	}
	switch {
	case o.Text != nil:
		f, _ := v.docs.parse(p+"/text", o.Doc, *o.Text)
		cs.state.set(o.Doc, f)
	case len(o.Edits) > 0:
		// Edits are not replayed at load time; later references to this
		// document are checked when the case runs.
		cs.state.set(o.Doc, nil)
	}
}

func (v *validator) codeAction(p string, o *CodeActionOp, cs *caseScope) {
	v.rangeRef(p+"/range", o.Doc, o.Range, cs)
	for i, k := range o.Only {
		if strings.TrimSpace(k) == "" {
			v.add(index(p+"/only", i), "must not be empty")
		}
	}
	if sel := o.Select; sel != nil && sel.Title == "" && sel.Kind == "" && sel.Code == "" && sel.Preferred == nil {
		v.add(p+"/select", "set at least one of title, kind, code, or preferred")
	}
	if o.Select == nil && (o.Apply || o.Resolve) {
		v.add(p+"/select", "required with apply or resolve, to say which action")
	}
}

func (v *validator) raw(p string, o *RawOp, cs *caseScope) {
	switch {
	case strings.TrimSpace(o.Method) == "":
		v.add(p+"/method", "required")
	case runnerMethods[o.Method]:
		v.add(p+"/method", "%s is sent by the runner around every case", o.Method)
	}
	if k := o.Params.Kind(); len(o.Params) > 0 && k != '{' && k != '[' {
		v.add(p+"/params", "must be an object or an array")
	}
	v.interp(p+"/params", string(o.Params), cs)
}

// position checks a reference's form and, when the document's text is
// known at load time, that it resolves.
func (v *validator) position(p, doc string, r PositionRef, cs *caseScope) {
	switch r.form() {
	case "":
		v.add(p, "use exactly one of a marker name, {line, character}, or {find}")
		return
	case "explicit":
		if r.Line == nil || r.Character == nil {
			v.add(p, "line and character are both required")
			return
		}
		if _, err := document.ParseEncoding(string(r.Encoding)); err != nil {
			v.add(p+"/encoding", "must be utf-8, utf-16, or utf-32")
			return
		}
	case "anchor":
		if r.Find == "" {
			v.add(p+"/find", "required")
			return
		}
		if r.Occurrence < 0 {
			v.add(p+"/occurrence", "must be 1 or more")
			return
		}
	}
	if f := cs.state.get(doc); f != nil {
		if _, err := r.Resolve(f, document.UTF16); err != nil {
			v.add(p, "%s: %v", doc, err)
		}
	}
}

func (v *validator) optionalRange(p, doc string, r *RangeRef, cs *caseScope) {
	if r != nil {
		v.rangeRef(p, doc, *r, cs)
	}
}

func (v *validator) rangeRef(p, doc string, r RangeRef, cs *caseScope) {
	switch r.form() {
	case "":
		v.add(p, "use exactly one of a range marker name, {start, end}, or {find}")
	case "bounds":
		if r.Start == nil || r.End == nil {
			v.add(p, "start and end are both required")
			return
		}
		v.position(p+"/start", doc, *r.Start, cs)
		v.position(p+"/end", doc, *r.End, cs)
	default:
		if f := cs.state.get(doc); f != nil {
			if _, err := r.Resolve(f, document.UTF16); err != nil {
				v.add(p, "%s: %v", doc, err)
			}
		}
	}
}

// indexOf returns the last token of a pointer as an index.
func indexOf(p string) int {
	n := 0
	for _, r := range p[strings.LastIndexByte(p, '/')+1:] {
		n = n*10 + int(r-'0')
	}
	return n
}
