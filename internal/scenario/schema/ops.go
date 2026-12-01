package schema

import (
	"encoding/json/jsontext"
	"reflect"
	"strings"
)

// Step is exactly one operation plus optional captures, assertions, and an
// expected error. Each operation field carries `op:""` so the loader can
// count them.
type Step struct {
	Open              *OpenOp            `json:"open,omitzero" op:""`
	Change            *ChangeOp          `json:"change,omitzero" op:""`
	Save              *DocOp             `json:"save,omitzero" op:""`
	Close             *DocOp             `json:"close,omitzero" op:""`
	Hover             *PositionOp        `json:"hover,omitzero" op:""`
	Completion        *CompletionOp      `json:"completion,omitzero" op:""`
	SignatureHelp     *PositionOp        `json:"signature_help,omitzero" op:""`
	Definition        *PositionOp        `json:"definition,omitzero" op:""`
	Declaration       *PositionOp        `json:"declaration,omitzero" op:""`
	TypeDefinition    *PositionOp        `json:"type_definition,omitzero" op:""`
	Implementation    *PositionOp        `json:"implementation,omitzero" op:""`
	References        *ReferencesOp      `json:"references,omitzero" op:""`
	DocumentHighlight *PositionOp        `json:"document_highlight,omitzero" op:""`
	DocumentSymbol    *DocOp             `json:"document_symbol,omitzero" op:""`
	WorkspaceSymbol   *WorkspaceSymbolOp `json:"workspace_symbol,omitzero" op:""`
	FoldingRange      *DocOp             `json:"folding_range,omitzero" op:""`
	SemanticTokens    *DocOp             `json:"semantic_tokens,omitzero" op:""`
	DocumentLink      *DocOp             `json:"document_link,omitzero" op:""`
	CodeLens          *DocOp             `json:"code_lens,omitzero" op:""`
	InlayHint         *RangeOp           `json:"inlay_hint,omitzero" op:""`
	PrepareRename     *PositionOp        `json:"prepare_rename,omitzero" op:""`
	Rename            *RenameOp          `json:"rename,omitzero" op:""`
	Formatting        *FormattingOp      `json:"formatting,omitzero" op:""`
	CodeAction        *CodeActionOp      `json:"code_action,omitzero" op:""`
	ExecuteCommand    *ExecuteCommandOp  `json:"execute_command,omitzero" op:""`
	Diagnostics       *DiagnosticsOp     `json:"diagnostics,omitzero" op:""`
	Snapshot          *SnapshotOp        `json:"snapshot,omitzero" op:""`
	Request           *RawOp             `json:"request,omitzero" op:""`
	Notify            *RawOp             `json:"notify,omitzero" op:""`
	ExpectError       *ExpectError       `json:"expect_error,omitzero"`
	ID                string             `json:"id,omitzero"`
	Capture           []Capture          `json:"capture,omitzero"`
	Assert            []Assertion        `json:"assert,omitzero"`
}

// Operation returns the name and value of the step's operation, or "" and
// nil when it has none. With several, it returns the first.
func (s *Step) Operation() (string, any) {
	ops := s.operations()
	if len(ops) == 0 {
		return "", nil
	}
	return ops[0].name, ops[0].value
}

type namedOp struct {
	value any
	name  string
}

func (s *Step) operations() []namedOp {
	var ops []namedOp
	v := reflect.ValueOf(s).Elem()
	for i, f := range opFields {
		if fv := v.Field(f); !fv.IsNil() {
			ops = append(ops, namedOp{name: OperationNames[i], value: fv.Interface()})
		}
	}
	return ops
}

// OperationNames lists every step operation in declaration order.
var OperationNames, opFields = func() ([]string, []int) {
	var names []string
	var fields []int
	t := reflect.TypeFor[Step]()
	for i := range t.NumField() {
		f := t.Field(i)
		if _, ok := f.Tag.Lookup("op"); ok {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			names, fields = append(names, name), append(fields, i)
		}
	}
	return names, fields
}()

// DocOp names one document: save, close, document_symbol, folding_range,
// semantic_tokens, document_link, and code_lens.
type DocOp struct {
	Doc string `json:"doc"`
}

// OpenOp sends didOpen with the document's text from the workspace.
// LanguageID defaults to the file extension without its dot.
type OpenOp struct {
	Doc        string `json:"doc"`
	LanguageID string `json:"language_id,omitzero"`
}

