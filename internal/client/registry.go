package client

import (
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Registration is a capability the server registered dynamically with
// client/registerCapability.
type Registration struct {
	ID      string         `json:"id"`
	Method  string         `json:"method"`
	Options jsontext.Value `json:"registerOptions,omitzero"`
}

// registry tracks dynamic registrations by id.
type registry struct {
	byID  map[string]Registration
	order []string
	mu    sync.Mutex
}

func newRegistry() *registry { return &registry{byID: map[string]Registration{}} }

// add records registrations. The spec requires ids to be unique, so a
// duplicate fails the whole request and nothing is recorded.
func (r *registry) add(regs []Registration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	seen := map[string]bool{}
	for _, reg := range regs {
		if _, dup := r.byID[reg.ID]; dup || seen[reg.ID] {
			return fmt.Errorf("registration id %q is already registered", reg.ID)
		}
		seen[reg.ID] = true
	}
	for _, reg := range regs {
		r.byID[reg.ID] = reg
		r.order = append(r.order, reg.ID)
	}
	return nil
}

// remove drops registrations. An unknown id fails the request, and
// nothing is removed.
func (r *registry) remove(ids []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var missing []string
	for _, id := range ids {
		if _, ok := r.byID[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("no registration with id %s", strings.Join(missing, ", "))
	}
	for _, id := range ids {
		delete(r.byID, id)
		r.order = slices.DeleteFunc(r.order, func(s string) bool { return s == id })
	}
	return nil
}

func (r *registry) list() []Registration {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Registration, len(r.order))
	for i, id := range r.order {
		out[i] = r.byID[id]
	}
	return out
}

// Registrations lists the capabilities the server has registered and not
// unregistered, in registration order.
func (c *Client) Registrations() []Registration { return c.regs.list() }
