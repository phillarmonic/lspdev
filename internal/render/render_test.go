package render

import (
	"bytes"
	"errors"
	"testing"

	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/version"
)

func TestFailureJSON(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{errclass.Budget{Err: errors.New("p95 120ms > 100ms")}, `{"ok":false,"command":"bench","error":"p95 120ms > 100ms","class":"budget","exit_code":50}`},
		{errclass.Usage{Msg: "bad"}, `{"ok":false,"command":"bench","error":"bad","class":"usage","exit_code":2}`},
		{errors.New("boom"), `{"ok":false,"command":"bench","error":"boom","class":"internal","exit_code":70}`},
		{nil, `{"ok":false,"command":"bench","error":"unknown error","class":"internal","exit_code":70}`},
	}
	for _, c := range cases {
		var b bytes.Buffer
		if err := FailureJSON(&b, "bench", c.err); err != nil {
			t.Fatal(err)
		}
		if got := b.String(); got != c.want+"\n" {
			t.Errorf("got  %s\nwant %s", got, c.want)
		}
	}
}

func TestSuccessJSONIsByteStable(t *testing.T) {
	result := map[string]any{"zeta": 1, "alpha": []string{"b", "a"}, "mid": map[string]int{"y": 2, "x": 1}}
	var first []byte
	for i := range 50 {
		var b bytes.Buffer
		if err := SuccessJSON(&b, "check", result); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = b.Bytes()
			continue
		}
		if !bytes.Equal(first, b.Bytes()) {
			t.Fatalf("run %d differs:\n%s\n%s", i, first, b.Bytes())
		}
	}
	want := `{"ok":true,"command":"check","result":{"alpha":["b","a"],"mid":{"x":1,"y":2},"zeta":1}}` + "\n"
	if string(first) != want {
		t.Fatalf("got %s", first)
	}
}

func TestVersionWriters(t *testing.T) {
	info := version.Info{Version: "1.0.0", Commit: "c", BuildTime: "t", BuildTimePolicy: "unknown", GOOS: "linux", GOARCH: "amd64", SnapshotSchema: 1}
	var j, h bytes.Buffer
	if err := VersionJSON(&j, info); err != nil {
		t.Fatal(err)
	}
	if err := VersionHuman(&h, info); err != nil {
		t.Fatal(err)
	}
	wantJ := `{"ok":true,"command":"version","result":{"version":"1.0.0","commit":"c","build_time":"t","build_time_policy":"unknown","goos":"linux","goarch":"amd64","snapshot_schema":1}}` + "\n"
	if j.String() != wantJ {
		t.Errorf("json %s", j.String())
	}
	if h.String() != "1.0.0\ncommit c\nbuild_time t\nbuild_time_policy unknown\nsnapshot_schema 1\n" {
		t.Errorf("human %q", h.String())
	}
}

func TestDiagnostic(t *testing.T) {
	var b bytes.Buffer
	_ = Diagnostic(&b, errors.New("x"))
	if b.String() != "lspdev: x\n" {
		t.Fatal(b.String())
	}
}
