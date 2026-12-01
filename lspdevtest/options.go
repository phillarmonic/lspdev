package lspdevtest

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/phillarmonic/lspdev/internal/app/session"
)

// Option configures Run or Check.
type Option func(*config)

type config struct {
	target    *session.Target
	settings  any
	update    *bool
	workspace string
	failOn    string
	specs     []string
	clients   []string
}

func newConfig(opts []Option) (*config, error) {
	c := &config{workspace: "testdata", failOn: "error"}
	for _, o := range opts {
		o(c)
	}
	if c.settings != nil {
		b, err := json.Marshal(c.settings)
		if err != nil {
			return nil, fmt.Errorf("lspdevtest: WithSettings: %w", err)
		}
		if c.target == nil {
			return nil, errors.New("lspdevtest: WithSettings needs Command, InProcess, or TCP")
		}
		c.target.Settings = jsontext.Value(b)
	}
	return c, nil
}

// updating reports whether golden files should be rewritten: by
// WithUpdateGoldens, or else by a -update flag the test binary defines.
func (c *config) updating() bool {
	if c.update != nil {
		return *c.update
	}
	if f := flag.Lookup("update"); f != nil {
		return f.Value.String() == "true"
	}
	return false
}

// Command runs the server as a child process with this argv, talking LSP
// over its stdin and stdout.
func Command(argv ...string) Option {
	return func(c *config) {
		c.target = &session.Target{Argv: append([]string{}, argv...)}
	}
}

// InProcess runs the server in the test's own process: serve is called
// once per session with the stream the client writes to and the stream it
// reads from, and must serve until the reader ends. A server built like
// NewServer(stdin, stdout) needs no binary this way.
func InProcess(serve func(io.Reader, io.Writer) error) Option {
	return func(c *config) {
		c.target = &session.Target{Serve: func(_ context.Context, stream io.ReadWriteCloser) error {
			return serve(stream, stream)
		}}
	}
}

// TCP connects to a server already listening at host:port.
func TCP(addr string) Option {
	return func(c *config) {
		c.target = &session.Target{Transport: "tcp", Address: addr}
	}
}

// WithSpec runs as these LSP versions, such as "3.17" and "3.18", or
// "all", replacing the suites' own spec lists.
func WithSpec(versions ...string) Option {
	return func(c *config) { c.specs = append(c.specs, versions...) }
}

// WithClientProfile runs as these client profiles, such as "vscode" and
// "neovim", or "all", replacing the suites' own client_profiles.
func WithClientProfile(profiles ...string) Option {
	return func(c *config) { c.clients = append(c.clients, profiles...) }
}

// WithSettings answers workspace/configuration with v, encoded as JSON.
// A suite's own settings take precedence.
func WithSettings(v any) Option {
	return func(c *config) { c.settings = v }
}

// WithUpdateGoldens rewrites golden files that are missing or differ
// instead of failing. Without it, Run honours a -update flag the test
// binary defines.
func WithUpdateGoldens(update bool) Option {
	return func(c *config) { c.update = &update }
}

// WithWorkspace is the directory of files Check opens, and the
// workspace root it reports. Default "testdata".
func WithWorkspace(dir string) Option {
	return func(c *config) { c.workspace = dir }
}

// WithFailOn is the lowest severity of conformance violation that fails
// Check: "error" (the default), "warning", or "info".
func WithFailOn(severity string) Option {
	return func(c *config) { c.failOn = severity }
}
