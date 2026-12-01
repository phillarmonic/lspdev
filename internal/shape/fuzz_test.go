package shape

import (
	"encoding/json/jsontext"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/metamodel"
)

// FuzzValidate checks arbitrary input against several rich types. It must
// never panic, and every violation must carry a JSON Pointer path, a kind,
// and a message.
func FuzzValidate(f *testing.F) {
	f.Add([]byte(`{"contents":{"kind":"markdown","value":"x"}}`))
	f.Add([]byte(`{"documentChanges":[{"kind":"create","uri":"file:///a"}]}`))
	f.Add([]byte(`{"line":1,"character":-1}`))
	f.Add([]byte(`[1,"x",null,{}]`))
	m, err := metamodel.Load("3.18")
	if err != nil {
		f.Fatal(err)
	}
	v := New(m, Options{})
	types := []string{"Hover", "WorkspaceEdit", "InitializeParams", "Diagnostic", "CompletionList", "ServerCapabilities"}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, name := range types {
			vs := v.Validate(jsontext.Value(data), &metamodel.Type{Kind: metamodel.KindReference, Name: name})
			for _, x := range vs {
				if x.Path != "" && !strings.HasPrefix(x.Path, "/") || x.Kind == "" || x.Message == "" {
					t.Fatalf("%s: malformed violation %+v", name, x)
				}
			}
		}
	})
}
