// Package fuzz drives a language server with random but valid sessions:
// incremental edits, requests at random positions, request and cancel
// storms, requests at positions from an older version, open and close
// churn, and very large documents. It watches for a crash, a request
// that never answers, a conformance violation, and diagnostics that
// never settle, and shrinks the session that found one to the fewest
// operations that still do, written as a scenario suite.
package fuzz

// Kind names what an operation does.
type Kind string

// Operation kinds.
const (
	// Open opens Doc with Text, unless it is open.
	Open Kind = "open"
	// Change replaces the runes from Start to End of Doc with Text.
	Change Kind = "change"
	// Close closes Doc, if it is open.
	Close Kind = "close"
	// Request sends Method about Doc at rune offset Start, or at the raw
	// Line and Character when Stale. With Cancel, it is cancelled as
	// soon as it is sent.
	Request Kind = "request"
	// Storm sends Count requests about Doc at once and cancels every
	// other one.
	Storm Kind = "storm"
)

// Op is one step of a fuzz session. Offsets count runes, so an operation
// means the same whatever position encoding the server picks; they are
// clamped to the document when the operation runs, so any subsequence of
// a session is still a valid session.
type Op struct {
	Kind   Kind   `json:"kind"`
	Doc    string `json:"doc"`
	Text   string `json:"text,omitzero"`
	Method string `json:"method,omitzero"`
	Start  int    `json:"start,omitzero"`
	End    int    `json:"end,omitzero"`
	Count  int    `json:"count,omitzero"`
	// Line and Character are a stale position, sent as they are.
	Line      uint32 `json:"line,omitzero"`
	Character uint32 `json:"character,omitzero"`
	Stale     bool   `json:"stale,omitzero"`
	Cancel    bool   `json:"cancel,omitzero"`
}

// Methods are the requests a session sends, each only when the server
// advertises it.
var Methods = []string{
	"textDocument/hover",
	"textDocument/definition",
	"textDocument/references",
	"textDocument/completion",
	"textDocument/documentHighlight",
	"textDocument/signatureHelp",
	"textDocument/documentSymbol",
	"textDocument/foldingRange",
	"textDocument/semanticTokens/full",
	"textDocument/formatting",
	"textDocument/codeAction",
	"textDocument/diagnostic",
}

// capability is the server capability each method needs.
var capability = map[string]string{ // #nosec G101 -- capability names, not credentials
	"textDocument/hover":               "hoverProvider",
	"textDocument/definition":          "definitionProvider",
	"textDocument/references":          "referencesProvider",
	"textDocument/completion":          "completionProvider",
	"textDocument/documentHighlight":   "documentHighlightProvider",
	"textDocument/signatureHelp":       "signatureHelpProvider",
	"textDocument/documentSymbol":      "documentSymbolProvider",
	"textDocument/foldingRange":        "foldingRangeProvider",
	"textDocument/semanticTokens/full": "semanticTokensProvider",
	"textDocument/formatting":          "documentFormattingProvider",
	"textDocument/codeAction":          "codeActionProvider",
	"textDocument/diagnostic":          "diagnosticProvider",
}
