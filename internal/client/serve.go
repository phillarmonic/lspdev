package client

import (
	"context"
	json "encoding/json/v2"
	"runtime/pprof"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol"
)

// handler answers one server-to-client request or notification.
type handler func(c *Client, ctx context.Context, m *jsonrpc.Message) (any, error)

// requests are the server-to-client requests the client answers. Anything
// else gets MethodNotFound.
var requests = map[string]handler{
	"workspace/configuration":               (*Client).configuration,
	"workspace/workspaceFolders":            (*Client).workspaceFolders,
	"client/registerCapability":             (*Client).registerCapability,
	"client/unregisterCapability":           (*Client).unregisterCapability,
	"window/workDoneProgress/create":        (*Client).createProgress,
	"window/showMessageRequest":             (*Client).showMessageRequest,
	"window/showDocument":                   (*Client).showDocument,
	"workspace/applyEdit":                   (*Client).applyEdit,
	"workspace/semanticTokens/refresh":      refresh,
	"workspace/codeLens/refresh":            refresh,
	"workspace/inlayHint/refresh":           refresh,
	"workspace/inlineValue/refresh":         refresh,
	"workspace/diagnostic/refresh":          refresh,
	"workspace/foldingRange/refresh":        refresh,
	"workspace/textDocumentContent/refresh": refresh,
}

// notifications are the server-to-client notifications the client keeps
// state for. Every notification also reaches Config.OnNotification.
var notifications = map[string]handler{
	"$/progress":                      (*Client).progressNotification,
	"textDocument/publishDiagnostics": (*Client).publishDiagnostics,
	"window/showMessage":              (*Client).showMessage,
	"window/logMessage":               (*Client).logMessage,
	"telemetry/event":                 (*Client).telemetry,
	"$/logTrace":                      (*Client).logTrace,
}

// serve is the connection's handler for everything the server sends.
func (c *Client) serve(ctx context.Context, m *jsonrpc.Message) (result any, err error) {
	pprof.Do(ctx, labels(m.Method, "server-to-client"), func(ctx context.Context) {
		result, err = c.dispatch(ctx, m)
	})
	return result, err
}

func (c *Client) dispatch(ctx context.Context, m *jsonrpc.Message) (any, error) {
	if m.Kind() == jsonrpc.KindNotification {
		if h, ok := notifications[m.Method]; ok {
			_, _ = h(c, ctx, m)
		}
		if c.cfg.OnNotification != nil {
			c.cfg.OnNotification(m)
		}
		return protocol.Null{}, nil // ignored for a notification
	}
	h, ok := requests[m.Method]
	if !ok {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeMethodNotFound, Message: "lspdev does not handle " + m.Method}
	}
	return h(c, ctx, m)
}

// decode reads a message's params into T, answering InvalidParams when
// they do not fit.
func decode[T any](m *jsonrpc.Message) (T, error) {
	var p T
	if err := json.Unmarshal(m.Params, &p); err != nil {
		return p, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidParams, Message: m.Method + ": " + err.Error()}
	}
	return p, nil
}

// refresh answers the workspace/*/refresh requests. lspdev re-requests
// nothing on its own, so it only records them through the tap.
func refresh(*Client, context.Context, *jsonrpc.Message) (any, error) {
	return protocol.Null{}, nil
}
