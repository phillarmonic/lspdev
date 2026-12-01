package schema

import "encoding/json/jsontext"

// SchemaVersion is the only suite document version this lspdev reads.
const SchemaVersion = 1

// Suite is one reviewable YAML or JSON test file. Secret values are never
// stored here, only the names of the environment variables that hold them.
type Suite struct {
	Variables map[string]string `json:"variables,omitzero"`
	// Budgets are lspdev bench's limits; lspdev test ignores them.
	Budgets     map[string]string `json:"budgets,omitzero"`
	Secrets     map[string]Secret `json:"secrets,omitzero"`
	Markers     Markers           `json:"markers,omitzero"`
	Defaults    Defaults          `json:"defaults,omitzero"`
	Workspace   Workspace         `json:"workspace,omitzero"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitzero"`
	// Dir is the directory of the suite file, which workspace.dir and
	// golden paths are relative to. It is empty for a suite loaded from
	// bytes.
	Dir            string         `json:"-"`
	Target         Target         `json:"target"`
	Conformance    Conformance    `json:"conformance,omitzero"`
	Spec           Versions       `json:"spec,omitzero"`
	ClientProfiles []string       `json:"client_profiles,omitzero"`
	Settings       jsontext.Value `json:"settings,omitzero"`
	InitOptions    jsontext.Value `json:"init_options,omitzero"`
	Cases          []Case         `json:"cases"`
	SchemaVersion  int            `json:"schema_version"`
}

// Target selects exactly one server: a profile from lspdev.toml, an argv
// that lspdev starts and speaks to over stdio, or a TCP address to dial.
// Command is an argv array, never a shell line.
type Target struct {
	Env     map[string]string `json:"env,omitzero"`
	Profile string            `json:"profile,omitzero"`
	TCP     string            `json:"tcp,omitzero"`
	CWD     string            `json:"cwd,omitzero"`
	Command []string          `json:"command,omitzero"`
}

// Workspace is the project the server sees. Dir is a directory relative to
// the suite file, copied before each run; Files are inline documents, laid
// over Dir, keyed by path relative to the workspace root.
type Workspace struct {
	Files map[string]string `json:"files,omitzero"`
	Dir   string            `json:"dir,omitzero"`
}

// Markers are the delimiters of inline position markers. The defaults are
// "{" and "}", giving {|name}, {[name}, and {name]}.
type Markers struct {
	Open  string `json:"open,omitzero"`
	Close string `json:"close,omitzero"`
}

// Defaults apply when a case or step leaves a field out. Durations are Go
// duration strings such as "10s".
type Defaults struct {
	// Timeout bounds one case.
	Timeout string `json:"timeout,omitzero"`
	// Settle is how long diagnostics must stay unchanged to count as
	// settled.
	Settle string `json:"settle,omitzero"`
}

// Conformance tunes the rule engine that observes every run.
type Conformance struct {
	// FailOn is the lowest severity that fails a run: error, warning,
	// info, or never. Default error.
	FailOn string `json:"fail_on,omitzero"`
	// Allow lists rule IDs whose violations are reported as suppressed.
	Allow []string `json:"allow,omitzero"`
}

// Secret names an environment variable. There is no value field.
type Secret struct {
	FromEnv string `json:"from_env"`
}

// Case is an ordered list of steps run on one fresh server session.
type Case struct {
	Name    string `json:"name"`
	Timeout string `json:"timeout,omitzero"`
	// Skip, when set, is the reason the case does not run.
	Skip  string `json:"skip,omitzero"`
	Steps []Step `json:"steps"`
}

// Capture binds the value at a JSON path in this step's result to a
// case-local variable, used later as ${name}.
type Capture struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// ExpectError makes the step pass only when the server answers with a
// JSON-RPC error. Code and Message narrow which error.
type ExpectError struct {
	Code    *int   `json:"code,omitzero"`
	Message string `json:"message,omitzero"`
}
