package clientprofile

import (
	"bytes"
	"encoding/json/jsontext"
	"os"
	"slices"
	"testing"

	"github.com/phillarmonic/lspdev/internal/metamodel"
	"github.com/phillarmonic/lspdev/internal/metamodel/data"
	"github.com/phillarmonic/lspdev/internal/shape"
)

// TestProfilesValidate checks every profile, trimmed to every spec
// version, against that version's ClientCapabilities in strict mode.
func TestProfilesValidate(t *testing.T) {
	for _, spec := range data.Versions() {
		m, err := metamodel.Load(spec)
		if err != nil {
			t.Fatal(err)
		}
		v := shape.New(m, shape.Options{Strict: true})
		for _, name := range Names() {
			t.Run(name+"@"+spec, func(t *testing.T) {
				p, err := Get(name)
				if err != nil {
					t.Fatal(err)
				}
				tr, err := p.For(spec)
				if err != nil {
					t.Fatal(err)
				}
				vs, err := v.ValidateNamed(tr.Capabilities, clientCapabilities)
				if err != nil {
					t.Fatal(err)
				}
				for _, x := range vs {
					t.Errorf("%s", x)
				}
				if len(tr.Dropped) > 0 {
					t.Logf("dropped for %s: %v", spec, tr.Dropped)
				}
			})
		}
	}
}

// TestProfilesNameTheirSource checks that each profile file says which
// client and release it came from and how.
func TestProfilesNameTheirSource(t *testing.T) {
	for _, name := range Names() {
		p, err := Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if p.Client == "" || p.Release == "" || p.Source == "" || p.Method == "" {
			t.Errorf("%s: client %q, release %q, source %q, method %q: all are required", name, p.Client, p.Release, p.Source, p.Method)
		}
		if name != Maximal && p.Captured == "" {
			t.Errorf("%s: no capture date", name)
		}
	}
}

// TestCapturedProfilesFitTheirSpec guards the transcriptions: a captured
// profile may only lose properties when trimmed to 3.17, never to 3.18.
func TestCapturedProfilesFitTheirSpec(t *testing.T) {
	for _, name := range Names() {
		p, err := Get(name)
		if err != nil {
			t.Fatal(err)
		}
		tr, err := p.For(data.V318)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.Dropped) > 0 {
			t.Errorf("%s: LSP 3.18 does not define %v", name, tr.Dropped)
		}
	}
}

func TestMaximalUpToDate(t *testing.T) {
	want, err := MaximalFile()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("profiles/maximal.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("profiles/maximal.json is stale; run go generate ./internal/clientprofile")
	}
}

// TestMaximalTrimsToEachSpec checks that trimming the generated 3.18
// profile keeps exactly the capabilities generating from the older
// metaModel would enable. Member order and open enumerations may differ.
func TestMaximalTrimsToEachSpec(t *testing.T) {
	p, err := Get(Maximal)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range data.Versions() {
		want, err := MaximalCapabilities(spec)
		if err != nil {
			t.Fatal(err)
		}
		tr, err := p.For(spec)
		if err != nil {
			t.Fatal(err)
		}
		got, wantPaths := objectPaths(t, tr.Capabilities), objectPaths(t, want)
		if !slices.Equal(got, wantPaths) {
			t.Errorf("LSP %s: trimmed maximal has paths\n%v\ngenerated has\n%v", spec, got, wantPaths)
		}
	}
}

// objectPaths lists the JSON Pointers of every object member in v, sorted.
func objectPaths(t *testing.T, v jsontext.Value) []string {
	t.Helper()
	var out []string
	var walk func(v jsontext.Value, path string)
	walk = func(v jsontext.Value, path string) {
		if v.Kind() != '{' {
			return
		}
		ms, err := members(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range ms {
			p := pointer(path, m.name)
			out = append(out, p)
			walk(m.value, p)
		}
	}
	walk(v, "")
	slices.Sort(out)
	return out
}

func TestMinimalIsEmpty(t *testing.T) {
	p, err := Get(Minimal)
	if err != nil {
		t.Fatal(err)
	}
	if string(p.Capabilities) != "{}" {
		t.Fatalf("minimal capabilities = %s", p.Capabilities)
	}
}

func TestGetUnknown(t *testing.T) {
	if _, err := Get("emacs"); err == nil {
		t.Fatal("no error for an unknown profile")
	}
}
