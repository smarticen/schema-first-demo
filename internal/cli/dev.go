package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"golang.org/x/sync/errgroup"
)

type devProc struct {
	label string
	dir   string
	name  string
	args  []string
}

// Dev concurrently launches Go server, web app, and docs portal with prefixed logs using errgroup.
func Dev(projectDir string) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
	if err != nil {
		return err
	}
	env := buildToolEnv()

	procs := []devProc{
		{label: "server", dir: absDir, name: "go", args: []string{"run", "./backend/cmd/server"}},
	}
	if cfg.TSEnabled() {
		procs = append(procs, devProc{label: "web", dir: absDir, name: "pnpm", args: []string{"--filter", cfg.Targets.TS.WebPkg, "dev"}})
	}
	if cfg.PortalEnabled() {
		procs = append(procs, devProc{label: "docs", dir: absDir, name: "pnpm", args: []string{"--filter", cfg.Targets.Portal.DocsPkg, "dev"}})
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	g, gctx := errgroup.WithContext(ctx)

	for _, p := range procs {
		p := p
		g.Go(func() error {
			cmd := exec.CommandContext(gctx, p.name, p.args...)
			cmd.Dir = p.dir
			cmd.Env = env
			stdout, _ := cmd.StdoutPipe()
			stderr, _ := cmd.StderrPipe()
			if err := cmd.Start(); err != nil {
				return fmt.Errorf("[%s] start failed: %w", p.label, err)
			}
			go pipePrefix(p.label, stdout)
			go pipePrefix(p.label, stderr)
			return cmd.Wait()
		})
	}
	return g.Wait()
}

func pipePrefix(label string, r io.Reader) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		fmt.Printf("[%s] %s\n", label, sc.Text())
	}
}
