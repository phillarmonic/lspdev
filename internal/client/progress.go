package client

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"strconv"
	"sync"
)

// Progress is the latest state of one work-done progress token.
type Progress struct {
	Token string `json:"token"`
	Title string `json:"title,omitzero"`
	// Message and Percentage are the most recent values reported.
	Message    string `json:"message,omitzero"`
	Percentage uint32 `json:"percentage,omitzero"`
	// Created is true when the server asked for the token with
	// window/workDoneProgress/create.
	Created bool `json:"created"`
	Begun   bool `json:"begun"`
	Ended   bool `json:"ended"`
	// Reports counts $/progress notifications for the token, including
	// begin and end.
	Reports int `json:"reports"`
}

type progressTracker struct {
	byToken map[string]*Progress
	order   []string
	mu      sync.Mutex
}

func newProgressTracker() *progressTracker {
	return &progressTracker{byToken: map[string]*Progress{}}
}

func (t *progressTracker) get(token string) *Progress {
	p, ok := t.byToken[token]
	if !ok {
		p = &Progress{Token: token}
		t.byToken[token] = p
		t.order = append(t.order, token)
	}
	return p
}

func (t *progressTracker) create(token string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if p, ok := t.byToken[token]; ok && !p.Ended {
		return fmt.Errorf("progress token %s is already in use", token)
	}
	delete(t.byToken, token)
	t.get(token).Created = true
	return nil
}

// workDone is the union of the begin, report, and end payloads.
type workDone struct {
	Percentage *uint32 `json:"percentage"`
	Message    *string `json:"message"`
	Kind       string  `json:"kind"`
	Title      string  `json:"title"`
}

// update applies one $/progress value and returns its work-done kind:
// begin, report, end, or "" for a value that is not work-done progress.
func (t *progressTracker) update(token string, value jsontext.Value) string {
	var w workDone
	_ = json.Unmarshal(value, &w)
	t.mu.Lock()
	defer t.mu.Unlock()
	p := t.get(token)
	p.Reports++
	switch w.Kind {
	case "begin":
		p.Begun, p.Title = true, w.Title
	case "end":
		p.Ended = true
	}
	if w.Message != nil {
		p.Message = *w.Message
	}
	if w.Percentage != nil {
		p.Percentage = *w.Percentage
	}
	return w.Kind
}

func (t *progressTracker) list() []Progress {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Progress, len(t.order))
	for i, tok := range t.order {
		out[i] = *t.byToken[tok]
	}
	return out
}

// Progress lists every progress token the server used, in first-use
// order.
func (c *Client) Progress() []Progress { return c.progress.list() }

// tokenString renders a ProgressToken value, an integer or a string, as
// a map key.
func tokenString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int32:
		return strconv.Itoa(int(x))
	}
	return fmt.Sprint(v)
}
