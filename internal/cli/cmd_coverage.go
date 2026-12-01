package cli

import (
	"errors"
	"flag"
	"io"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/all" // register every rule family
	"github.com/phillarmonic/lspdev/internal/coverage"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

func init() {
	Register(Command{
		Name:    "coverage",
		Summary: "Report which spec requirements have a conformance rule",
		Run:     runCoverage,
	})
}

// coverageResult is what coverage prints in JSON.
type coverageResult struct {
	Baseline *coverage.Comparison `json:"baseline,omitzero"`
	*coverage.Report
}

func runCoverage(env *Env) error {
	fs := flag.NewFlagSet("coverage", flag.ContinueOnError)
	version := fs.String("spec", "all", "LSP version: 3.17, 3.18, or all")
	var levels stringList
	fs.Var(&levels, "level", "list requirements at this level: must, should, or may (repeatable; default must and should)")
	summary := fs.Bool("summary", false, "print only the per-level counts")
	baseline := fs.String("baseline", "", "fail with class 30 when a requirement this baseline covers is no longer covered")
	write := fs.String("write-baseline", "", "write the covered requirements to this file")
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "coverage [--spec VERSION] [--level LEVEL] [--baseline FILE]")
	}
	if err != nil {
		return err
	}
	if len(pos) > 0 || argv != nil {
		return errclass.Usage{Msg: "coverage takes no arguments"}
	}
	versions := engine.Versions
	if *version != "all" {
		if !slices.Contains(engine.Versions, *version) {
			return errclass.Usage{Msg: "--spec must be 3.17, 3.18, or all"}
		}
		versions = []string{*version}
	}
	keep := []string{coverage.LevelMust, coverage.LevelShould}
	if len(levels) > 0 {
		keep = nil
		for _, l := range levels {
			l = strings.ToUpper(l)
			if !slices.Contains(coverage.Levels, l) {
				return errclass.Usage{Msg: "--level must be must, should, or may"}
			}
			keep = append(keep, l)
		}
	}
	r, err := coverage.Compute(engine.Default.Metas(""), versions)
	if err != nil {
		return errclass.Internal{Err: err}
	}
	if *write != "" {
		if err := r.Covered().Write(*write); err != nil {
			return errclass.Usage{Err: err, Msg: "write baseline"}
		}
	}
	res := coverageResult{Report: r.Filter(keep)}
	if *baseline != "" {
		base, err := coverage.ReadBaseline(*baseline)
		if err != nil {
			return err
		}
		c := r.Compare(base)
		res.Baseline = &c
	}
	var cmpErr error
	if res.Baseline != nil {
		cmpErr = res.Baseline.Err()
	}
	if env.Global.Format == FormatJSON && cmpErr != nil {
		return cmpErr
	}
	return emit(env, "coverage", res, func(w io.Writer) error {
		if err := coverage.Human(w, res.Report, *summary); err != nil {
			return err
		}
		if res.Baseline != nil {
			return coverage.HumanComparison(w, *res.Baseline)
		}
		return nil
	}, cmpErr)
}
