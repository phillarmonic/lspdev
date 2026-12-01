package client

import (
	"context"
	"encoding/json/jsontext"
	"net/url"
	"path"
	"sync"

	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/diagstore"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
	"github.com/phillarmonic/lspdev/internal/transport"
	"github.com/phillarmonic/lspdev/internal/workspace"
)

// Client is one LSP session over a transport link.
type Client struct {
	link        *transport.Link
	conn        *jsonrpc.Conn
	ws          *workspace.Workspace
	langs       map[string]string
	observers   map[uint64]jsonrpc.Tap
	regs        *registry
	progress    *progressTracker
	diags       *diagstore.Store
	partials    map[string]func(jsontext.Value)
	result      *lsp318.InitializeResult
	exit        *ExitStatus
	encoding    document.Encoding
	caps        jsontext.Value
	rawResult   jsontext.Value
	messages    []Message
	edits       []AppliedEdit
	cfg         Config
	nextObs     uint64
	nextPartial uint64
	obsMu       sync.RWMutex
	closeOnce   sync.Once
	mu          sync.Mutex
	state       State
}

// New starts a session on link. It resolves the capabilities to send now,
// so a bad profile or override fails before anything reaches the server.
// The session owns link from here on: Exit and Close close it.
func New(link *transport.Link, cfg Config) (*Client, error) {
	cfg = cfg.withDefaults()
	caps := cfg.Capabilities
	if caps == nil {
		var err error
		if caps, err = clientprofile.Resolve(cfg.Cell, cfg.Overrides...); err != nil {
			return nil, err
		}
	}
	c := &Client{
		link:      link,
		cfg:       cfg,
		caps:      caps,
		langs:     map[string]string{},
		observers: map[uint64]jsonrpc.Tap{},
		regs:      newRegistry(),
		progress:  newProgressTracker(),
		diags:     diagstore.New(),
		partials:  map[string]func(jsontext.Value){},
		encoding:  document.UTF16,
	}
	c.ws = workspace.New(c.encoding)
	if cfg.Tap != nil {
		c.Observe(cfg.Tap)
	}
	c.conn = link.Conn(jsonrpc.Options{
		Handler:        c.serve,
		Tap:            c.tap,
		RequestTimeout: cfg.RequestTimeout,
	})
	return c, nil
}

// Observe subscribes fn to every frame in both directions. fn runs on the
// connection's goroutines and must return quickly. The returned function
// unsubscribes it.
func (c *Client) Observe(fn jsonrpc.Tap) (cancel func()) {
	c.obsMu.Lock()
	defer c.obsMu.Unlock()
	id := c.nextObs
	c.nextObs++
	c.observers[id] = fn
	return func() {
		c.obsMu.Lock()
		defer c.obsMu.Unlock()
		delete(c.observers, id)
	}
}

func (c *Client) tap(e jsonrpc.Event) {
	c.obsMu.RLock()
	defer c.obsMu.RUnlock()
	for _, fn := range c.observers {
		fn(e)
	}
}

// Conn is the raw JSON-RPC connection, for probes that must send what the
// state machine forbids, such as a request before initialize.
func (c *Client) Conn() *jsonrpc.Conn { return c.conn }

// Link is the transport the session runs on.
func (c *Client) Link() *transport.Link { return c.link }

// Capabilities is the ClientCapabilities object the session sends.
func (c *Client) Capabilities() jsontext.Value { return c.caps }

// Encoding is the negotiated position encoding; UTF-16 until initialize
// has been answered.
func (c *Client) Encoding() document.Encoding {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.encoding
}

// Close ends the session at once: it closes the connection and the link,
// which stops a server child that is still running. Use Shutdown and Exit
// for an orderly end. Close is safe to call more than once and after Exit.
func (c *Client) Close(ctx context.Context) error {
	var err error
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.state = StateExited
		c.mu.Unlock()
		// The stream error is noise: the server may have closed it first,
		// and the link reports how the server itself ended.
		_ = c.conn.Close()
		err = c.link.Close(ctx)
	})
	return err
}

func protocolURI(s string) protocol.URI { return protocol.URI(s) }

// folderName is the last path segment of a URI, the name editors show.
func folderName(uri string) string {
	if u, err := url.Parse(uri); err == nil && u.Path != "" {
		return path.Base(u.Path)
	}
	return uri
}
