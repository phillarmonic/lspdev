package assert

import (
	"errors"
	"fmt"
	"net/url"
	"slices"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// location is a navigation target: a Location, or a LocationLink with
// both its ranges, either of which an expectation may name.
type location struct {
	uri    string
	ranges []document.Range
}

func (l location) String() string {
	if len(l.ranges) == 0 {
		return l.uri
	}
	return l.uri + " " + l.ranges[0].String()
}

// locationList reads a navigation result: null, a Location, or a list of
// Locations or LocationLinks.
func locationList(v any) ([]location, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case []any:
		var out []location
		for _, x := range t {
			l, err := locationList(x)
			if err != nil {
				return nil, err
			}
			out = append(out, l...)
		}
		return out, nil
	case map[string]any:
		if uri, ok := t["uri"].(string); ok {
			r, ok := asRange(t["range"])
			if !ok {
				return nil, errors.New("a location has no range")
			}
			return []location{{uri: uri, ranges: []document.Range{r}}}, nil
		}
		if uri, ok := t["targetUri"].(string); ok {
			l := location{uri: uri}
			for _, key := range []string{"targetSelectionRange", "targetRange"} {
				if r, ok := asRange(t[key]); ok {
					l.ranges = append(l.ranges, r)
				}
			}
			return []location{l}, nil
		}
	}
	return nil, fmt.Errorf("%s is not a location or a list of locations", kindOf(v))
}

// sameURI compares file URIs as the server may have encoded them.
func sameURI(a, b string) bool {
	if a == b || document.SameFileURI(a, b) {
		return true
	}
	ua, err1 := url.PathUnescape(a)
	ub, err2 := url.PathUnescape(b)
	return err1 == nil && err2 == nil && ua == ub
}

func evalLocations(want []schema.LocationExpect, ctx *Context) Result {
	actual, err := locationList(ctx.Result)
	if err != nil {
		return fail("locations", "", "%v", err)
	}
	wants := make([]location, len(want))
	for i, w := range want {
		r, err := ctx.Docs.Range(w.Doc, w.Range)
		if err != nil {
			return fail("locations", "", "%s: %v", w.Doc, err)
		}
		wants[i] = location{uri: ctx.Docs.URI(w.Doc), ranges: []document.Range{r}}
	}
	got := assign(len(wants), len(actual), func(w, h int) bool {
		if !sameURI(wants[w].uri, actual[h].uri) {
			return false
		}
		return slices.Contains(actual[h].ranges, wants[w].ranges[0])
	})
	var missing []string
	for w, h := range got {
		if h < 0 {
			missing = append(missing, want[w].Doc+" "+wants[w].ranges[0].String())
		}
	}
	if len(missing) == 0 {
		return pass("locations", "")
	}
	all := make([]string, len(actual))
	for i, l := range actual {
		all[i] = l.String()
	}
	r := fail("locations", "", "%d expected location(s) not found", len(missing))
	r.Diff = bullets("expected, not found", missing) + bullets(fmt.Sprintf("the server returned %d", len(actual)), all)
	if len(actual) == 0 {
		r.Diff += "the server returned no locations\n"
	}
	return r
}
