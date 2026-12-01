package fixture

import (
	"testing"

	"github.com/phillarmonic/lspdev/internal/document"
)

// FuzzParse feeds arbitrary annotated text to Parse. It must never panic,
// a successful parse never grows the text, and every name resolves in
// every encoding.
func FuzzParse(f *testing.F) {
	for _, s := range []string{"a{|p}b", "{[r}x{r]}", "{{|x}", "{|}", "🎉{[a}\r\n{a]}", "{[a}{[b}{a]}{b]}"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		fx, err := Parse(src, Options{})
		if err != nil {
			return
		}
		if len(fx.Text()) > len(src) {
			t.Fatalf("clean text grew: %q → %q", src, fx.Text())
		}
		for _, name := range fx.Names() {
			for _, enc := range []document.Encoding{document.UTF8, document.UTF16, document.UTF32} {
				if _, err := fx.Range(name, enc); err != nil {
					t.Fatalf("%q: %s in %s: %v", src, name, enc, err)
				}
			}
		}
	})
}
