package protocol_test

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

var tables = map[string]*protocol.MethodTable{
	lsp317.Version: lsp317.Methods,
	lsp318.Version: lsp318.Methods,
}

type sample struct {
	Method string         `json:"method"`
	Part   string         `json:"part"`
	Value  jsontext.Value `json:"value"`
}

// canonical returns the RFC 8785 form of v, so two encodings compare byte
// for byte regardless of member order and whitespace.
func canonical(t *testing.T, v jsontext.Value) []byte {
	t.Helper()
	c := bytes.Clone(v)
	if err := (*jsontext.Value)(&c).Canonicalize(); err != nil {
		t.Fatal(err)
	}
	return c
}

// TestSamplesRoundTrip decodes every sample message into the type the
// method table names, encodes it again, and requires the canonical bytes to
// be identical, for every specification version.
func TestSamplesRoundTrip(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "samples", "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no samples: %v", err)
	}
	for version, table := range tables {
		for _, path := range paths {
			t.Run(version+"/"+filepath.Base(path), func(t *testing.T) {
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var s sample
				if err = json.Unmarshal(raw, &s); err != nil {
					t.Fatal(err)
				}
				m, ok := table.Lookup(s.Method)
				if !ok {
					t.Fatalf("method %s not in table", s.Method)
				}
				typ := m.Params
				if s.Part == "result" {
					typ = m.Result
				}
				ptr := reflect.New(typ)
				if err = json.Unmarshal(s.Value, ptr.Interface()); err != nil {
					t.Fatalf("decode into %v: %v", typ, err)
				}
				out, err := json.Marshal(ptr.Elem().Interface(), json.Deterministic(true))
				if err != nil {
					t.Fatalf("encode %v: %v", typ, err)
				}
				want, got := canonical(t, s.Value), canonical(t, out)
				if !bytes.Equal(want, got) {
					t.Errorf("round trip through %v changed the message\nwant %s\ngot  %s", typ, want, got)
				}
			})
		}
	}
}
