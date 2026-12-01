package cli

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"sync"
)

// Command is one lspdev subcommand.
type Command struct {
	// Run executes the command. A nil error exits 0; otherwise the error's
	// errclass decides the exit code. A command that writes its own JSON
	// result on failure wraps the error in errclass.Rendered.
	Run func(env *Env) error
	// Name is the argv word that selects the command.
	Name string
	// Summary is the one-line description shown in help.
	Summary string
}

// Env carries the parsed global options and the streams for one command run.
type Env struct {
	// Stdin is the process's standard input; nil means os.Stdin. Only
	// the proxy reads it.
	Stdin  io.ReadCloser
	Stdout io.Writer
	Stderr io.Writer
	// Args are the arguments after the command name.
	Args   []string
	Global Global
}

var (
	registryMu sync.RWMutex
	registry   = map[string]Command{}
)

// Register adds a command. It panics on an empty or duplicate name, since
// both are programming errors caught by any test that loads the package.
func Register(c Command) {
	if c.Name == "" || c.Run == nil {
		panic("cli: command needs a name and a Run func")
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, dup := registry[c.Name]; dup {
		panic(fmt.Sprintf("cli: command %q registered twice", c.Name))
	}
	registry[c.Name] = c
}

func lookup(name string) (Command, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	c, ok := registry[name]
	return c, ok
}

// commands returns every registered command sorted by name.
func commands() []Command {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]Command, 0, len(registry))
	for _, c := range registry {
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b Command) int { return cmp.Compare(a.Name, b.Name) })
	return out
}
