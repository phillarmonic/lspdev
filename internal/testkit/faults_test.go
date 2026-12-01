package testkit

import (
	"errors"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/metamodel"
	"github.com/phillarmonic/lspdev/internal/shape"
)

// These tests show each registered fault really changes behaviour, and
// that the well-behaved server does the opposite. Conformance rules add
// their own pair of tests when they land.

func TestLabRejectsRequestsBeforeInitialize(t *testing.T) {
	s := startLab(t, LabSpec(t))
	_, err := s.conn.Call(t.Context(), "textDocument/hover", position(0, 0))
	var re *jsonrpc.ResponseError
	if !errors.As(err, &re) || re.Code != jsonrpc.CodeServerNotInitialized {
		t.Fatalf("err %v", err)
	}
}

func TestFaultAnswerBeforeInitialize(t *testing.T) {
	s := startLab(t, LabSpec(t, "lifecycle.answer-before-initialize"))
	_, err := s.conn.Call(t.Context(), "textDocument/hover", position(0, 0))
	var re *jsonrpc.ResponseError
	if errors.As(err, &re) && re.Code == jsonrpc.CodeServerNotInitialized {
		t.Fatal("fault did not answer before initialize")
	}
}

func TestExitWithoutShutdown(t *testing.T) {
	for _, tc := range []struct {
		faults []string
		want   int
	}{
		{want: 1},
		{faults: []string{"lifecycle.exit-zero-without-shutdown"}, want: 0},
	} {
		s := startLab(t, LabSpec(t, tc.faults...))
		s.open(map[string]any{})
		s.notify("exit", nil)
		p := s.link.Process()
		select {
		case <-p.Done():
		case <-time.After(10 * time.Second):
			t.Fatal("lab server did not exit")
		}
		if p.ExitCode() != tc.want {
			t.Errorf("faults %v: exit %d, want %d", tc.faults, p.ExitCode(), tc.want)
		}
	}
}

// In `"é" + x` the é is one UTF-16 unit but two UTF-8 bytes, so x starts
// at character 6 in UTF-16 and at byte 7.
func TestFaultHoverByteColumns(t *testing.T) {
	hoverRange := func(faults ...string) (start, end int) {
		s := startLab(t, LabSpec(t, faults...))
		s.call("initialize", map[string]any{"processId": nil, "rootUri": nil, "capabilities": map[string]any{}})
		s.notify("initialized", map[string]any{})
		s.notify("textDocument/didOpen", map[string]any{
			"textDocument": map[string]any{"uri": labURI, "languageId": "lab", "version": 1, "text": "let é = 1\n\"é\" + x\n"},
		})
		r := decodeJSON[struct {
			Range struct {
				Start struct {
					Character int `json:"character"`
				} `json:"start"`
				End struct {
					Character int `json:"character"`
				} `json:"end"`
			} `json:"range"`
		}](t, s.call("textDocument/hover", position(1, 6)))
		return r.Range.Start.Character, r.Range.End.Character
	}
	if s, e := hoverRange(); s != 6 || e != 7 {
		t.Fatalf("utf-16 hover range %d-%d, want 6-7", s, e)
	}
	if s, e := hoverRange("hover.byte-columns"); s != 7 || e != 8 {
		t.Fatalf("faulty hover range %d-%d, want 7-8", s, e)
	}
}

func TestFaultHoverMissingContents(t *testing.T) {
	model, err := metamodel.Load("3.17")
	if err != nil {
		t.Fatal(err)
	}
	v := shape.New(model, shape.Options{Strict: true})
	s := startLab(t, LabSpec(t, "hover.missing-contents"))
	s.open(map[string]any{})
	vs, err := v.Result("textDocument/hover", s.call("textDocument/hover", position(1, 8)))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Kind != shape.MissingProperty || vs[0].Path != "/contents" {
		t.Fatalf("violations %+v", vs)
	}
}
