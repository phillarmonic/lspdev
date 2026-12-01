package release

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	modulePath     = "github.com/phillarmonic/lspdev"
	binaryName     = "lspdev"
	maxMemberBytes = 64 << 20
)

// Target is one GOOS/GOARCH pair for a release archive.
type Target struct {
	GOOS   string
	GOARCH string
}

// DefaultTargets are the supported release triples.
func DefaultTargets() []Target {
	return []Target{
		{GOOS: "linux", GOARCH: "amd64"},
		{GOOS: "linux", GOARCH: "arm64"},
		{GOOS: "darwin", GOARCH: "amd64"},
		{GOOS: "darwin", GOARCH: "arm64"},
		{GOOS: "windows", GOARCH: "amd64"},
		{GOOS: "windows", GOARCH: "arm64"},
	}
}

// Options control pack output.
type Options struct {
	Root      string
	OutDir    string
	Version   string
	Commit    string
	BuildTime string
	Policy    string
	Epoch     int64
	Smoke     bool
}

// ArchiveName is lspdev_<version>_<os>_<arch>.tar.gz, or .zip on Windows.
func ArchiveName(ver, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return binaryName + "_" + sanitize(ver) + "_" + goos + "_" + goarch + ext
}

func sanitize(ver string) string {
	ver = strings.TrimPrefix(ver, "v")
	ver = strings.ReplaceAll(ver, "/", "-")
	if ver == "" {
		return "0.0.0-dev"
	}
	return ver
}

// executableNameFor is the on-disk binary name inside an archive for goos.
func executableNameFor(goos string) string {
	if goos == "windows" {
		return binaryName + ".exe"
	}
	return binaryName
}

func ldflags(opt Options) string {
	return strings.Join([]string{
		"-s",
		"-w",
		"-X", modulePath + "/internal/version.Version=" + opt.Version,
		"-X", modulePath + "/internal/version.Commit=" + opt.Commit,
		"-X", modulePath + "/internal/version.BuildTime=" + opt.BuildTime,
		"-X", modulePath + "/internal/version.BuildTimePolicy=" + opt.Policy,
	}, " ")
}

// Pack cross-compiles every target and writes the archives plus SHA256SUMS
// into OutDir. With Smoke set it also unpacks the host archive and runs it.
func Pack(opt Options) error {
	if opt.Root == "" || opt.OutDir == "" {
		return errors.New("release: root and out dir are required")
	}
	if err := os.MkdirAll(opt.OutDir, 0o750); err != nil {
		return err
	}
	if err := cleanOutput(opt.OutDir); err != nil {
		return err
	}
	modTime := time.Unix(opt.Epoch, 0).UTC()
	var sums []string
	for _, t := range DefaultTargets() {
		name, sum, err := packTarget(opt, t, modTime)
		if err != nil {
			return err
		}
		sums = append(sums, sum+"  "+name)
	}
	sort.Strings(sums)
	body := strings.Join(sums, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(opt.OutDir, "SHA256SUMS"), []byte(body), 0o600); err != nil {
		return err
	}
	if !opt.Smoke {
		return nil
	}
	return SmokeHost(opt)
}

// cleanOutput removes archives and sums from an earlier run, so a release
// upload can never publish a file this run did not build.
func cleanOutput(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if name == "SHA256SUMS" || strings.HasPrefix(name, binaryName+"_") || strings.HasPrefix(name, binaryName+".") {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				return err
			}
		}
	}
	return nil
}

// packTarget builds one triple, writes its archive, and returns the archive
// name with its SHA256.
func packTarget(opt Options, t Target, modTime time.Time) (string, string, error) {
	name := ArchiveName(opt.Version, t.GOOS, t.GOARCH)
	member := executableNameFor(t.GOOS)
	staging := filepath.Join(opt.OutDir, member+"."+t.GOOS+"-"+t.GOARCH)
	defer func() { _ = os.Remove(staging) }()
	if err := buildTarget(opt, t, staging); err != nil {
		return "", "", err
	}
	archive := filepath.Join(opt.OutDir, name)
	var err error
	if t.GOOS == "windows" {
		err = writeZip(archive, member, staging, modTime)
	} else {
		err = writeTarGz(archive, member, staging, modTime)
	}
	if err != nil {
		return "", "", err
	}
	sum, err := fileSHA256(archive)
	if err != nil {
		return "", "", err
	}
	return name, sum, nil
}

func buildTarget(opt Options, t Target, staging string) error {
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags", ldflags(opt), "-o", staging, "./cmd/lspdev") //nolint:gosec // G204: go build of this module with stamped ldflags
	cmd.Dir = opt.Root
	cmd.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		"GOOS="+t.GOOS,
		"GOARCH="+t.GOARCH,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("release: build %s/%s: %w\n%s", t.GOOS, t.GOARCH, err, out)
	}
	return nil
}

func writeTarGz(archive, name, src string, modTime time.Time) error {
	f, err := os.Create(archive) //nolint:gosec // G304: path is dist output we control
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gw := gzip.NewWriter(f)
	gw.ModTime = modTime
	tw := tar.NewWriter(gw)
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	hdr, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	hdr.Name = name
	hdr.Uid = 0
	hdr.Gid = 0
	hdr.Uname = ""
	hdr.Gname = ""
	hdr.ModTime = modTime
	hdr.AccessTime = time.Time{}
	hdr.ChangeTime = time.Time{}
	hdr.Mode = 0o755
	if headerErr := tw.WriteHeader(hdr); headerErr != nil {
		return headerErr
	}
	in, err := os.Open(src) //nolint:gosec // G304: staging binary we just built
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if copyErr := copyLimited(tw, in); copyErr != nil {
		return copyErr
	}
	if closeErr := tw.Close(); closeErr != nil {
		return closeErr
	}
	return gw.Close()
}

func writeZip(archive, name, src string, modTime time.Time) error {
	f, err := os.Create(archive) //nolint:gosec // G304: path is dist output we control
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	zw := zip.NewWriter(f)
	hdr := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modTime}
	hdr.SetMode(0o755)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	in, err := os.Open(src) //nolint:gosec // G304: staging binary we just built
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if copyErr := copyLimited(w, in); copyErr != nil {
		return copyErr
	}
	return zw.Close()
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // G304: dist archive we wrote
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if copyErr := copyLimited(h, f); copyErr != nil {
		return "", copyErr
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyLimited(dst io.Writer, src io.Reader) error {
	n, err := io.CopyN(dst, src, maxMemberBytes+1)
	if n > maxMemberBytes {
		return errors.New("release: member exceeds 64MiB bound")
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}
