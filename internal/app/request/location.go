// Package request runs one-shot requests against a server: opening the
// documents they need, resolving positions, and shaping the answer.
package request

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Location names a place in a file, from the command line.
//
//	FILE:LINE:COL            a position
//	FILE:LINE:COL-LINE:COL   a range
//	FILE#NAME                a {|NAME} position or {[NAME}...{NAME]} range
//	                         marker, stripped from the file before it is sent
//
// LINE and COL are 1-based, and COL counts Unicode characters, as editors
// show them. lspdev converts them to the negotiated position encoding.
type Location struct {
	File   string
	Marker string
	Start  Point
	End    Point
}

// Point is a 1-based line and character column.
type Point struct{ Line, Col int }

var (
	pointRE  = regexp.MustCompile(`^(.+):(\d+):(\d+)(?:-(\d+):(\d+))?$`)
	markerRE = regexp.MustCompile(`^(.+)#([A-Za-z_][\w.-]*)$`)
)

// ParseLocation reads FILE:LINE:COL, FILE:LINE:COL-LINE:COL, or FILE#NAME.
func ParseLocation(s string) (Location, error) {
	if m := markerRE.FindStringSubmatch(s); m != nil {
		return Location{File: m[1], Marker: m[2]}, nil
	}
	m := pointRE.FindStringSubmatch(s)
	if m == nil {
		return Location{}, errclass.Usage{Msg: fmt.Sprintf("location %q: use FILE:LINE:COL, FILE:LINE:COL-LINE:COL, or FILE#MARKER", s)}
	}
	num := func(i int) int { n, _ := strconv.Atoi(m[i]); return n }
	l := Location{File: m[1], Start: Point{num(2), num(3)}}
	l.End = l.Start
	if m[4] != "" {
		l.End = Point{num(4), num(5)}
	}
	if l.Start.Line < 1 || l.Start.Col < 1 || l.End.Line < 1 || l.End.Col < 1 {
		return Location{}, errclass.Usage{Msg: fmt.Sprintf("location %q: lines and columns start at 1", s)}
	}
	if l.End.Line < l.Start.Line || (l.End.Line == l.Start.Line && l.End.Col < l.Start.Col) {
		return Location{}, errclass.Usage{Msg: fmt.Sprintf("location %q: the range ends before it starts", s)}
	}
	return l, nil
}
