package document

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestSlashPathToURI(t *testing.T) {
	cases := []struct{ path, want string }{
		{"/home/u/main.go", "file:///home/u/main.go"},
		{"/home/u/my dir/a b.go", "file:///home/u/my%20dir/a%20b.go"},
		{"/home/u/café/日本.go", "file:///home/u/caf%C3%A9/%E6%97%A5%E6%9C%AC.go"},
		{"C:/Users/u/main.go", "file:///C:/Users/u/main.go"},
		{"c:/Program Files/x.go", "file:///c:/Program%20Files/x.go"},
		{"//server/share/dir/x.go", "file://server/share/dir/x.go"},
		{"//server", "file://server/"},
	}
	for _, c := range cases {
		if got := slashPathToURI(c.path); got != c.want {
			t.Errorf("slashPathToURI(%q) = %q, want %q", c.path, got, c.want)
		}
	}
}

func TestURIToSlashPath(t *testing.T) {
	cases := []struct {
		uri     string
		want    string
		windows bool
	}{
		{"file:///home/u/main.go", "/home/u/main.go", false},
		{"file:///home/u/my%20dir/a%20b.go", "/home/u/my dir/a b.go", false},
		{"file:///home/u/caf%C3%A9/%E6%97%A5%E6%9C%AC.go", "/home/u/café/日本.go", false},
		{"file://localhost/etc/x", "/etc/x", false},
		{"FILE:///etc/x", "/etc/x", false},
		{"file:///C:/Users/u/main.go", "C:/Users/u/main.go", true},
		{"file:///c%3A/Users/u/main.go", "c:/Users/u/main.go", true},
		{"file:///d:", "d:", true},
		{"file:///C:/Program%20Files/caf%C3%A9.go", "C:/Program Files/café.go", true},
		{"file://server/share/dir/x.go", "//server/share/dir/x.go", true},
		{"file:///C:/x", "/C:/x", false},
		{"file:///Cx/y", "/Cx/y", true},
	}
	for _, c := range cases {
		got, err := uriToSlashPath(c.uri, c.windows)
		if err != nil || got != c.want {
			t.Errorf("uriToSlashPath(%q, %v) = %q, %v; want %q", c.uri, c.windows, got, err, c.want)
		}
	}
}

func TestURIToSlashPathErrors(t *testing.T) {
	for _, c := range []struct {
		uri     string
		windows bool
	}{
		{"https://example.com/x", false},
		{"untitled:Untitled-1", true},
		{"file://server/share/x", false},
		{"file://%zz/x", false},
	} {
		if p, err := uriToSlashPath(c.uri, c.windows); err == nil {
			t.Errorf("uriToSlashPath(%q, %v) = %q, want an error", c.uri, c.windows, p)
		}
	}
}

func TestSlashRoundTrip(t *testing.T) {
	for _, c := range []struct {
		path    string
		windows bool
	}{
		{"/srv/a b/ü.go", false},
		{"/tmp/100%/x#y?.go", false},
		{"C:/Users/Zoë/proj/main.go", true},
		{"//nas/share/space dir/文件.go", true},
	} {
		uri := slashPathToURI(c.path)
		back, err := uriToSlashPath(uri, c.windows)
		if err != nil || back != c.path {
			t.Errorf("round trip %q -> %q -> %q, %v", c.path, uri, back, err)
		}
	}
}

func TestFileURIRoundTripsOnThisPlatform(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"plain.go", "with space.go", "naïve 日本.go", "pct%41.go"} {
		p := filepath.Join(dir, "sub dir", name)
		uri := FileURI(p)
		back, err := URIToPath(uri)
		if err != nil || back != p {
			t.Errorf("URIToPath(FileURI(%q)) = %q, %v (uri %q)", p, back, err, uri)
		}
		if !SameFileURI(uri, FileURI(p)) {
			t.Errorf("SameFileURI(%q, itself) = false", uri)
		}
	}
	if runtime.GOOS == "windows" {
		p := `C:\Users\u\main.go`
		if got := FileURI(p); got != "file:///C:/Users/u/main.go" {
			t.Errorf("FileURI(%q) = %q", p, got)
		}
		if got, _ := URIToPath("file:///c%3A/Users/u/main.go"); got != `c:\Users\u\main.go` {
			t.Errorf("URIToPath(c%%3A) = %q", got)
		}
		unc := `\\server\share\x.go`
		if got := FileURI(unc); got != "file://server/share/x.go" {
			t.Errorf("FileURI(%q) = %q", unc, got)
		}
		if got, _ := URIToPath("file://server/share/x.go"); got != unc {
			t.Errorf("URIToPath(UNC) = %q", got)
		}
	}
}

func TestSameFileURI(t *testing.T) {
	same := [][2]string{
		{"file:///C:/x/a.go", "file:///c:/x/a.go"},
		{"file:///C:/x/a.go", "file:///c%3A/x/a.go"},
		{"file:///home/a%20b.go", "file:///home/a b.go"},
		{"file:///home/caf%C3%A9.go", "file:///home/café.go"},
		{"file://localhost/etc/x", "file:///etc/x"},
		{"FILE:///etc/x", "file:///etc/x"},
		{"file://Server/share/x", "file://server/share/x"},
	}
	for _, p := range same {
		if !SameFileURI(p[0], p[1]) {
			t.Errorf("SameFileURI(%q, %q) = false, want true", p[0], p[1])
		}
	}
	differ := [][2]string{
		{"file:///home/A.go", "file:///home/a.go"},
		{"file:///C:/x/a.go", "file:///D:/x/a.go"},
		{"file://a/share/x", "file://b/share/x"},
		{"file:///x", "untitled:x"},
		{"untitled:x", "untitled:y"},
	}
	for _, p := range differ {
		if SameFileURI(p[0], p[1]) {
			t.Errorf("SameFileURI(%q, %q) = true, want false", p[0], p[1])
		}
	}
}
