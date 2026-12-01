package lifecycle_test

import (
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/conformance/conftest"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/lifecycle"
)

var early = map[string]any{"textDocument": map[string]any{"uri": conftest.LabURI}, "position": map[string]any{"line": 0, "character": 0}}

// requestBeforeInitialize sends a hover before initialize, then runs a
// normal session.
func requestBeforeInitialize(t *testing.T, faults ...string) *engine.Report {
	t.Helper()
	r := conftest.Start(t, "3.17", faults...)
	_, _ = r.Call(0, "textDocument/hover", early)
	r.Initialize()
	r.Shutdown(true)
	return r.Report()
}

// requestAfterShutdown sends a documentSymbol between shutdown and exit.
func requestAfterShutdown(t *testing.T, faults ...string) *engine.Report {
	t.Helper()
	r := conftest.Start(t, "3.17", faults...)
	r.Initialize()
	r.OpenLab()
	r.Shutdown(false)
	_, _ = r.DocumentSymbol(0)
	r.Exit()
	return r.Report()
}

// exitWithoutShutdown sends exit straight after initialize.
func exitWithoutShutdown(t *testing.T, faults ...string) *engine.Report {
	t.Helper()
	r := conftest.Start(t, "3.17", faults...)
	r.Initialize()
	r.Exit()
	return r.Report()
}

func TestCleanLabBreaksNoLifecycleRule(t *testing.T) {
	for _, v := range engine.Versions {
		t.Run(v, func(t *testing.T) {
			conftest.ExpectNone(t, conftest.Start(t, v).Clean())
		})
	}
	t.Run("request before initialize", func(t *testing.T) { conftest.ExpectNone(t, requestBeforeInitialize(t)) })
	t.Run("request after shutdown", func(t *testing.T) { conftest.ExpectNone(t, requestAfterShutdown(t)) })
	t.Run("exit without shutdown", func(t *testing.T) { conftest.ExpectNone(t, exitWithoutShutdown(t)) })
}

func TestFaults(t *testing.T) {
	tests := []struct {
		run                  func(*testing.T, ...string) *engine.Report
		fault, rule, message string
	}{
		{requestBeforeInitialize, "lifecycle.answer-before-initialize", "LSP-LIFE-001", "arrived before initialize"},
		{requestBeforeInitialize, "lifecycle.notify-during-initialize", "LSP-LIFE-002", "sent textDocument/publishDiagnostics before it answered initialize"},
		{requestAfterShutdown, "lifecycle.answer-after-shutdown", "LSP-LIFE-003", "arrived after shutdown"},
		{exitWithoutShutdown, "lifecycle.exit-zero-without-shutdown", "LSP-LIFE-004", "exited with code 0 without a shutdown request"},
	}
	for _, tt := range tests {
		t.Run(tt.fault, func(t *testing.T) {
			v := conftest.ExpectOne(t, tt.run(t, tt.fault), tt.rule)
			if !strings.Contains(v.Message, tt.message) {
				t.Fatalf("violation = %+v", v)
			}
		})
	}
}
