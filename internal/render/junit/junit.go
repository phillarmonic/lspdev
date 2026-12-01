// Package junit writes JUnit XML reports, the test result format CI
// systems such as GitHub Actions, GitLab, and Jenkins read. It holds the
// subset lspdev emits: suites of test cases that pass, fail, error, or are
// skipped.
package junit

import (
	"encoding/xml"
	"fmt"
	"io"
	"time"
)

// Suites is the <testsuites> root.
type Suites struct {
	XMLName  xml.Name `xml:"testsuites"`
	Name     string   `xml:"name,attr,omitempty"`
	Suites   []Suite  `xml:"testsuite"`
	Tests    int      `xml:"tests,attr"`
	Failures int      `xml:"failures,attr"`
	Errors   int      `xml:"errors,attr"`
	Skipped  int      `xml:"skipped,attr"`
	Time     Seconds  `xml:"time,attr"`
}

// Suite is one <testsuite>.
type Suite struct {
	Name     string  `xml:"name,attr"`
	File     string  `xml:"file,attr,omitempty"`
	Cases    []Case  `xml:"testcase"`
	Tests    int     `xml:"tests,attr"`
	Failures int     `xml:"failures,attr"`
	Errors   int     `xml:"errors,attr"`
	Skipped  int     `xml:"skipped,attr"`
	Time     Seconds `xml:"time,attr"`
}

// Case is one <testcase>. At most one of Failure, Error, and Skipped is
// set.
type Case struct {
	Failure   *Problem `xml:"failure,omitempty"`
	Error     *Problem `xml:"error,omitempty"`
	Skipped   *Skip    `xml:"skipped,omitempty"`
	Name      string   `xml:"name,attr"`
	Classname string   `xml:"classname,attr"`
	Time      Seconds  `xml:"time,attr"`
}

// Problem is a failure or an error: a one-line message, a type, and the
// details as the element's text.
type Problem struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr,omitempty"`
	Text    string `xml:",chardata"`
}

// Skip says why a case did not run.
type Skip struct {
	Message string `xml:"message,attr,omitempty"`
}

// Seconds is a duration written as seconds with millisecond precision.
type Seconds time.Duration

// MarshalXMLAttr writes the duration as "0.123".
func (s Seconds) MarshalXMLAttr(name xml.Name) (xml.Attr, error) {
	return xml.Attr{Name: name, Value: fmt.Sprintf("%.3f", time.Duration(s).Seconds())}, nil
}

// Add appends a suite, counting its cases into it and into the root.
func (r *Suites) Add(s Suite) {
	s.Tests = len(s.Cases)
	s.Failures, s.Errors, s.Skipped = 0, 0, 0
	var total time.Duration
	for _, c := range s.Cases {
		total += time.Duration(c.Time)
		switch {
		case c.Failure != nil:
			s.Failures++
		case c.Error != nil:
			s.Errors++
		case c.Skipped != nil:
			s.Skipped++
		}
	}
	s.Time = Seconds(total)
	r.Suites = append(r.Suites, s)
	r.Tests += s.Tests
	r.Failures += s.Failures
	r.Errors += s.Errors
	r.Skipped += s.Skipped
	r.Time += s.Time
}

// Write writes the report as indented XML with a declaration and a final
// newline.
func (r *Suites) Write(w io.Writer) error {
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(r); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}
