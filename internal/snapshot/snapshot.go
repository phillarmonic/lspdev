// Package snapshot is the deterministic file that records a language
// server's advertised interface: what it answered initialize with and the
// capabilities it registered once it settled. Two snapshots of the same
// server are byte-identical, so a snapshot can be committed and diffed.
package snapshot

import (
	"github.com/phillarmonic/lspdev/internal/version"
)

// SchemaVersion is the document schema this lspdev writes and reads.
const SchemaVersion = version.SnapshotSchemaVersion

// Snapshot is one server's interface, as one client profile and LSP
// version saw it.
type Snapshot struct {
	// Capabilities is the ServerCapabilities object, canonicalized: see
	// Canonical.
	Capabilities any `json:"capabilities"`
	// Server is the serverInfo from initialize, when the server sent one.
	Server *Server `json:"server,omitzero"`
	Spec   string  `json:"spec"`
	Client string  `json:"client"`
	// PositionEncoding is the encoding the server chose.
	PositionEncoding string `json:"position_encoding"`
	// Registrations are the capabilities registered dynamically and not
	// unregistered by the time the server went quiet, without their
	// random ids, sorted.
	Registrations []Registration `json:"registrations"`
	// IncompleteReasons says why a snapshot is incomplete; it is always
	// a list, empty when the capture finished.
	IncompleteReasons []string `json:"incomplete_reasons"`
	SchemaVersion     int      `json:"schema_version"`
	// Incomplete is true when the server never went quiet, so a later
	// registration may be missing.
	Incomplete bool `json:"incomplete"`
}

// Server is the server's self-description.
type Server struct {
	Name    string `json:"name"`
	Version string `json:"version,omitzero"`
}

// Registration is one dynamic registration.
type Registration struct {
	Options any    `json:"options,omitzero"`
	Method  string `json:"method"`
}

// Reasons an incomplete snapshot carries.
const (
	// ReasonUnsettled means the server kept sending messages until the
	// settle timeout, so registrations may still have been on their way.
	ReasonUnsettled = "registrations_unsettled"
)
