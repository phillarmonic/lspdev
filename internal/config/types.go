package config

// FileNames are the names Find looks for, in order, in each directory.
var FileNames = []string{"lspdev.toml", ".lspdev.toml"}

// Transport names accepted in a profile.
const (
	TransportStdio  = "stdio"
	TransportTCP    = "tcp"
	TransportListen = "listen"
)

// File is one parsed lspdev.toml.
type File struct {
	Profiles map[string]Profile
	// Path is the file the profiles came from. Relative paths in a
	// profile resolve against its directory.
	Path string
	// Default names the profile used when no --profile is given.
	Default string
	Version int
}

// Profile describes one server and how to drive it.
type Profile struct {
	Env map[string]string
	// Budgets are lspdev bench's limits, from [profiles.NAME.budgets]:
	// "metric[:stat]" to a duration, or to a size for peak_rss.
	Budgets map[string]string
	// Name is the key under [profiles].
	Name string
	// Cwd is the server's working directory.
	Cwd string
	// Transport is stdio (the default), tcp, or listen.
	Transport string
	// Address is host:port for the tcp transport.
	Address string
	// Spec is the LSP version, 3.17 or 3.18.
	Spec string
	// Client is the client capability profile, such as vscode.
	Client string
	// Root is the workspace root folder, sent as rootUri and the single
	// workspace folder.
	Root string
	// Timeout bounds the whole command, as a Go duration.
	Timeout string
	// Settings answer workspace/configuration. They are JSON, inline or
	// read from SettingsFile.
	Settings     string
	SettingsFile string
	// InitOptions are sent as initializationOptions, inline JSON or read
	// from InitOptionsFile.
	InitOptions     string
	InitOptionsFile string
	// Command is the server argv, without a shell.
	Command []string
}
