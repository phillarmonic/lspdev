package probe

// Use says what check did with one advertised method.
type Use struct {
	Capability string `json:"capability"`
	Method     string `json:"method"`
	// Status is exercised, not-reached (check had a probe for it, but no
	// result gave it anything to ask about), or skipped (check never
	// sends it, for the reason given).
	Status string `json:"status"`
	Reason string `json:"reason,omitzero"`
	Sent   int    `json:"sent"`
	// Failed counts the requests answered with an error.
	Failed int `json:"failed,omitzero"`
}

// Coverage statuses.
const (
	Exercised  = "exercised"
	NotReached = "not-reached"
	Skipped    = "skipped"
)

// Tally counts what was sent for one method.
type Tally struct {
	Sent, Failed int
}

// skipped are the advertised methods check deliberately never sends.
var skipped = map[string]string{
	"workspace/willCreateFiles":           "check does not create, rename, or delete files",
	"workspace/willRenameFiles":           "check does not create, rename, or delete files",
	"workspace/willDeleteFiles":           "check does not create, rename, or delete files",
	"workspace/didCreateFiles":            "check does not create, rename, or delete files",
	"workspace/didRenameFiles":            "check does not create, rename, or delete files",
	"workspace/didDeleteFiles":            "check does not create, rename, or delete files",
	"workspace/didChangeWorkspaceFolders": "check keeps one workspace folder for the whole session",
	"workspace/textDocumentContent":       "check opens files from disk, not virtual documents",
}

// notReached explains why a follow-up never went out.
//
// #nosec G101 -- method names and reasons, not credentials
var notReached = map[string]string{
	"completionItem/resolve":                 "no completion result had an item",
	"codeAction/resolve":                     "no code action needed resolving",
	"codeLens/resolve":                       "no code lens came back",
	"documentLink/resolve":                   "no document link came back",
	"inlayHint/resolve":                      "no inlay hint came back",
	"workspaceSymbol/resolve":                "no workspace symbol came back",
	"textDocument/colorPresentation":         "no document color came back",
	"callHierarchy/incomingCalls":            "no call hierarchy item came back",
	"callHierarchy/outgoingCalls":            "no call hierarchy item came back",
	"workspace/executeCommand":               "no code action offered a command the server lists",
	"textDocument/onTypeFormatting":          "the server names no trigger character",
	"textDocument/semanticTokens/full/delta": "no full semantic tokens result carried a resultId",
}

// Coverage reports every advertised method, in metaModel order, with
// what was sent for it.
func (p *Planner) Coverage(sent map[string]Tally) []Use {
	out := []Use{}
	for _, g := range p.gated() {
		if !p.Advertises(g.method) {
			continue
		}
		t := sent[g.method]
		u := Use{Capability: g.capability, Method: g.method, Sent: t.Sent, Failed: t.Failed, Status: Exercised}
		if t.Sent == 0 {
			u.Status, u.Reason = NotReached, notReached[g.method]
			if why, ok := skipped[g.method]; ok {
				u.Status, u.Reason = Skipped, why
			}
			if u.Reason == "" {
				u.Reason = "no document was opened"
			}
		}
		out = append(out, u)
	}
	return out
}
