package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/record2scenario"
	"github.com/phillarmonic/lspdev/internal/trace"
)

func init() {
	Register(Command{
		Name:    "record",
		Summary: "Work with recordings: convert one into a scenario suite",
		Run:     runRecord,
	})
}

func runRecord(env *Env) error {
	if len(env.Args) == 0 || env.Args[0] == "-h" || env.Args[0] == "--help" || env.Args[0] == "help" {
		_, _ = fmt.Fprint(env.Stdout, "Usage:\n  lspdev record convert [flags] RECORDING [-- server argv...]\n")
		return nil
	}
	if env.Args[0] != "convert" {
		return errclass.Usage{Msg: fmt.Sprintf("unknown record subcommand %q; the only one is convert", env.Args[0])}
	}
	return recordConvert(env, env.Args[1:])
}

// convertResult is the JSON result of record convert.
type convertResult struct {
	Suite    string   `json:"suite"`
	Fixtures []string `json:"fixtures"`
	Skipped  []string `json:"skipped"`
	Steps    int      `json:"steps"`
}

func recordConvert(env *Env, args []string) error {
	fs := flag.NewFlagSet("record convert", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	out := fs.String("out", "", "directory to write the suite and its workspace into (required)")
	name := fs.String("name", "", "the suite's name; default: the recording's run id")
	profile := fs.String("profile", "", "target the suite at this server profile from lspdev.toml")
	tcp := fs.String("tcp", "", "target the suite at a server listening on host:port")
	spec := fs.String("spec", "", "LSP version the suite runs as; default: the recording's, then 3.17")
	clientProfile := fs.String("client", "", "client profile the suite runs as; default: the recording's, then vscode")
	pos, argv, err := parseArgs(fs, args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "record convert [flags] RECORDING [-- server argv...]")
	}
	if err != nil {
		return err
	}
	switch {
	case len(pos) != 1:
		return errclass.Usage{Msg: "record convert takes one recording file"}
	case *out == "":
		return errclass.Usage{Msg: "--out is required"}
	case countSet(*profile != "", *tcp != "", len(argv) > 0) > 1:
		return errclass.Usage{Msg: "give one target: --profile, --tcp, or a command after --"}
	}
	rec, err := readRecording(pos[0])
	if err != nil {
		return err
	}
	res, err := record2scenario.Convert(rec, record2scenario.Options{
		Name: *name, Profile: *profile, TCP: *tcp, Command: argv, Spec: *spec, Client: *clientProfile,
	})
	if err != nil {
		return errclass.Usage{Err: err, Msg: "convert " + pos[0]}
	}
	if err = res.Write(*out); errors.Is(err, record2scenario.ErrExists) {
		return errclass.Usage{Err: err, Msg: "will not replace a suite"}
	} else if err != nil {
		return errclass.Internal{Err: fmt.Errorf("write the suite: %w", err)}
	}
	r := convertResult{Suite: filepath.Join(*out, record2scenario.SuiteFile), Steps: res.Steps, Fixtures: []string{}, Skipped: res.Skipped}
	for p := range res.Files {
		if p != record2scenario.SuiteFile {
			r.Fixtures = append(r.Fixtures, p)
		}
	}
	slices.Sort(r.Fixtures)
	if r.Skipped == nil {
		r.Skipped = []string{}
	}
	return emit(env, "record convert", r, func(w io.Writer) error {
		_, werr := fmt.Fprintf(w, "wrote %s: %d steps, %d fixtures\n", r.Suite, r.Steps, len(r.Fixtures))
		if werr == nil && len(r.Skipped) > 0 {
			_, werr = fmt.Fprintf(w, "no step for %d messages:\n  %s\n", len(r.Skipped), strings.Join(r.Skipped, "\n  "))
		}
		return werr
	}, nil)
}

// readRecording opens and reads a recording file. A file that is not a
// recording is a usage error.
func readRecording(path string) (*trace.Recording, error) {
	f, err := os.Open(path) // #nosec G304 -- the user names the recording to read
	if err != nil {
		return nil, errclass.Usage{Err: err, Msg: "recording"}
	}
	defer func() { _ = f.Close() }()
	rec, err := trace.Read(f)
	if err != nil {
		return nil, errclass.Usage{Err: err, Msg: path}
	}
	return rec, nil
}

func countSet(flags ...bool) int {
	n := 0
	for _, f := range flags {
		if f {
			n++
		}
	}
	return n
}
