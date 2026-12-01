package clientprofile

import (
	"bytes"
	"embed"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"sync"
)

//go:embed profiles/*.json
var files embed.FS

// Profile names.
const (
	Minimal = "minimal"
	Maximal = "maximal"
	VSCode  = "vscode"
	Neovim  = "neovim"
	Zed     = "zed"
	LSP4IJ  = "lsp4ij"
	Helix   = "helix"
)

// Default is the profile lspdev uses when none is chosen.
const Default = VSCode

// names lists every built-in profile in the order commands show them.
var names = []string{Minimal, Maximal, VSCode, Neovim, Zed, LSP4IJ, Helix}

// Names returns the built-in profile names.
func Names() []string { return slices.Clone(names) }

// Profile is one client's capabilities and where they came from.
type Profile struct {
	// Name is the profile name, such as "neovim".
	Name string `json:"name"`
	// Client names the client the capabilities belong to.
	Client string `json:"client"`
	// Release is the client release they were captured from.
	Release string `json:"release"`
	// Source points at the code or package the capture came from.
	Source string `json:"source"`
	// Method says how the capture was made.
	Method string `json:"method"`
	// Captured is the capture date, empty for generated profiles.
	Captured string `json:"captured,omitzero"`
	// Notes lists settings and plugins that change what the client sends.
	Notes []string `json:"notes,omitzero"`
	// Capabilities is the ClientCapabilities object as the client sends
	// it, before trimming to a spec version.
	Capabilities jsontext.Value `json:"capabilities"`
}

var loadAll = sync.OnceValues(func() (map[string]*Profile, error) {
	out := make(map[string]*Profile, len(names))
	for _, name := range names {
		b, err := files.ReadFile("profiles/" + name + ".json")
		if err != nil {
			return nil, fmt.Errorf("client profile %s: %w", name, err)
		}
		var p Profile
		if err := json.Unmarshal(b, &p, json.RejectUnknownMembers(true)); err != nil {
			return nil, fmt.Errorf("client profile %s: %w", name, err)
		}
		if p.Name != name {
			return nil, fmt.Errorf("client profile file %s.json names itself %q", name, p.Name)
		}
		p.Capabilities = bytes.Clone(p.Capabilities)
		if err := p.Capabilities.Compact(); err != nil {
			return nil, fmt.Errorf("client profile %s: %w", name, err)
		}
		out[name] = &p
	}
	return out, nil
})

// Get returns the built-in profile called name.
func Get(name string) (Profile, error) {
	all, err := loadAll()
	if err != nil {
		return Profile{}, err
	}
	p, ok := all[name]
	if !ok {
		return Profile{}, fmt.Errorf("unknown client profile %q (known: %s)", name, strings.Join(names, ", "))
	}
	out := *p
	out.Notes = slices.Clone(p.Notes)
	out.Capabilities = bytes.Clone(p.Capabilities)
	return out, nil
}

// Trimmed is a profile's capabilities for one spec version.
type Trimmed struct {
	// Spec is the spec version, such as "3.17".
	Spec string
	// Capabilities is the ClientCapabilities object to send.
	Capabilities jsontext.Value
	// Dropped lists the JSON Pointers removed because the spec version
	// does not define them.
	Dropped []string
}

// For returns the profile's capabilities trimmed to spec.
func (p Profile) For(spec string) (Trimmed, error) {
	s, err := schemaFor(spec)
	if err != nil {
		return Trimmed{}, err
	}
	var dropped []string
	caps, err := s.trimNamed(p.Capabilities, clientCapabilities, &dropped)
	if err != nil {
		return Trimmed{}, fmt.Errorf("client profile %s for LSP %s: %w", p.Name, spec, err)
	}
	return Trimmed{Spec: spec, Capabilities: caps, Dropped: dropped}, nil
}
