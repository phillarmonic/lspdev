package junit_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/render/junit"
)

func TestWrite(t *testing.T) {
	var r junit.Suites
	r.Name = "lspdev"
	r.Add(junit.Suite{Name: "lab", File: "lab.yaml", Cases: []junit.Case{
		{Name: "ok", Classname: "lab", Time: junit.Seconds(12 * time.Millisecond)},
		{Name: "bad <1>", Classname: "lab", Time: junit.Seconds(time.Second), Failure: &junit.Problem{Message: "1 assertion failed", Type: "assertion", Text: "- \"a\" & b\n"}},
		{Name: "down", Classname: "lab", Error: &junit.Problem{Message: "server exited"}},
		{Name: "later", Classname: "lab", Skipped: &junit.Skip{Message: "not yet"}},
	}})
	var b bytes.Buffer
	if err := r.Write(&b); err != nil {
		t.Fatal(err)
	}
	want := `<?xml version="1.0" encoding="UTF-8"?>
<testsuites name="lspdev" tests="4" failures="1" errors="1" skipped="1" time="1.012">
  <testsuite name="lab" file="lab.yaml" tests="4" failures="1" errors="1" skipped="1" time="1.012">
    <testcase name="ok" classname="lab" time="0.012"></testcase>
    <testcase name="bad &lt;1&gt;" classname="lab" time="1.000">
      <failure message="1 assertion failed" type="assertion">- &#34;a&#34; &amp; b&#xA;</failure>
    </testcase>
    <testcase name="down" classname="lab" time="0.000">
      <error message="server exited"></error>
    </testcase>
    <testcase name="later" classname="lab" time="0.000">
      <skipped message="not yet"></skipped>
    </testcase>
  </testsuite>
</testsuites>
`
	if b.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", b.String(), want)
	}
}
