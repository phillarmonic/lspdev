package process

import (
	"context"
	"io"
	"os"
	"os/exec"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Start launches spec.Argv without a shell, in its own process tree.
//
// The child's stdio uses os.Pipe rather than exec's pipe helpers, because
// exec.Cmd.Wait closes those as soon as the child exits and would drop
// frames still buffered in the kernel. When ctx ends, the run counts as
// cancelled and the child's whole process tree is killed at once.
func Start(ctx context.Context, spec Spec) (*Proc, error) {
	if err := ctx.Err(); err != nil {
		return nil, connErr("start", err, "")
	}
	argv, err := resolveArgv(spec)
	if err != nil {
		return nil, errclass.Usage{Err: err, Msg: "server command"}
	}
	grace := spec.GracePeriod
	if grace <= 0 {
		grace = DefaultGracePeriod
	}
	pipes, err := openPipes()
	if err != nil {
		return nil, connErr("start", err, "")
	}
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // G204: argv is operator configuration, never shell-joined
	cmd.Dir = spec.Dir
	cmd.Env = mergeEnv(spec)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = pipes.childIn, pipes.childOut, pipes.childErr
	p := &Proc{
		cmd:        cmd,
		stdin:      pipes.parentIn,
		stdout:     pipes.parentOut,
		stderr:     newRing(spec.StderrLimit),
		grace:      grace,
		waitDone:   make(chan struct{}),
		stderrDone: make(chan struct{}),
		closing:    make(chan struct{}),
	}
	p.sys.prepare(cmd)
	startErr := cmd.Start()
	// The child holds its own copies now; the parent must drop them so EOF
	// arrives when the child exits.
	pipes.closeChild()
	if startErr != nil {
		pipes.closeParent()
		return nil, connErr("start", inDir(startErr, spec.Dir), "")
	}
	if err := p.sys.attach(cmd.Process); err != nil {
		_ = p.sys.killTree(cmd.Process)
		_ = cmd.Wait()
		pipes.closeParent()
		return nil, connErr("start", err, "")
	}
	var sink io.Writer = p.stderr
	if spec.StderrTee != nil {
		sink = io.MultiWriter(p.stderr, spec.StderrTee)
	}
	go func() {
		// stderr copy: owned by Proc, joined by Close and Wait.
		_, _ = io.Copy(sink, pipes.parentErr)
		_ = pipes.parentErr.Close()
		close(p.stderrDone)
	}()
	go p.reap()
	go func() {
		// start-context watcher: Close is idempotent, and a done ctx makes
		// it skip the grace periods.
		select {
		case <-ctx.Done():
			_ = p.Close(ctx)
		case <-p.closing:
		}
	}()
	return p, nil
}

// pipes are the three stdio pipes, split into the ends each side keeps.
type pipes struct {
	childIn, parentIn   *os.File
	parentOut, childOut *os.File
	parentErr, childErr *os.File
}

func openPipes() (*pipes, error) {
	var p pipes
	var err error
	if p.childIn, p.parentIn, err = os.Pipe(); err != nil {
		return nil, err
	}
	if p.parentOut, p.childOut, err = os.Pipe(); err != nil {
		p.closeChild()
		p.closeParent()
		return nil, err
	}
	if p.parentErr, p.childErr, err = os.Pipe(); err != nil {
		p.closeChild()
		p.closeParent()
		return nil, err
	}
	return &p, nil
}

func (p *pipes) closeChild() {
	closeAll(p.childIn, p.childOut, p.childErr)
}

func (p *pipes) closeParent() {
	closeAll(p.parentIn, p.parentOut, p.parentErr)
}

func closeAll(files ...*os.File) {
	for _, f := range files {
		if f != nil {
			_ = f.Close()
		}
	}
}
