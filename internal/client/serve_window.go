package client

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// Message is one message the server showed or logged.
type Message struct {
	// Method is the notification or request that carried it, such as
	// window/logMessage.
	Method string `json:"method"`
	Text   string `json:"text"`
	// Data is the telemetry payload or the trace's verbose text.
	Data jsontext.Value `json:"data,omitzero"`
	// Type is the MessageType, 1 (error) to 5 (debug); 0 for telemetry
	// and traces.
	Type lsp318.MessageType `json:"type,omitzero"`
}

func (c *Client) record(msg Message) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.messages = append(c.messages, msg)
}

// Messages lists what the server showed, logged, traced, or sent as
// telemetry, in arrival order.
func (c *Client) Messages() []Message {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Message(nil), c.messages...)
}

func (c *Client) showMessage(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp318.ShowMessageParams](m)
	if err == nil {
		c.record(Message{Method: m.Method, Type: p.Type, Text: p.Message})
	}
	return nil, err
}

func (c *Client) logMessage(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp318.LogMessageParams](m)
	if err == nil {
		c.record(Message{Method: m.Method, Type: p.Type, Text: p.Message})
	}
	return nil, err
}

func (c *Client) telemetry(_ context.Context, m *jsonrpc.Message) (any, error) {
	c.record(Message{Method: m.Method, Data: m.Params})
	return protocol.Null{}, nil
}

func (c *Client) logTrace(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp318.LogTraceParams](m)
	if err == nil {
		msg := Message{Method: m.Method, Text: p.Message}
		if p.Verbose != nil {
			msg.Data, _ = json.Marshal(*p.Verbose)
		}
		c.record(msg)
	}
	return nil, err
}

// showMessageRequest records the prompt and answers it with
// Config.ShowMessageResponse, or the first action.
func (c *Client) showMessageRequest(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp318.ShowMessageRequestParams](m)
	if err != nil {
		return nil, err
	}
	c.record(Message{Method: m.Method, Type: p.Type, Text: p.Message})
	var pick *lsp318.MessageActionItem
	switch {
	case c.cfg.ShowMessageResponse != nil:
		pick = c.cfg.ShowMessageResponse(p)
	case len(p.Actions) > 0:
		pick = &p.Actions[0]
	}
	if pick == nil {
		return protocol.Null{}, nil
	}
	return pick, nil
}

// showDocument records the request and reports success: lspdev has no
// screen, so "shown" means noted.
func (c *Client) showDocument(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp318.ShowDocumentParams](m)
	if err != nil {
		return nil, err
	}
	c.record(Message{Method: m.Method, Text: string(p.URI)})
	return lsp318.ShowDocumentResult{Success: true}, nil
}

func (c *Client) registerCapability(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp318.RegistrationParams](m)
	if err != nil {
		return nil, err
	}
	regs := make([]Registration, len(p.Registrations))
	for i, r := range p.Registrations {
		regs[i] = Registration{ID: r.ID, Method: r.Method, Options: r.RegisterOptions}
	}
	if err := c.regs.add(regs); err != nil {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
	}
	return protocol.Null{}, nil
}

func (c *Client) unregisterCapability(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp318.UnregistrationParams](m)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(p.Unregisterations))
	for i, u := range p.Unregisterations {
		ids[i] = u.ID
	}
	if err := c.regs.remove(ids); err != nil {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
	}
	return protocol.Null{}, nil
}

func (c *Client) createProgress(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp318.WorkDoneProgressCreateParams](m)
	if err != nil {
		return nil, err
	}
	if err := c.progress.create(tokenString(p.Token.Value)); err != nil {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
	}
	return protocol.Null{}, nil
}

func (c *Client) progressNotification(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp318.ProgressParams](m)
	if err != nil {
		return nil, err
	}
	token := tokenString(p.Token.Value)
	if sink := c.partialSink(token); sink != nil {
		sink(p.Value)
		return protocol.Null{}, nil
	}
	switch c.progress.update(token, p.Value) {
	case "begin":
		c.diags.BeginWork(token)
	case "end":
		c.diags.EndWork(token)
	}
	return protocol.Null{}, nil
}
