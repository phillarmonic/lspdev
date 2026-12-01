package runner

import (
	"context"
	"encoding/json/jsontext"

	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/probe"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// The methods below make a caseRun the ops package's Env.

func (c *caseRun) Client() *client.Client      { return c.cl }
func (c *caseRun) Planner() *probe.Planner     { return c.planner }
func (c *caseRun) Spec() string                { return c.out.Spec }
func (c *caseRun) Profile() string             { return c.out.Client }
func (c *caseRun) Encoding() document.Encoding { return c.enc }

func (c *caseRun) Open(ctx context.Context, doc string) (string, error) {
	return c.ensureOpen(ctx, doc)
}

func (c *caseRun) Position(doc string, ref schema.PositionRef) (document.Position, error) {
	return c.ws.position(doc, ref, c.enc)
}

func (c *caseRun) Range(doc string, ref schema.RangeRef) (document.Range, error) {
	return c.ws.rangeOf(doc, ref, c.enc)
}

func (c *caseRun) Text(doc string) (string, error) { return caseDocs{c}.Text(doc) }

func (c *caseRun) Expand(raw jsontext.Value) (jsontext.Value, error) { return c.vals.expandJSON(raw) }
