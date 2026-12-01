package lab

import "github.com/phillarmonic/lspdev/internal/protocol/lsp317"

// Interface faults: not protocol mistakes, but a build whose advertised
// interface changed, for snapshot and diff to catch.
var faultNoHoverProvider = register("interface.no-hover-provider",
	"advertises no hoverProvider, as a build that dropped hover would")

// interfaceFaults changes the advertised capabilities the way the
// enabled interface faults say.
func (s *server) interfaceFaults(caps *lsp317.ServerCapabilities) {
	if s.faults.on(faultNoHoverProvider) {
		caps.HoverProvider = lsp317.ServerCapabilitiesHoverProvider{}
	}
}
