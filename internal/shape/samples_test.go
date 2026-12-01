package shape

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"reflect"
	"testing"

	"github.com/phillarmonic/lspdev/internal/metamodel"
	"github.com/phillarmonic/lspdev/internal/metamodel/data"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

var tables = map[string]*protocol.MethodTable{lsp317.Version: lsp317.Methods, lsp318.Version: lsp318.Methods}

func validators(t *testing.T) map[string]*Validator {
	t.Helper()
	out := map[string]*Validator{}
	for _, ver := range data.Versions() {
		m, err := metamodel.Load(ver)
		if err != nil {
			t.Fatal(err)
		}
		out[ver] = New(m, Options{Strict: true})
	}
	return out
}

func canonical(t *testing.T, v []byte) []byte {
	t.Helper()
	c := jsontext.Value(bytes.Clone(v))
	if err := c.Canonicalize(); err != nil {
		t.Fatal(err)
	}
	return c
}

// roundTrip decodes value into the generated Go type and requires the same
// canonical JSON back, tying the validator to the generated packages.
func roundTrip(t *testing.T, typ reflect.Type, value jsontext.Value) {
	t.Helper()
	ptr := reflect.New(typ)
	if err := json.Unmarshal(value, ptr.Interface()); err != nil {
		t.Fatalf("generated %v rejects a valid sample: %v\n%s", typ, err, value)
	}
	out, err := json.Marshal(ptr.Elem().Interface())
	if err != nil {
		t.Fatalf("encode %v: %v", typ, err)
	}
	if !bytes.Equal(canonical(t, value), canonical(t, out)) {
		t.Fatalf("generated %v changed a valid sample\nwant %s\ngot  %s", typ, value, out)
	}
}

// TestValidSamplesForEveryMethod builds minimal and full samples, across
// several or-type and enum variants, of the params, result, partial result,
// and registration options of every method in both versions. Each must
// produce zero violations in strict mode and survive the generated types.
func TestValidSamplesForEveryMethod(t *testing.T) {
	for ver, v := range validators(t) {
		table := tables[ver]
		m := v.Model()
		check := func(method, part string, typ *metamodel.Type, goType reflect.Type) {
			if typ == nil {
				return
			}
			for _, full := range []bool{false, true} {
				for variant := range 4 {
					s := v.Sample(typ, SampleOptions{Full: full, Variant: variant})
					if vs := v.Validate(s, typ); len(vs) > 0 {
						t.Fatalf("%s %s %s (full=%v variant=%d): %v\n%s", ver, method, part, full, variant, vs, s)
					}
					if goType != nil {
						roundTrip(t, goType, s)
					}
				}
			}
		}
		for _, r := range m.Requests {
			gm, _ := table.Lookup(r.Method)
			check(r.Method, "params", r.Params, gm.Params)
			check(r.Method, "result", r.Result, gm.Result)
			check(r.Method, "partialResult", r.PartialResult, gm.PartialResult)
			check(r.Method, "registrationOptions", r.RegistrationOptions, gm.RegistrationOptions)
		}
		for _, n := range m.Notifications {
			gm, _ := table.Lookup(n.Method)
			check(n.Method, "params", n.Params, gm.Params)
			check(n.Method, "registrationOptions", n.RegistrationOptions, gm.RegistrationOptions)
		}
	}
}

func TestVersionsAreDistinct(t *testing.T) {
	vs := validators(t)
	if _, err := vs["3.17"].Params("workspace/textDocumentContent", jsontext.Value(`{"uri":"file:///a"}`)); err == nil {
		t.Error("3.17 knows a 3.18-only method")
	}
	if _, err := vs["3.18"].Params("workspace/textDocumentContent", jsontext.Value(`{"uri":"file:///a"}`)); err != nil {
		t.Error(err)
	}
	if _, err := vs["3.17"].ValidateNamed(jsontext.Value(`{}`), "TextDocumentContentParams"); err == nil {
		t.Error("3.17 knows a 3.18-only type")
	}
}
