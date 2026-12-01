package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/config"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

const sample = `# lspdev profiles
version = 1
default_profile = "gopls"

[profiles.gopls]
command = ["gopls", "serve"]   # argv, no shell
cwd = "."
root = "testdata/project"
client_profile = "neovim"
spec = "3.18"
timeout = "45s"
settings = '{"gopls":{"staticcheck":true}}'

[profiles.gopls.env]
GOFLAGS = "-mod=mod"

[profiles.remote]
transport = "tcp"
address = "127.0.0.1:9257"
`

func TestParseSample(t *testing.T) {
	f, err := config.Parse("/w/lspdev.toml", sample)
	if err != nil {
		t.Fatal(err)
	}
	if err = checkValid(f); err != nil {
		t.Fatal(err)
	}
	p, err := f.Profile("")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.Command, " ") != "gopls serve" || p.Client != "neovim" || p.Spec != "3.18" ||
		p.Settings != `{"gopls":{"staticcheck":true}}` || p.Env["GOFLAGS"] != "-mod=mod" {
		t.Fatalf("profile = %+v", p)
	}
	p = f.Resolve(p)
	if p.Cwd != filepath.FromSlash("/w") || p.Root != filepath.FromSlash("/w/testdata/project") {
		t.Fatalf("resolved = %+v", p)
	}
	r, err := f.Profile("remote")
	if err != nil || r.Transport != "tcp" || r.Address != "127.0.0.1:9257" {
		t.Fatalf("remote = %+v, %v", r, err)
	}
}

func checkValid(f *config.File) error {
	dir, _ := os.MkdirTemp("", "lspdev-config")
	defer func() { _ = os.RemoveAll(dir) }()
	p := filepath.Join(dir, "lspdev.toml")
	_ = os.WriteFile(p, []byte(sample), 0o600)
	_, err := config.Load(p)
	return err
}

func TestErrorsNameTheLine(t *testing.T) {
	tests := map[string]string{
		"version = \"1\"":                    ":1: version must be an integer, not a string",
		"[servers.x]":                        ":1: tables are [profiles.NAME]",
		"[profiles.x]\ncommand = \"gopls\"":  ":2: command must be an argv array",
		"[profiles.x]\nflavour = \"mint\"":   `:2: unknown profile key "flavour"`,
		"[profiles.x.headers]":               `:1: unknown profile table "headers"`,
		"[profiles.x]\ncommand = [\"a\"":     ":2: expected , or ] in array",
		"[profiles.x]\nsettings = 'unclosed": ":2: unterminated literal string",
		"[profiles.x]\ncwd = \"a\" trailing": ":2: unexpected text after value",
	}
	for src, want := range tests {
		_, err := config.Parse("lspdev.toml", src)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", src, err, want)
		}
		if errclass.ExitCode(err) != errclass.ExitUsage {
			t.Errorf("%q: exit class %d", src, errclass.ExitCode(err))
		}
	}
}

func TestValidation(t *testing.T) {
	tests := map[string]string{
		"[profiles.x]\ntransport = \"stdio\"":                         "command is required",
		"[profiles.x]\ntransport = \"tcp\"":                           "needs address",
		"[profiles.x]\ntransport = \"pipe\"\ncommand = [\"a\"]":       "unknown transport",
		"[profiles.x]\ncommand = [\"a\"]\nspec = \"3.16\"":            "spec \"3.16\" is not supported",
		"[profiles.x]\ncommand = [\"a\"]\nclient_profile = \"emacs\"": "unknown client_profile",
		"[profiles.x]\ncommand = [\"a\"]\ntimeout = \"soon\"":         "not a duration",
		"[profiles.x]\ncommand = [\"a\"]\nsettings = '{'":             "settings is not valid JSON",
		"default_profile = \"y\"\n[profiles.x]\ncommand = [\"a\"]":    "names no profile",
		"version = 2": "version 2 is not supported",
	}
	dir := t.TempDir()
	for src, want := range tests {
		p := filepath.Join(dir, "lspdev.toml")
		if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := config.Load(p)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", src, err, want)
		}
	}
}

func TestProfileChoice(t *testing.T) {
	f, err := config.Parse("c.toml", "[profiles.a]\ncommand = [\"a\"]\n[profiles.b]\ncommand = [\"b\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Profile(""); err == nil || !strings.Contains(err.Error(), "no default_profile") {
		t.Fatalf("ambiguous default: %v", err)
	}
	if p, err := f.Profile("b"); err != nil || p.Command[0] != "b" {
		t.Fatalf("b = %+v, %v", p, err)
	}
	one, _ := config.Parse("c.toml", "[profiles.only]\ncommand = [\"x\"]\n")
	if p, err := one.Profile(""); err != nil || p.Name != "only" {
		t.Fatalf("single profile = %+v, %v", p, err)
	}
}

func TestFindWalksUp(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(deep, 0o750); err != nil {
		t.Fatal(err)
	}
	if got := config.Find(deep); got != "" && !strings.HasPrefix(got, root) {
		// A stray lspdev.toml above the temp dir is not ours to judge.
		t.Logf("found %s outside the test tree", got)
	}
	want := filepath.Join(root, ".lspdev.toml")
	if err := os.WriteFile(want, []byte("version = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := config.Find(deep); got != want {
		t.Fatalf("Find = %q, want %q", got, want)
	}
}

func TestJSONFromFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.json")
	if err := os.WriteFile(p, []byte(`{"a":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if v, err := config.JSON("", p); err != nil || string(v) != `{"a":1}` {
		t.Fatalf("%s, %v", v, err)
	}
	if v, err := config.JSON("", ""); err != nil || v != nil {
		t.Fatalf("empty = %s, %v", v, err)
	}
}

func TestBudgetsTable(t *testing.T) {
	f, err := config.Parse("lspdev.toml", `
[profiles.lab]
command = ["lablsp"]

[profiles.lab.budgets]
startup = "1s"
"textDocument/hover" = "100ms"
peak_rss = "256MiB"
`)
	if err != nil {
		t.Fatal(err)
	}
	b := f.Profiles["lab"].Budgets
	if len(b) != 3 || b["textDocument/hover"] != "100ms" || b["startup"] != "1s" || b["peak_rss"] != "256MiB" {
		t.Fatalf("budgets %v", b)
	}
	if _, err = config.Parse("lspdev.toml", "[profiles.lab.budgets]\nstartup = 5\n"); err == nil {
		t.Fatal("a number budget parsed")
	}
	if _, err = config.Parse("lspdev.toml", "[profiles.lab.limits]\n"); err == nil || !strings.Contains(err.Error(), "budgets") {
		t.Fatalf("unknown sub-table: %v", err)
	}
}
