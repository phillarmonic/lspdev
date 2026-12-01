package release

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/phillarmonic/lspdev/internal/version"
)

// SmokeHost unpacks the host triple archive and runs the binary it contains:
// version identity, then the rule list. A cross-compiled archive is never
// executed on the pack host, so this is the only check that the stamping
// and the binary actually work.
func SmokeHost(opt Options) error {
	name := ArchiveName(opt.Version, runtime.GOOS, runtime.GOARCH)
	archive := filepath.Join(opt.OutDir, name)
	member := executableNameFor(runtime.GOOS)
	dir := filepath.Join(opt.OutDir, "smoke")
	_ = os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	var extractErr error
	if runtime.GOOS == "windows" {
		extractErr = unzipFile(archive, dir, member)
	} else {
		extractErr = untarFile(archive, dir, member)
	}
	if extractErr != nil {
		return extractErr
	}
	bin := filepath.Join(dir, member)
	if err := smokeVersion(bin, opt); err != nil {
		return err
	}
	return smokeRules(bin)
}

func smokeVersion(bin string, opt Options) error {
	out, err := exec.Command(bin, "--format", "json", "version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("release: version smoke: %w\n%s", err, out)
	}
	got := string(out)
	for _, want := range []string{
		`"build_time_policy":"` + opt.Policy + `"`,
		`"commit":"` + opt.Commit + `"`,
		`"snapshot_schema":` + strconv.Itoa(version.SnapshotSchemaVersion),
	} {
		if !strings.Contains(got, want) {
			return fmt.Errorf("release: version smoke missing %s: %s", want, got)
		}
	}
	return nil
}

func smokeRules(bin string) error {
	out, err := exec.Command(bin, "--format", "json", "rules", "--spec", "all").CombinedOutput()
	if err != nil {
		return fmt.Errorf("release: rules smoke: %w\n%s", err, out)
	}
	got := string(out)
	if !strings.Contains(got, `"ok":true`) || !strings.Contains(got, `"LSP-BASE-001"`) {
		return fmt.Errorf("release: rules smoke returned no rule list: %s", got)
	}
	return nil
}

func unzipFile(archive, dir, want string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	for _, f := range r.File {
		if f.Name != want {
			continue
		}
		return extractZipMember(f, filepath.Join(dir, want))
	}
	return fmt.Errorf("release: %s not in zip", want)
}

func extractZipMember(f *zip.File, dest string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o750) //nolint:gosec // G304: smoke dir we created
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	return copyLimited(out, rc)
}

func untarFile(archive, dir, want string) error {
	f, err := os.Open(archive) //nolint:gosec // G304: dist archive
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gr.Close() }()
	tr := tar.NewReader(gr)
	for {
		hdr, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return nextErr
		}
		if hdr.Name != want {
			continue
		}
		out, openErr := os.OpenFile(filepath.Join(dir, want), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o750) //nolint:gosec // G304: smoke dir
		if openErr != nil {
			return openErr
		}
		copyErr := copyLimited(out, tr)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	return fmt.Errorf("release: %s not in archive", want)
}
