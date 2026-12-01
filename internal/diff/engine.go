package diff

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/snapshot"
)

// Options tune a comparison.
type Options struct {
	// ServerVersion compares serverInfo.version, which changes on every
	// release and is ignored by default.
	ServerVersion bool
}

// Compare classifies every difference from base to head.
func Compare(base, head *snapshot.Snapshot, opts Options) Result {
	var d differ
	if base.Incomplete || head.Incomplete {
		d.add("/incomplete", Change, Unknown, base.IncompleteReasons, head.IncompleteReasons,
			"a snapshot is incomplete, so a registration may be missing from it and equality cannot be proven")
	}
	if base.Spec != head.Spec {
		d.add("/spec", Change, Unknown, base.Spec, head.Spec, "the snapshots were taken as different LSP versions, so their capabilities are not comparable one to one")
	}
	if base.Client != head.Client {
		d.add("/client", Change, Unknown, base.Client, head.Client, "the snapshots were taken as different client profiles, and servers answer each client differently")
	}
	d.server(base.Server, head.Server, opts)
	if base.PositionEncoding != head.PositionEncoding {
		d.add("/position_encoding", Change, Breaking, base.PositionEncoding, head.PositionEncoding, "every position the server sends or reads is counted differently")
	}
	d.value("/capabilities", "", snapshot.Canonical(base.Capabilities), snapshot.Canonical(head.Capabilities), true, true)
	d.registrations(base.Registrations, head.Registrations)
	slices.SortStableFunc(d.items, func(a, b Item) int { return strings.Compare(a.Path, b.Path) })
	r := Result{Verdict: Equal, Items: d.items}
	if r.Items == nil {
		r.Items = []Item{}
	}
	switch {
	case base.Incomplete || head.Incomplete:
		r.Verdict = Indeterminate
	case len(r.Items) > 0:
		r.Verdict = Changed
	}
	return r
}

type differ struct{ items []Item }

func (d *differ) add(path string, c Category, s Severity, before, after any, why string) {
	d.items = append(d.items, Item{Path: path, Category: c, Severity: s, Before: before, After: after, Rationale: why})
}

func (d *differ) server(a, b *snapshot.Server, opts Options) {
	var an, bn, av, bv string
	if a != nil {
		an, av = a.Name, a.Version
	}
	if b != nil {
		bn, bv = b.Name, b.Version
	}
	if an != bn {
		d.add("/server/name", Change, Metadata, an, bn, "the server calls itself something else")
	}
	if opts.ServerVersion && av != bv {
		d.add("/server/version", Change, Metadata, av, bv, "the server reports another version")
	}
}

// value compares two decoded JSON values at path. key is the member name
// the values sit under, which says whether an array is a set; inA and
// inB say whether each side has the member at all.
func (d *differ) value(path, key string, a, b any, inA, inB bool) {
	switch {
	case !inA && !inB:
		return
	case !inA:
		if b == false {
			d.add(path, Addition, Metadata, nil, b, "set to false, which is what leaving it out means")
			return
		}
		d.add(path, Addition, Additive, nil, b, "the server offers something it did not before")
		return
	case !inB:
		if a == false {
			d.add(path, Removal, Metadata, a, nil, "false was removed, which is what leaving it out means")
			return
		}
		d.add(path, Removal, Breaking, a, nil, "the server no longer offers this")
		return
	}
	// A provider given as true is a provider with default options.
	am, aMap := a.(map[string]any)
	bm, bMap := b.(map[string]any)
	if a == true && bMap {
		am, aMap = map[string]any{}, true
	}
	if b == true && aMap {
		bm, bMap = map[string]any{}, true
	}
	switch {
	case aMap && bMap:
		for _, k := range slices.Sorted(maps.Keys(union(am, bm))) {
			av, ina := am[k]
			bv, inb := bm[k]
			d.value(path+"/"+escape(k), k, av, bv, ina, inb)
		}
		return
	case aMap && b == false:
		d.add(path, Change, Breaking, a, b, "the server no longer offers this")
		return
	case bMap && a == false:
		d.add(path, Change, Additive, a, b, "the server offers something it did not before")
		return
	}
	if snapshot.Key(a) == snapshot.Key(b) {
		return
	}
	al, aList := a.([]any)
	bl, bList := b.([]any)
	switch {
	case aList && bList && snapshot.IsSet(key):
		d.set(path, al, bl)
	case a == false && b == true:
		d.add(path, Change, Additive, a, b, "the server offers something it did not before")
	case a == true && b == false:
		d.add(path, Change, Breaking, a, b, "the server no longer offers this")
	case aList && bList:
		d.add(path, Change, Breaking, a, b, "the list changed, and its order is part of its meaning")
	default:
		d.add(path, Change, Breaking, a, b, "the value changed, and clients that relied on the old one may misbehave")
	}
}

// set reports the elements one set lost and gained.
func (d *differ) set(path string, a, b []any) {
	ak, bk := keys(a), keys(b)
	var lost, gained []any
	for _, v := range a {
		if !bk[snapshot.Key(v)] {
			lost = append(lost, v)
		}
	}
	for _, v := range b {
		if !ak[snapshot.Key(v)] {
			gained = append(gained, v)
		}
	}
	if len(lost) > 0 {
		d.add(path, Removal, Breaking, lost, nil, fmt.Sprintf("%d %s removed", len(lost), plural(len(lost), "entry", "entries")))
	}
	if len(gained) > 0 {
		d.add(path, Addition, Additive, nil, gained, fmt.Sprintf("%d %s added", len(gained), plural(len(gained), "entry", "entries")))
	}
}

// registrations compares dynamic registrations method by method.
func (d *differ) registrations(a, b []snapshot.Registration) {
	am, bm := byMethod(a), byMethod(b)
	for _, m := range slices.Sorted(maps.Keys(union(am, bm))) {
		path := "/registrations/" + escape(m)
		ar, ina := am[m]
		br, inb := bm[m]
		switch {
		case !ina:
			d.add(path, Addition, Additive, nil, options(br), "the server registers a capability it did not before")
		case !inb:
			d.add(path, Removal, Breaking, options(ar), nil, "the server no longer registers this capability")
		case len(ar) == 1 && len(br) == 1:
			d.value(path+"/options", "", ar[0].Options, br[0].Options, ar[0].Options != nil, br[0].Options != nil)
		case snapshot.Key(options(ar)) != snapshot.Key(options(br)):
			d.add(path, Change, Breaking, options(ar), options(br), "the server registers this capability with other options")
		}
	}
}

func byMethod(rs []snapshot.Registration) map[string][]snapshot.Registration {
	out := map[string][]snapshot.Registration{}
	for _, r := range rs {
		r.Options = snapshot.Canonical(r.Options)
		out[r.Method] = append(out[r.Method], r)
	}
	for _, list := range out {
		slices.SortFunc(list, func(x, y snapshot.Registration) int {
			return strings.Compare(snapshot.Key(x.Options), snapshot.Key(y.Options))
		})
	}
	return out
}

func options(rs []snapshot.Registration) []any {
	out := make([]any, len(rs))
	for i, r := range rs {
		out[i] = r.Options
	}
	return out
}

func keys(list []any) map[string]bool {
	out := make(map[string]bool, len(list))
	for _, v := range list {
		out[snapshot.Key(v)] = true
	}
	return out
}

func union[V any](a, b map[string]V) map[string]V {
	out := maps.Clone(a)
	if out == nil {
		out = map[string]V{}
	}
	maps.Copy(out, b)
	return out
}

// escape makes a member name a JSON pointer token.
func escape(s string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(s)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
