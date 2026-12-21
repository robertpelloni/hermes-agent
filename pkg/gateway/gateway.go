package gateway

import (
	"context"
	"fmt"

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

// CLIPlatform is the built-in terminal interface.
type CLIPlatform struct{}

func (c *CLIPlatform) Name() string { return "cli" }
func (c *CLIPlatform) Start(ctx context.Context) error {
	fmt.Println("[hermes:gateway] CLI platform ready")
	return nil
}
func (c *CLIPlatform) Stop() {}

// New creates a new gateway.
func New(ag *agent.Agent) *Gateway {
	return &Gateway{
		agent:     ag,
		platforms: []Platform{&CLIPlatform{}},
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