// ChangeOp sends didChange: either the whole new Text, or Edits applied in
// order. Markers in the new text are parsed like the workspace's.
type ChangeOp struct {
	Text  *string      `json:"text,omitzero"`
	Doc   string       `json:"doc"`
	Edits []TextChange `json:"edits,omitzero"`
}

// TextChange replaces Range with Text.
type TextChange struct {
	Text  string   `json:"text"`
	Range RangeRef `json:"range"`
}

// PositionOp is a request at one position: hover, signature_help,
// definition, declaration, type_definition, implementation,
// document_highlight, and prepare_rename.
type PositionOp struct {
	Doc string      `json:"doc"`
	At  PositionRef `json:"at"`
}

// CompletionOp requests completion at a position. Resolve also sends
// completionItem/resolve for every item.
type CompletionOp struct {
	Doc              string      `json:"doc"`
	TriggerCharacter string      `json:"trigger_character,omitzero"`
	At               PositionRef `json:"at"`
	Resolve          bool        `json:"resolve,omitzero"`
}

// ReferencesOp requests references. IncludeDeclaration defaults to true.
type ReferencesOp struct {
	IncludeDeclaration *bool       `json:"include_declaration,omitzero"`
	Doc                string      `json:"doc"`
	At                 PositionRef `json:"at"`
}

// RenameOp requests a rename to NewName.
type RenameOp struct {
	Doc     string      `json:"doc"`
	NewName string      `json:"new_name"`
	At      PositionRef `json:"at"`
	// Apply applies the returned WorkspaceEdit to the workspace.
	Apply bool `json:"apply,omitzero"`
}

// RangeOp is a request over a document or one range of it: inlay_hint.
// Without Range it covers the whole document.
type RangeOp struct {
	Range *RangeRef `json:"range,omitzero"`
	Doc   string    `json:"doc"`
}

// FormattingOp requests formatting, or rangeFormatting when Range is set.
type FormattingOp struct {
	Range   *RangeRef         `json:"range,omitzero"`
	Options FormattingOptions `json:"options,omitzero"`
	Doc     string            `json:"doc"`
}

// FormattingOptions default to a tab size of 4 with spaces.
type FormattingOptions struct {
	InsertSpaces *bool `json:"insert_spaces,omitzero"`
	TabSize      int   `json:"tab_size,omitzero"`
}

// CodeActionOp requests code actions for a range, passing the document's
// current diagnostics that overlap it. Select picks one action; Resolve
// sends codeAction/resolve for it; Apply applies its edit and runs its
// command.
type CodeActionOp struct {
	Select  *ActionSelect `json:"select,omitzero"`
	Doc     string        `json:"doc"`
	Range   RangeRef      `json:"range"`
	Only    []string      `json:"only,omitzero"`
	Resolve bool          `json:"resolve,omitzero"`
	Apply   bool          `json:"apply,omitzero"`
}

// ActionSelect picks the first action matching every field set.
type ActionSelect struct {
	Preferred *bool  `json:"preferred,omitzero"`
	Title     string `json:"title,omitzero"`
	Kind      string `json:"kind,omitzero"`
	// Code picks an action that fixes a diagnostic with this code.
	Code string `json:"code,omitzero"`
}

// SnapshotOp records the server's interface as the case sees it now: its
// capabilities and the registrations it has made, in the snapshot form
// `lspdev snapshot` writes. It takes no fields.
type SnapshotOp struct{}

// WorkspaceSymbolOp requests workspace symbols matching Query, which may
// be empty.
type WorkspaceSymbolOp struct {
	Query string `json:"query"`
}

// ExecuteCommandOp sends workspace/executeCommand.
type ExecuteCommandOp struct {
	Command   string         `json:"command"`
	Arguments jsontext.Value `json:"arguments,omitzero"`
}

// DiagnosticsOp reads a document's diagnostics: the pushed ones once they
// settle, or a textDocument/diagnostic pull. Mode is push, pull, or empty
// for whichever the server offers, pull first.
type DiagnosticsOp struct {
	Doc    string `json:"doc"`
	Mode   string `json:"mode,omitzero"`
	Settle string `json:"settle,omitzero"`
}

// RawOp sends any request or notification by method name. Params are sent
// as written, after ${...} interpolation.
type RawOp struct {
	Method string         `json:"method"`
	Params jsontext.Value `json:"params,omitzero"`
}
