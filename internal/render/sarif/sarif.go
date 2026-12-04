// Package sarif writes SARIF 2.1.0 logs, the static analysis format code
// scanning tools such as GitHub's read. It holds only the subset lspdev
// emits: one run, the rules it ran, and the results it found.
package sarif

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"io"
)

// Version and Schema identify SARIF 2.1.0.
const (
	Version = "2.1.0"
	Schema  = "https://json.schemastore.org/sarif-2.1.0.json"
)

// Levels a result can have.
const (
	LevelError   = "error"
	LevelWarning = "warning"
	LevelNote    = "note"
)

type (
	// Log is a SARIF log file.
	Log struct {
		Schema  string `json:"$schema"`
		Version string `json:"version"`
		Runs    []Run  `json:"runs"`
	}

	// Run is one invocation of a tool.
	//nolint:govet // member order follows the SARIF specification's examples
	Run struct {
		Tool    Tool     `json:"tool"`
		Results []Result `json:"results"`
		// AutomationDetails is the run's category. Code scanning keys a run by
		// it, so a log with one run per matrix cell names each cell.
		AutomationDetails *AutomationDetails `json:"automationDetails,omitzero"`
		// Properties is the run's property bag, such as the client
		// profile and LSP version a check cell ran with.
		Properties map[string]any `json:"properties,omitzero"`
	}

	// AutomationDetails identifies the analysis a run reports.
	AutomationDetails struct {
		ID string `json:"id"`
	}

	// Tool names the analyzer.
	Tool struct {
		Driver Driver `json:"driver"`
	}

	// Driver is the tool component that ran the rules.
	Driver struct {
		Name           string       `json:"name"`
		Version        string       `json:"version,omitzero"`
		InformationURI string       `json:"informationUri,omitzero"`
		Rules          []Descriptor `json:"rules"`
	}

	// Descriptor describes one rule.
	//
	//nolint:govet // member order follows the SARIF specification's examples
	Descriptor struct {
		ID                   string         `json:"id"`
		Name                 string         `json:"name,omitzero"`
		ShortDescription     Message        `json:"shortDescription"`
		HelpURI              string         `json:"helpUri,omitzero"`
		DefaultConfiguration Configuration  `json:"defaultConfiguration"`
		Properties           map[string]any `json:"properties,omitzero"`
	}

	// Configuration is a rule's default reporting level.
	Configuration struct {
		Level string `json:"level"`
	}

	// Result is one finding.
	//
	//nolint:govet // member order follows the SARIF specification's examples
	Result struct {
		RuleID     string         `json:"ruleId"`
		RuleIndex  int            `json:"ruleIndex"`
		Level      string         `json:"level"`
		Message    Message        `json:"message"`
		Locations  []Location     `json:"locations,omitzero"`
		Properties map[string]any `json:"properties,omitzero"`
	}

	// Message is plain text.
	Message struct {
		Text string `json:"text"`
	}

	// Location points at an artifact, such as a document URI.
	Location struct {
		PhysicalLocation PhysicalLocation `json:"physicalLocation"`
	}

	// PhysicalLocation names the artifact.
	PhysicalLocation struct {
		ArtifactLocation ArtifactLocation `json:"artifactLocation"`
	}

	// ArtifactLocation is the artifact's URI.
	ArtifactLocation struct {
		URI string `json:"uri"`
	}
)

// New returns an empty log with one run for the named tool.
func New(name, version, informationURI string) *Log {
	return &Log{
		Schema:  Schema,
		Version: Version,
		Runs: []Run{{
			Tool:    Tool{Driver: Driver{Name: name, Version: version, InformationURI: informationURI, Rules: []Descriptor{}}},
			Results: []Result{},
		}},
	}
}

// Write writes the log as indented, deterministic JSON.
func (l *Log) Write(w io.Writer) error {
	b, err := json.Marshal(l, json.Deterministic(true))
	if err != nil {
		return err
	}
	v := jsontext.Value(b)
	if err = v.Indent(jsontext.WithIndent("  ")); err != nil {
		return err
	}
	_, err = w.Write(append(v, '\n'))
	return err
}
