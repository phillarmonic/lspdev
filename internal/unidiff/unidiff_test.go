package unidiff_test

import (
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/unidiff"
)

func TestDiff(t *testing.T) {
	tests := map[string]struct{ a, b, want string }{
		"equal": {"x\n", "x\n", ""},
		"insert at top": {
			"let y = x + z\n", "let z = 0\nlet y = x + z\n",
			"@@ -1 +1,2 @@\n+let z = 0\n let y = x + z\n",
		},
		"change in the middle": {
			"1\n2\n3\n4\n5\n6\n7\n8\n9\n", "1\n2\n3\n4\nfive\n6\n7\n8\n9\n",
			"@@ -2,7 +2,7 @@\n 2\n 3\n 4\n-5\n+five\n 6\n 7\n 8\n",
		},
		"two hunks": {
			"a\n1\n2\n3\n4\n5\n6\n7\n8\nb\n", "A\n1\n2\n3\n4\n5\n6\n7\n8\nB\n",
			"@@ -1,4 +1,4 @@\n-a\n+A\n 1\n 2\n 3\n@@ -7,4 +7,4 @@\n 6\n 7\n 8\n-b\n+B\n",
		},
		"no final newline": {
			"a\nb", "a\nc",
			"@@ -1,2 +1,2 @@\n a\n-b\n\\ No newline at end of file\n+c\n\\ No newline at end of file\n",
		},
		"from empty": {"", "new\n", "@@ -0,0 +1 @@\n+new\n"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := unidiff.Diff("a/f", "b/f", tt.a, tt.b)
			want := tt.want
			if want != "" {
				want = "--- a/f\n+++ b/f\n" + want
			}
			if got != want {
				t.Fatalf("diff:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestDiffAppliesBack(t *testing.T) {
	a := strings.Repeat("same\n", 20) + "old\n" + strings.Repeat("same\n", 20)
	b := strings.Repeat("same\n", 20) + "new\nnewer\n" + strings.Repeat("same\n", 20)
	d := unidiff.Diff("a", "b", a, b)
	if strings.Count(d, "@@ ") != 1 || !strings.Contains(d, "@@ -18,7 +18,8 @@") {
		t.Fatalf("diff:\n%s", d)
	}
}
