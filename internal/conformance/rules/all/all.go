// Package all registers every conformance rule family with
// engine.Default. Import it for its side effect wherever the full rule set
// must be available, such as the rules and check commands. Each family
// lives in internal/conformance/rules/<family> and adds one import here.
package all

import (
	// Rule families register themselves from init.
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/base"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/capability"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/lifecycle"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/semantic"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/shape"
)
