package client

import (
	"encoding/json/jsontext"
	"time"

	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// Config sets up a session. The zero value runs the default profile
// against the default spec version with no workspace folder.
type Config struct {
	// Tap sees every frame in both directions, as Observe does.
	Tap jsonrpc.Tap
	// OnNotification receives every notification the server sends, after
	// the client's own handling. It runs on the read loop, in order, so it
	// must return quickly.
	OnNotification func(*jsonrpc.Message)
	// ShowMessageResponse picks the answer to window/showMessageRequest.
	// Nil answers with the first action, or null when there is none.
	ShowMessageResponse func(lsp318.ShowMessageRequestParams) *lsp318.MessageActionItem
	// Cell picks the client profile and spec version.
	Cell clientprofile.Cell
	// Overrides are JSON merge patches applied over the profile.
	Overrides []jsontext.Value
	// Capabilities, when set, is sent as is instead of the resolved
	// profile, so a test can send capabilities no profile would.
	Capabilities jsontext.Value
	// InitializationOptions is sent as initializationOptions.
	InitializationOptions jsontext.Value
	// Settings answers workspace/configuration. Sections are looked up
	// as dotted paths into this object; a missing section answers null.
	Settings jsontext.Value
	// ClientName and ClientVersion fill clientInfo; empty means "lspdev".
	ClientName    string
	ClientVersion string
	// RootURI is sent as rootUri. Empty sends null.
	RootURI string
	// Trace is the initial trace setting; empty sends "off".
	Trace lsp318.TraceValue
	// WorkspaceFolders defaults to one folder for RootURI, or null.
	WorkspaceFolders []lsp318.WorkspaceFolder
	// RequestTimeout bounds every request whose context has no deadline.
	RequestTimeout time.Duration
}

// withDefaults fills the zero fields.
func (cfg Config) withDefaults() Config {
	if cfg.Cell.Profile == "" || cfg.Cell.Spec == "" {
		cells, err := clientprofile.Matrix(nonEmpty(cfg.Cell.Profile), nonEmpty(cfg.Cell.Spec))
		if err == nil {
			cfg.Cell = cells[0]
		}
	}
	if cfg.ClientName == "" {
		cfg.ClientName = "lspdev"
	}
	if cfg.Trace == "" {
		cfg.Trace = lsp318.TraceValueOff
	}
	if cfg.WorkspaceFolders == nil && cfg.RootURI != "" {
		cfg.WorkspaceFolders = []lsp318.WorkspaceFolder{{URI: protocolURI(cfg.RootURI), Name: folderName(cfg.RootURI)}}
	}
	return cfg
}

func nonEmpty(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}
