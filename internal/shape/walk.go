package shape

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/phillarmonic/lspdev/internal/metamodel"
)

// lspAny is the alias every JSON value satisfies.
const lspAny = "LSPAny"

func (v *Validator) add(out *[]Violation, path string, kind Kind, t *metamodel.Type, format string, args ...any) {
	*out = append(*out, Violation{Path: path, Kind: kind, Severity: SeverityError, Expected: describe(t), Message: fmt.Sprintf(format, args...)})
}

// wrong reports a value of the wrong JSON kind, singling out null.
func (v *Validator) wrong(val jsontext.Value, t *metamodel.Type, path string, out *[]Violation) {
	if val.Kind() == 'n' {
		v.add(out, path, NullNotAllowed, t, "null is not allowed here; expected %s", describe(t))
		return
	}
	v.add(out, path, WrongType, t, "expected %s, got %s", describe(t), jsonKind(byte(val.Kind())))
}

func (v *Validator) check(val jsontext.Value, t *metamodel.Type, path string, out *[]Violation) {
	switch t.Kind {
	case metamodel.KindBase:
		v.checkBase(val, t, path, out)
	case metamodel.KindReference:
		v.checkReference(val, t, path, out)
	case metamodel.KindArray:
		if val.Kind() != '[' {
			v.wrong(val, t, path, out)
			return
		}
		elems, _ := elements(val)
		for i, e := range elems {
			v.check(e, t.Element, pointer(path, strconv.Itoa(i)), out)
		}
	case metamodel.KindMap:
		if val.Kind() != '{' {
			v.wrong(val, t, path, out)
			return
		}
		ms, _ := members(val)
		for _, m := range ms {
			v.check(m.value, t.MapValue, pointer(path, m.name), out)
		}
	case metamodel.KindTuple:
		v.checkTuple(val, t, path, out)
	case metamodel.KindStringLiteral:
		lit, _ := t.Value.(string)
		var s string
		if val.Kind() != '"' {
			v.wrong(val, t, path, out)
		} else if json.Unmarshal(val, &s) != nil || s != lit {
			v.add(out, path, LiteralMismatch, t, "expected %q, got %s", lit, val)
		}
	case metamodel.KindLiteral:
		v.checkObject(val, t, t.Literal.Properties, path, out)
	case metamodel.KindAnd:
		var props []metamodel.Property
		for _, it := range t.Items {
			props = merge(props, v.properties(it.Name))
		}
		v.checkObject(val, t, props, path, out)
	case metamodel.KindOr:
		v.checkOr(val, t, path, out)
	default:
		v.add(out, path, WrongType, t, "unsupported type kind %s", t.Kind)
	}
}

func (v *Validator) checkReference(val jsontext.Value, t *metamodel.Type, path string, out *[]Violation) {
	if _, ok := v.structs[t.Name]; ok {
		v.checkObject(val, t, v.properties(t.Name), path, out)
		return
	}
	if e, ok := v.enums[t.Name]; ok {
		v.checkEnum(val, t, e, path, out)
		return
	}
	if a, ok := v.aliases[t.Name]; ok {
		if t.Name == lspAny {
			return // any valid JSON
		}
		v.check(val, &a.Type, path, out)
		return
	}
	v.add(out, path, WrongType, t, "unknown type %s", t.Name)
}

func (v *Validator) checkBase(val jsontext.Value, t *metamodel.Type, path string, out *[]Violation) {
	k := val.Kind()
	switch t.Name {
	case metamodel.BaseString, metamodel.BaseURI, metamodel.BaseDocumentURI, metamodel.BaseRegExp:
		if k != '"' {
			v.wrong(val, t, path, out)
		}
	case metamodel.BaseBoolean:
		if k != 't' && k != 'f' {
			v.wrong(val, t, path, out)
		}
	case metamodel.BaseNull:
		if k != 'n' {
			v.wrong(val, t, path, out)
		}
	case metamodel.BaseDecimal:
		if k != '0' {
			v.wrong(val, t, path, out)
		}
	case metamodel.BaseInteger:
		v.checkInteger(val, t, path, math.MinInt32, math.MaxInt32, out)
	case metamodel.BaseUinteger:
		v.checkInteger(val, t, path, 0, math.MaxInt32, out)
	default:
		v.add(out, path, WrongType, t, "unknown base type %s", t.Name)
	}
}

func (v *Validator) checkInteger(val jsontext.Value, t *metamodel.Type, path string, lo, hi float64, out *[]Violation) {
	if val.Kind() != '0' {
		v.wrong(val, t, path, out)
		return
	}
	f, err := strconv.ParseFloat(string(val), 64)
	if err != nil || f != math.Trunc(f) || f < lo || f > hi {
		v.add(out, path, OutOfRange, t, "%s is not a %s (%.0f to %.0f)", val, t.Name, lo, hi)
	}
}

