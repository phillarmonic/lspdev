package shape

import (
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/shape"
)

// params: a request's or notification's params match the metaModel type.
type params struct{}

func (params) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SHAPE-003", Title: "Params match the metaModel",
		Severity: engine.SeverityError, Versions: both, Section: "metaModel",
	}
}

func (params) Check(o *engine.Observation) {
	if vs, ok := paramViolations(o); ok {
		report(o, "/params", vs, shape.SeverityError)
	}
}

// result: a successful response's result matches the request's result
// type. Responses carrying an error are left to LSP-BASE-005.
type result struct{}

func (result) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SHAPE-004", Title: "Results match the metaModel",
		Severity: engine.SeverityError, Versions: both, Section: "metaModel",
	}
}

func (result) Check(o *engine.Observation) {
	if vs, ok := resultViolations(o); ok {
		report(o, "/result", vs, shape.SeverityError)
	}
}

// errorData: when a request declares an error data type, the data of an
// error response matches it.
type errorData struct{}

func (errorData) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SHAPE-005", Title: "Error data matches the metaModel",
		Severity: engine.SeverityError, Versions: both, Section: "responseError",
	}
}

func (errorData) Check(o *engine.Observation) {
	m := o.Message
	if o.Request == nil || m.Error == nil || m.Error.Data == nil {
		return
	}
	r := request(o)
	if r == nil || r.ErrorData == nil {
		return
	}
	report(o, "/error/data", validator(o.Session).Validate(m.Error.Data, r.ErrorData), shape.SeverityError)
}

// unknownMembers: params and results carry only the members the metaModel
// declares. Extra members are informational; in strict mode they are
// errors and LSP-SHAPE-003 and LSP-SHAPE-004 report them instead.
type unknownMembers struct{}

func (unknownMembers) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SHAPE-006", Title: "Messages carry only the members the metaModel declares",
		Severity: engine.SeverityInfo, Versions: both, Section: "metaModel",
	}
}

func (unknownMembers) Check(o *engine.Observation) {
	if vs, ok := paramViolations(o); ok {
		report(o, "/params", vs, shape.SeverityInfo)
	}
	if vs, ok := resultViolations(o); ok {
		report(o, "/result", vs, shape.SeverityInfo)
	}
}

// paramViolations validates the params of a request or notification of a
// known method. ok is false when there is nothing to judge.
func paramViolations(o *engine.Observation) ([]shape.Violation, bool) {
	m := o.Message
	if m == nil || m.Method == "" {
		return nil, false
	}
	vs, err := validator(o.Session).Params(m.Method, m.Params)
	return vs, err == nil
}

// resultViolations validates the result of a successful response to a
// known request.
func resultViolations(o *engine.Observation) ([]shape.Violation, bool) {
	m := o.Message
	if o.Request == nil || m.Error != nil || m.Result == nil {
		return nil, false
	}
	vs, err := validator(o.Session).Result(o.Method, m.Result)
	return vs, err == nil
}
