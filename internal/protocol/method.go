package protocol

import (
	"reflect"
	"slices"
)

// MessageKind tells requests from notifications.
type MessageKind uint8

// Message kinds.
const (
	Request MessageKind = iota + 1
	Notification
)

func (k MessageKind) String() string {
	switch k {
	case Request:
		return "request"
	case Notification:
		return "notification"
	}
	return "unknown"
}

// Direction is who may send a message.
type Direction string

// Directions, as the metaModel spells them.
const (
	ClientToServer Direction = "clientToServer"
	ServerToClient Direction = "serverToClient"
	Both           Direction = "both"
)

// Method describes one request or notification of a specification
// version. Type fields hold the generated Go type; a nil type means the
// metaModel declares none.
type Method struct {
	// Params is NoParams for messages without params.
	Params reflect.Type
	// Result is nil for notifications.
	Result              reflect.Type
	PartialResult       reflect.Type
	ErrorData           reflect.Type
	RegistrationOptions reflect.Type
	Name                string
	Direction           Direction
	RegistrationMethod  string
	// Since is the version the method appeared in; empty means it predates
	// the metaModel's history.
	Since      string
	Deprecated string
	Kind       MessageKind
	Proposed   bool
}

// MethodTable indexes the methods of one specification version.
type MethodTable struct {
	byName  map[string]int
	methods []Method
}

// NewMethodTable builds a table from methods; later duplicates win.
func NewMethodTable(methods []Method) *MethodTable {
	t := &MethodTable{methods: methods, byName: make(map[string]int, len(methods))}
	for i, m := range methods {
		t.byName[m.Name] = i
	}
	return t
}

// Lookup returns the method called name.
func (t *MethodTable) Lookup(name string) (Method, bool) {
	i, ok := t.byName[name]
	if !ok {
		return Method{}, false
	}
	return t.methods[i], true
}

// All returns every method in metaModel order.
func (t *MethodTable) All() []Method { return slices.Clone(t.methods) }

// RequestType names a request and carries its params and result types, so
// a client can send it with compile-time checked values.
type RequestType[P, R any] struct {
	Method string
}

// NotificationType names a notification and carries its params type.
type NotificationType[P any] struct {
	Method string
}
