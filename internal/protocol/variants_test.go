package protocol_test

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"testing"

	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// TestOrTypesPickTheRightVariant checks the Go types decoding chooses, not
// just that the bytes survive.
func TestOrTypesPickTheRightVariant(t *testing.T) {
	var hover lsp318.Hover
	if err := json.Unmarshal([]byte(`{"contents":["x",{"language":"go","value":"y"}]}`), &hover); err != nil {
		t.Fatal(err)
	}
	if got := typeName(hover.Contents.Value); got != "[]lsp318.MarkedString" {
		t.Fatalf("contents decoded as %s", got)
	}

	var edit lsp317.WorkspaceEdit
	err := json.Unmarshal([]byte(`{"documentChanges":[
		{"textDocument":{"uri":"file:///a","version":1},"edits":[]},
		{"kind":"create","uri":"file:///b"},
		{"kind":"rename","oldUri":"file:///b","newUri":"file:///c"},
		{"kind":"delete","uri":"file:///c"}]}`), &edit)
	if err != nil {
		t.Fatal(err)
	}
	wantTypes := []string{"lsp317.TextDocumentEdit", "lsp317.CreateFile", "lsp317.RenameFile", "lsp317.DeleteFile"}
	for i, c := range edit.DocumentChanges {
		if got := typeName(c.Value); got != wantTypes[i] {
			t.Errorf("documentChanges[%d] is %s, want %s", i, got, wantTypes[i])
		}
	}

	var sync lsp317.ServerCapabilities
	if err := json.Unmarshal([]byte(`{"textDocumentSync":2}`), &sync); err != nil {
		t.Fatal(err)
	}
	if k, ok := sync.TextDocumentSync.Value.(lsp317.TextDocumentSyncKind); !ok || k != lsp317.TextDocumentSyncKindIncremental {
		t.Errorf("textDocumentSync: %#v", sync.TextDocumentSync.Value)
	}
}

func typeName(v any) string { return fmt.Sprintf("%T", v) }

func TestOrTypeRejectsForeignValues(t *testing.T) {
	_, err := json.Marshal(lsp318.Hover{Contents: lsp318.HoverContents{Value: 42}})
	var ve *protocol.VariantError
	if !errors.As(err, &ve) {
		t.Fatalf("want VariantError, got %v", err)
	}
	var h lsp318.Hover
	err = json.Unmarshal([]byte(`{"contents":true}`), &h)
	if !errors.As(err, &ve) {
		t.Fatalf("want VariantError decoding a bool, got %v", err)
	}
}

func TestOptionalScalarsKeepZeroValues(t *testing.T) {
	in := `{"title":"","isPreferred":false}`
	var a lsp318.CodeAction
	if err := json.Unmarshal([]byte(in), &a); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != in {
		t.Errorf("got %s, want %s", out, in)
	}
}

func TestMethodDescriptorsAreTyped(t *testing.T) {
	// Each call compiles only if the descriptor has exactly this type.
	hover := func(protocol.RequestType[lsp318.HoverParams, protocol.Nullable[lsp318.Hover]]) {}
	hover(lsp318.MethodTextDocumentHover)
	diags := func(protocol.NotificationType[lsp317.PublishDiagnosticsParams]) {}
	diags(lsp317.MethodTextDocumentPublishDiagnostics)
	shutdown := func(protocol.RequestType[protocol.NoParams, protocol.Null]) {}
	shutdown(lsp317.MethodShutdown)
	if lsp317.MethodExit.Method != "exit" {
		t.Error(lsp317.MethodExit.Method)
	}
}
