package snapshot

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"

	"github.com/phillarmonic/lspdev/internal/client"
)

// FromClient builds the snapshot of an initialized client's server, as
// spec and profile saw it. Settling is the caller's job: it decides when
// the registrations are complete, and says so with reasons.
func FromClient(c *client.Client, spec, profile string, reasons ...string) (*Snapshot, error) {
	s := &Snapshot{Spec: spec, Client: profile, PositionEncoding: string(c.Encoding()), IncompleteReasons: append([]string{}, reasons...), Incomplete: len(reasons) > 0}
	var init struct {
		Capabilities jsontext.Value `json:"capabilities"`
	}
	if err := json.Unmarshal(c.RawInitializeResult(), &init); err != nil {
		return nil, err
	}
	if len(init.Capabilities) > 0 {
		if err := json.Unmarshal(init.Capabilities, &s.Capabilities); err != nil {
			return nil, err
		}
	}
	if info := c.InitializeResult().ServerInfo; info != nil {
		s.Server = &Server{Name: info.Name}
		if info.Version != nil {
			s.Server.Version = *info.Version
		}
	}
	for _, r := range c.Registrations() {
		reg := Registration{Method: r.Method}
		if len(r.Options) > 0 {
			if err := json.Unmarshal(r.Options, &reg.Options); err != nil {
				return nil, err
			}
		}
		s.Registrations = append(s.Registrations, reg)
	}
	return s, nil
}
