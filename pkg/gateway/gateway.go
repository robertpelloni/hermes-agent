package gateway

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/robertpelloni/hermes-agent/pkg/agent"
)

// Gateway provides multi-platform connectivity (Telegram, Discord, CLI, etc.)
type Gateway struct {
	agent     *agent.Agent
	platforms []Platform
	started   []Platform
}

// Platform represents a communication platform.
type Platform interface {
	Name() string
	Start(ctx context.Context) error
	Stop()
}

// CLIPlatform is the built-in terminal interface: it reads one
// message per line from In, hands each to Handle, and writes the
// response to Out. `/quit` (or `/exit`) ends the session, as in the
// launcher's agent mode. The loop runs in a goroutine so Start keeps
// the gateway contract — return once the platform is up, roll back
// on failure — instead of blocking on stdin.
type CLIPlatform struct {
	In     io.Reader
	Out    io.Writer
	Handle func(ctx context.Context, text string) (string, error)

	cancel context.CancelFunc
	done   chan struct{}
}

// NewCLIPlatform wires the platform to an agent's message handler.
func NewCLIPlatform(ag *agent.Agent) *CLIPlatform {
	return &CLIPlatform{
		In:  os.Stdin,
		Out: os.Stdout,
		Handle: func(ctx context.Context, text string) (string, error) {
			return ag.HandleMessage(ctx, "cli", "local", text)
		},
	}
}

func (c *CLIPlatform) Name() string { return "cli" }

func (c *CLIPlatform) Start(ctx context.Context) error {
	fmt.Fprintln(c.out(), "[hermes:gateway] CLI platform ready")
	if c.Handle == nil {
		return nil
	}
	loopCtx, cancel := context.WithCancel(ctx)
	c.cancel = cancel
	c.done = make(chan struct{})
	go c.loop(loopCtx)
	return nil
}

// loop pumps lines from In to Handle until EOF, /quit, or Stop. A
// blocked Read can outlive cancellation (a pipe with no writer), so
// the goroutine may linger until its input moves; it never writes
// again once cancelled because the select drops pending lines.
func (c *CLIPlatform) loop(ctx context.Context) {
	defer close(c.done)
	lines := make(chan string)
	go func() {
		scanner := bufio.NewScanner(c.in())
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case line, ok := <-lines:
			if !ok {
				return
			}
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if line == "/quit" || line == "/exit" {
				return
			}
			resp, err := c.Handle(ctx, line)
			if err != nil {
				fmt.Fprintf(c.out(), "Error: %v\n", err)
				continue
			}
			fmt.Fprintln(c.out(), resp)
		}
	}
}

func (c *CLIPlatform) Stop() {
	if c.cancel != nil {
		c.cancel()
	}
}

func (c *CLIPlatform) in() io.Reader {
	if c.In != nil {
		return c.In
	}
	return os.Stdin
}

func (c *CLIPlatform) out() io.Writer {
	if c.Out != nil {
		return c.Out
	}
	return os.Stdout
}

// New creates a new gateway.
func New(ag *agent.Agent) *Gateway {
	return &Gateway{
		agent:     ag,
		platforms: []Platform{NewCLIPlatform(ag)},
	}
}

// Start launches all platform listeners. If one platform fails to
// start, every platform already started is stopped in reverse order,
// so a failed Start leaves nothing running behind it.
func (g *Gateway) Start(ctx context.Context) error {
	if len(g.started) > 0 {
		return nil
	}
	started := make([]Platform, 0, len(g.platforms))
	for _, p := range g.platforms {
		fmt.Printf("[hermes:gateway] Starting platform: %s\n", p.Name())
		if err := p.Start(ctx); err != nil {
			for i := len(started) - 1; i >= 0; i-- {
				started[i].Stop()
			}
			return err
		}
		started = append(started, p)
	}
	g.started = started
	return nil
}

// Stop shuts down only the platforms Start actually started, so a
// Stop before Start, after a failed (rolled-back) Start, or repeated
// does not stop a platform that is not running.
func (g *Gateway) Stop() {
	for _, p := range g.started {
		p.Stop()
	}
	g.started = nil
}