func (v *Validator) checkEnum(val jsontext.Value, t *metamodel.Type, e *metamodel.Enumeration, path string, out *[]Violation) {
	before := len(*out)
	v.checkBase(val, &e.Type, path, out)
	if len(*out) > before {
		(*out)[before].Expected = e.Name
		return
	}
	if e.SupportsCustomValues || enumHas(e, val) {
		return
	}
	v.add(out, path, UnknownEnumValue, t, "%s is not a %s value", val, e.Name)
}

func enumHas(e *metamodel.Enumeration, val jsontext.Value) bool {
	if val.Kind() == '"' {
		var s string
		if json.Unmarshal(val, &s) != nil {
			return false
		}
		return slices.ContainsFunc(e.Values, func(x metamodel.EnumerationEntry) bool { return x.Value == s })
	}
	f, err := strconv.ParseFloat(string(val), 64)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(e.Values, func(x metamodel.EnumerationEntry) bool { return x.Value == f })
}

func (v *Validator) checkTuple(val jsontext.Value, t *metamodel.Type, path string, out *[]Violation) {
	if val.Kind() != '[' {
		v.wrong(val, t, path, out)
		return
	}
	elems, _ := elements(val)
	if len(elems) != len(t.Items) {
		v.add(out, path, WrongLength, t, "expected %d elements, got %d", len(t.Items), len(elems))
		return
	}
	for i, e := range elems {
		v.check(e, &t.Items[i], pointer(path, strconv.Itoa(i)), out)
	}
}

func (v *Validator) checkObject(val jsontext.Value, t *metamodel.Type, props []metamodel.Property, path string, out *[]Violation) {
	if val.Kind() != '{' {
		v.wrong(val, t, path, out)
		return
	}
	ms, _ := members(val)
	present := make(map[string]jsontext.Value, len(ms))
	for _, m := range ms {
		present[m.name] = m.value
	}
	for _, p := range props {
		value, ok := present[p.Name]
		if !ok {
			if !p.Optional {
				v.add(out, pointer(path, p.Name), MissingProperty, &p.Type, "required property %q is missing", p.Name)
			}
			continue
		}
		v.check(value, &p.Type, pointer(path, p.Name), out)
	}
	for _, m := range ms {
		if slices.ContainsFunc(props, func(p metamodel.Property) bool { return p.Name == m.name }) {
			continue
		}
		sev := SeverityInfo
		if v.opts.Strict {
			sev = SeverityError
		}
		*out = append(*out, Violation{
			Path: pointer(path, m.name), Kind: UnknownProperty, Severity: sev, Expected: describe(t),
			Message: fmt.Sprintf("%s defines no property %q", describe(t), m.name),
		})
	}
}

// checkOr accepts a branch without errors, preferring one with no
// violations at all, then the one with the fewest notes. When none fits it
// reports one NoMatchingVariant naming the closest branch: one whose JSON
// kind matches, then the one with the fewest errors, then the first.
func (v *Validator) checkOr(val jsontext.Value, t *metamodel.Type, path string, out *[]Violation) {
	var nonNull []*metamodel.Type
	for i := range t.Items {
		if !t.Items[i].IsNull() {
			nonNull = append(nonNull, &t.Items[i])
		}
	}
	if val.Kind() == 'n' && len(nonNull) < len(t.Items) {
		return
	}
	if len(nonNull) == 1 {
		v.check(val, nonNull[0], path, out)
		return
	}
	best, bestErrs, bestKind := -1, 0, false
	var bestViolations, fit []Violation
	fitted := false
	for i, branch := range nonNull {
		var vs []Violation
		v.check(val, branch, path, &vs)
		errs := Errors(vs)
		if len(errs) == 0 {
			// An error-free branch may still carry notes, such as an
			// unknown property a later branch declares; keep the quietest.
			if len(vs) == 0 {
				return
			}
			if !fitted || len(vs) < len(fit) {
				fit, fitted = vs, true
			}
			continue
		}
		if fitted {
			continue
		}
		kindOK := errs[0].Path != path || errs[0].Kind != WrongType && errs[0].Kind != NullNotAllowed
		if best < 0 || kindOK && !bestKind || kindOK == bestKind && len(errs) < bestErrs {
			best, bestErrs, bestKind, bestViolations = i, len(errs), kindOK, errs
		}
	}
	if fitted {
		*out = append(*out, fit...)
		return
	}
	cause := bestViolations[0]
	*out = append(*out, Violation{
		Path: path, Kind: NoMatchingVariant, Severity: SeverityError, Expected: describe(t),
		Branch: describe(nonNull[best]), Cause: &cause,
		Message: "value matches no branch of " + describe(t),
	})
}
