package lab

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// Base protocol faults. Most of them break the response to one
// textDocument/documentSymbol request, so a test triggers each by sending
// that request and nothing else in the session is affected.
var (
	faultWrongJSONRPCVersion = register("base.wrong-jsonrpc-version",
		`answers textDocument/documentSymbol with "jsonrpc": "1.0"`)
	faultLFHeaders = register("base.lf-headers",
		`ends the header lines of the textDocument/documentSymbol response with "\n" instead of "\r\n"`)
	faultNoResponse = register("base.no-response",
		"never answers textDocument/documentSymbol")
	faultDuplicateResponse = register("base.duplicate-response",
		"answers textDocument/documentSymbol twice")
	faultResultAndError = register("base.result-and-error",
		"answers textDocument/documentSymbol with both a result and an error")
	faultNoResultOrError = register("base.no-result-or-error",
		"answers textDocument/documentSymbol with neither a result nor an error")
	faultReservedErrorCode = register("base.reserved-error-code",
		"fails textDocument/documentSymbol with -32850, a code in the LSP reserved range that the specification does not define")
	faultSpuriousCancel = register("base.spurious-request-cancelled",
		"fails textDocument/documentSymbol with RequestCancelled although the client never cancelled it")
	faultIgnoreCancel = register("base.ignore-cancelled",
		"never answers a textDocument/documentSymbol request once the client cancels it")
	faultAnswerDollarRequest = register("base.answer-dollar-request",
		"answers requests whose method starts with $/ with null instead of MethodNotFound")
)

// wireFaults break the response frame itself, so they are applied by
// faultStream as the frame is written.
var wireFaults = []string{faultWrongJSONRPCVersion, faultLFHeaders, faultNoResponse, faultDuplicateResponse, faultResultAndError, faultNoResultOrError}

// wire tracks which responses faultStream must break, by request id.
type wire struct {
	ids map[string]string
	mu  sync.Mutex
}

func (w *wire) mark(id *jsonrpc.ID, fault string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ids == nil {
		w.ids = map[string]string{}
	}
	w.ids[id.String()] = fault
}

func (w *wire) take(id string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	f := w.ids[id]
	delete(w.ids, id)
	return f
}

// documentSymbolFault applies the base faults to a documentSymbol
// request. A non-nil error is the fault's answer; nil lets the handler
// answer, with the response frame possibly broken on its way out.
func (s *server) documentSymbolFault(ctx context.Context, m *jsonrpc.Message) error {
	for _, f := range wireFaults {
		if s.faults.on(f) {
			s.wire.mark(m.ID, f)
			return nil
		}
	}
	switch {
	case s.faults.on(faultReservedErrorCode):
		return &jsonrpc.ResponseError{Code: -32850, Message: "lab fault: undefined reserved code"}
	case s.faults.on(faultSpuriousCancel):
		return &jsonrpc.ResponseError{Code: jsonrpc.CodeRequestCancelled, Message: "lab fault: cancelled"}
	case s.faults.on(faultIgnoreCancel):
		<-ctx.Done() // the client's $/cancelRequest, or the connection closing
		s.wire.mark(m.ID, faultNoResponse)
		return &jsonrpc.ResponseError{Code: jsonrpc.CodeRequestCancelled, Message: "cancelled"}
	}
	return nil
}

// answersDollarRequest reports whether a $/ request gets a result.
func (s *server) answersDollarRequest(m *jsonrpc.Message) bool {
	return m.ID != nil && strings.HasPrefix(m.Method, "$/") && s.faults.on(faultAnswerDollarRequest)
}

// faultStream writes frames through, breaking the responses wire marks,
// and tells inflight when a response leaves. jsonrpc.Conn writes each
// frame in one Write call.
type faultStream struct {
	io.ReadWriteCloser
	wire     *wire
	inflight *inflight
}

func (f faultStream) Write(p []byte) (int, error) {
	_, body, ok := bytes.Cut(p, []byte("\r\n\r\n"))
	var head struct {
		ID     *jsonrpc.ID `json:"id"`
		Method string      `json:"method"`
	}
	if !ok || json.Unmarshal(body, &head) != nil || head.ID == nil || head.Method != "" {
		return f.ReadWriteCloser.Write(p)
	}
	id := head.ID.String()
	defer f.inflight.answered(id)
	var out []byte
	switch f.wire.take(id) {
	case "":
		out = p
	case faultNoResponse:
		return len(p), nil
	case faultDuplicateResponse:
		out = slices.Concat(p, p)
	case faultWrongJSONRPCVersion:
		out = jsonrpc.EncodeFrame(bytes.Replace(body, []byte(`"jsonrpc":"2.0"`), []byte(`"jsonrpc":"1.0"`), 1))
	case faultLFHeaders:
		out = bytes.Replace(p, []byte("\r\n\r\n"), []byte("\n\n"), 1)
	case faultResultAndError:
		raw, _ := json.Marshal(head.ID)
		out = jsonrpc.EncodeFrame([]byte(`{"jsonrpc":"2.0","id":` + string(raw) + `,"result":null,"error":{"code":-32603,"message":"lab fault"}}`))
	case faultNoResultOrError:
		raw, _ := json.Marshal(head.ID)
		out = jsonrpc.EncodeFrame([]byte(`{"jsonrpc":"2.0","id":` + string(raw) + `}`))
	}
	if _, err := f.ReadWriteCloser.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}
