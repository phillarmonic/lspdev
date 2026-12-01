package lab

import (
	"context"
	"time"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// Slow faults answer correctly, only late, so lspdev bench can be shown
// to catch a server that breaks a performance budget while every
// functional test still passes.
var (
	faultSlowHover = register("slow.hover",
		"waits 250ms before answering textDocument/hover")
	faultSlowStartup = register("slow.startup",
		"waits 250ms before answering initialize")
)

// slowBy is how long a slow fault holds an answer back.
const slowBy = 250 * time.Millisecond

// slowFault delays a request when a slow fault covers its method. A
// cancelled request stops waiting.
func (s *server) slowFault(ctx context.Context, m *jsonrpc.Message) {
	if (m.Method == "textDocument/hover" && s.faults.on(faultSlowHover)) ||
		(m.Method == "initialize" && s.faults.on(faultSlowStartup)) {
		select {
		case <-time.After(slowBy):
		case <-ctx.Done():
		}
	}
}
