package engine

import (
	"github.com/phillarmonic/lspdev/internal/render/sarif"
)

// InformationURI is where SARIF consumers send people to learn about the
// rules.
const InformationURI = "https://phillarmonic.github.io/lspdev/reference/conformance-rules/"

// SARIF converts the report into a SARIF 2.1.0 log. rules describes every
// rule the session ran, in the order of Report.Rules; toolVersion is
// lspdev's version.
func (r *Report) SARIF(rules []Meta, toolVersion string) *sarif.Log {
	log := sarif.New("lspdev", toolVersion, InformationURI)
	run := &log.Runs[0]
	index := map[string]int{}
	for i, m := range rules {
		index[m.ID] = i
		d := sarif.Descriptor{
			ID:                   m.ID,
			Name:                 m.ID,
			ShortDescription:     sarif.Message{Text: m.Title},
			HelpURI:              m.Citation(r.Spec),
			DefaultConfiguration: sarif.Configuration{Level: level(m.Severity)},
			Properties:           map[string]any{"section": m.Section, "versions": m.Versions},
		}
		if len(m.Requirements) > 0 {
			d.Properties["requirements"] = m.Requirements
		}
		run.Tool.Driver.Rules = append(run.Tool.Driver.Rules, d)
	}
	for _, v := range r.Violations {
		res := sarif.Result{
			RuleID:     v.Rule,
			RuleIndex:  index[v.Rule],
			Level:      level(v.Severity),
			Message:    sarif.Message{Text: v.Message},
			Properties: map[string]any{"spec": v.Spec},
		}
		if v.URI != "" {
			res.Locations = []sarif.Location{{PhysicalLocation: sarif.PhysicalLocation{ArtifactLocation: sarif.ArtifactLocation{URI: v.URI}}}}
		}
		if v.Seq > 0 {
			res.Properties["seq"] = v.Seq
			res.Properties["from"] = v.From.String()
		}
		for k, s := range map[string]string{"method": v.Method, "path": v.Path} {
			if s != "" {
				res.Properties[k] = s
			}
		}
		run.Results = append(run.Results, res)
	}
	return log
}

func level(s Severity) string {
	switch s {
	case SeverityError:
		return sarif.LevelError
	case SeverityWarning:
		return sarif.LevelWarning
	}
	return sarif.LevelNote
}
