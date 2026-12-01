package protocol_test

import (
	"testing"

	"github.com/phillarmonic/lspdev/internal/metamodel"
	"github.com/phillarmonic/lspdev/internal/protocol"
)

// TestEveryMessageHasTypes ties the method tables to the metaModels: every
// request has a params and a result type, every notification a params type,
// and the tables hold nothing the metaModel lacks.
func TestEveryMessageHasTypes(t *testing.T) {
	for version, table := range tables {
		m, err := metamodel.Load(version)
		if err != nil {
			t.Fatal(err)
		}
		check := func(method string, kind protocol.MessageKind) {
			got, ok := table.Lookup(method)
			switch {
			case !ok:
				t.Errorf("%s: %s missing from the table", version, method)
			case got.Kind != kind:
				t.Errorf("%s: %s is a %s, want %s", version, method, got.Kind, kind)
			case got.Params == nil:
				t.Errorf("%s: %s has no params type", version, method)
			case kind == protocol.Request && got.Result == nil:
				t.Errorf("%s: %s has no result type", version, method)
			case kind == protocol.Notification && got.Result != nil:
				t.Errorf("%s: notification %s has a result type", version, method)
			}
		}
		for _, r := range m.Requests {
			check(r.Method, protocol.Request)
		}
		for _, n := range m.Notifications {
			check(n.Method, protocol.Notification)
		}
		if want, got := len(m.Requests)+len(m.Notifications), len(table.All()); got != want {
			t.Errorf("%s: table has %d methods, metaModel %d", version, got, want)
		}
	}
}

func TestVersionSpecificMethods(t *testing.T) {
	// workspace/textDocumentContent is new in 3.18 and must not leak into
	// the 3.17 table.
	if _, ok := tables["3.17"].Lookup("workspace/textDocumentContent"); ok {
		t.Error("3.17 table has a 3.18-only method")
	}
	if _, ok := tables["3.18"].Lookup("workspace/textDocumentContent"); !ok {
		t.Error("3.18 table lacks workspace/textDocumentContent")
	}
}
