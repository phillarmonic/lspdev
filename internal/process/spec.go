package process

import (
	"io"
	"time"
)

// Default limits, used when a Spec leaves the field zero.
const (
	DefaultGracePeriod = 2 * time.Second
	DefaultStderrLimit = 64 * 1024
)

// Spec describes one child process.
type Spec struct {
	// Env overrides or adds variables on top of the inherited environment.
	Env map[string]string
	// StderrTee, when set, also receives every stderr byte as it arrives.
	StderrTee io.Writer
	// LookPath resolves a bare argv[0]; nil means exec.LookPath.
	LookPath func(string) (string, error)
	// Dir is the working directory; empty means the current one.
	Dir string
	// Argv is the command and its arguments. It is never shell-joined.
	Argv []string
	// GracePeriod is how long each shutdown phase waits for a voluntary exit.
	GracePeriod time.Duration
	// StderrLimit bounds the retained stderr tail in bytes.
	StderrLimit int
	// ClearEnv starts from an empty environment instead of the parent's.
	ClearEnv bool
}
