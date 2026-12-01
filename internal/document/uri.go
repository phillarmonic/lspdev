package document

import (
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

// FileURI turns a local path into a file:// URI. A relative path is made
// absolute first. Windows drive paths become file:///C:/dir/file and UNC
// paths (\\server\share\file) become file://server/share/file; spaces and
// non-ASCII characters are percent-encoded.
func FileURI(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return slashPathToURI(filepath.ToSlash(path))
}

// URIToPath turns a file:// URI back into a local path. It accepts the
// spellings servers send for the same file: an upper- or lower-case drive
// letter, a colon written as %3A, percent-encoded spaces and non-ASCII
// characters, and on Windows a UNC host.
func URIToPath(uri string) (string, error) {
	p, err := uriToSlashPath(uri, runtime.GOOS == "windows")
	if err != nil {
		return "", err
	}
	return filepath.FromSlash(p), nil
}

// SameFileURI reports whether two file URIs name the same file once the
// differences servers introduce are removed: percent-encoding, drive-letter
// case, the scheme's case, and an explicit localhost host. The rest of the
// path is compared exactly, since only some file systems ignore case.
func SameFileURI(a, b string) bool {
	if a == b {
		return true
	}
	na, ok1 := normalizeFileURI(a)
	nb, ok2 := normalizeFileURI(b)
	return ok1 && ok2 && na == nb
}

// slashPathToURI encodes an absolute forward-slash path as a file URI.
func slashPathToURI(p string) string {
	host := ""
	if strings.HasPrefix(p, "//") { // UNC: //server/share/rest
		rest := p[2:]
		i := strings.IndexByte(rest, '/')
		if i < 0 {
			host, p = rest, "/"
		} else {
			host, p = rest[:i], rest[i:]
		}
	} else if !strings.HasPrefix(p, "/") {
		p = "/" + p // drive letter: file:///C:/...
	}
	return (&url.URL{Scheme: "file", Host: host, Path: p}).String()
}

// uriToSlashPath decodes a file URI into a forward-slash path. windows
// selects drive-letter and UNC handling, so both platforms are testable on
// either.
func uriToSlashPath(uri string, windows bool) (string, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", fmt.Errorf("parse file URI %q: %w", uri, err)
	}
	if !strings.EqualFold(u.Scheme, "file") {
		return "", fmt.Errorf("%q is not a file URI", uri)
	}
	p := u.Path
	if p == "" {
		p = "/"
	}
	host := u.Host
	if strings.EqualFold(host, "localhost") {
		host = ""
	}
	if host != "" {
		if !windows {
			return "", fmt.Errorf("file URI %q names host %q; remote hosts are only supported on Windows", uri, host)
		}
		return "//" + host + p, nil
	}
	if windows && hasDrive(p) {
		return p[1:], nil
	}
	return p, nil
}

// hasDrive reports whether p starts with /X: followed by a slash or nothing.
func hasDrive(p string) bool {
	if len(p) < 3 || p[0] != '/' || p[2] != ':' {
		return false
	}
	c := p[1] | 0x20
	return c >= 'a' && c <= 'z' && (len(p) == 3 || p[3] == '/')
}

// normalizeFileURI is the comparison key SameFileURI uses.
func normalizeFileURI(uri string) (string, bool) {
	u, err := url.Parse(uri)
	if err != nil || !strings.EqualFold(u.Scheme, "file") {
		return "", false
	}
	host := strings.ToLower(u.Host)
	if host == "localhost" {
		host = ""
	}
	p := u.Path
	if hasDrive(p) {
		p = "/" + strings.ToLower(p[1:2]) + p[2:]
	}
	return host + "\x00" + p, true
}
