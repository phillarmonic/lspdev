package clientprofile

import (
	"slices"
	"testing"
)

func TestMatrix(t *testing.T) {
	tests := []struct {
		name     string
		profiles []string
		specs    []string
		want     []string
	}{
		{name: "defaults", want: []string{"vscode@3.17"}},
		{name: "explicit", profiles: []string{"helix", "zed"}, specs: []string{"3.18"}, want: []string{"helix@3.18", "zed@3.18"}},
		{
			name: "profile-major", profiles: []string{"neovim", "vscode"}, specs: []string{"3.17", "3.18"},
			want: []string{"neovim@3.17", "neovim@3.18", "vscode@3.17", "vscode@3.18"},
		},
		{name: "all specs", profiles: []string{"minimal"}, specs: []string{"all"}, want: []string{"minimal@3.17", "minimal@3.18"}},
		{
			name: "duplicates collapse", profiles: []string{"zed", "all", "zed"}, specs: []string{"3.17"},
			want: []string{"zed@3.17", "minimal@3.17", "maximal@3.17", "vscode@3.17", "neovim@3.17", "lsp4ij@3.17", "helix@3.17"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cells, err := Matrix(tt.profiles, tt.specs)
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, len(cells))
			for i, c := range cells {
				got[i] = c.String()
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatrixRejectsUnknown(t *testing.T) {
	if _, err := Matrix([]string{"emacs"}, nil); err == nil {
		t.Error("no error for an unknown profile")
	}
	if _, err := Matrix(nil, []string{"3.19"}); err == nil {
		t.Error("no error for an unsupported spec version")
	}
}
