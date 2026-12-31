package cli

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/scaffold"
	"schema-first-demo/templates"

	"github.com/spf13/cobra"
)

type NewOptions struct {
	TargetDir, Name, Repo, Branch string
	Data, DataSchema              string
}

func newNewCmd() *cobra.Command {
	var opts NewOptions
	cmd := &cobra.Command{
		Use: "new <dir>", Short: "Create a project from a built-in, local or Git layout",
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			opts.TargetDir = args[0]
			return NewWithOptions(opts)
		},
	}
	f := cmd.Flags()
	f.StringVar(&opts.Name, "name", "", "project identifier (default: directory name)")
	f.StringVarP(&opts.Repo, "repo", "r", "", "local layout directory or Git URL")
	f.StringVarP(&opts.Branch, "branch", "b", "", "Git branch or tag")
	f.StringVar(&opts.Data, "data", "", "relative YAML or JSON input")
	f.StringVar(&opts.DataSchema, "data-schema", "", "relative JSON Schema for the input")
	return cmd
}

func NewWithOptions(opts NewOptions) error {
	target, err := filepath.Abs(opts.TargetDir)
	if err != nil {
		return err
	}
	if opts.Name == "" {
		opts.Name = filepath.Base(target)
	}
	if !scaffold.ValidName(opts.Name) {
		return fmt.Errorf("invalid project name")
	}
	if opts.Data == "" && opts.DataSchema != "" {
		return fmt.Errorf("--data-schema requires --data")
	}
	if opts.Branch != "" && opts.Repo == "" {
		return fmt.Errorf("--branch requires --repo")
	}
	if opts.Branch != "" || isGitRepoURL(opts.Repo) {
		tmp, err := os.MkdirTemp("", "sf-layout-*")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(tmp) }()
		args := []string{"clone", "--depth", "1"}
		if opts.Branch != "" {
			args = append(args, "--branch", opts.Branch)
		}
		clone := exec.Command("git", append(args, "--", opts.Repo, tmp)...)
		clone.Stderr = os.Stderr
		if err := clone.Run(); err != nil {
			return fmt.Errorf("clone layout: %w", err)
		}
		opts.Repo = tmp
	}
	return initLayout(target, opts)
}

func initLayout(target string, opts NewOptions) error {
	data := scaffold.Layout{Name: opts.Name}
	if opts.Data != "" {
		value, err := scaffold.LoadData(".", opts.Data, opts.DataSchema)
		if err != nil {
			return err
		}
		data.Data = value
	}
	if opts.Repo != "" {
		return scaffold.Init(target, os.DirFS(opts.Repo), data)
	}
	layout, err := fs.Sub(templates.FS, "layout")
	if err != nil {
		return err
	}
	return scaffold.Init(target, layout, data)
}

func isGitRepoURL(s string) bool {
	return strings.HasPrefix(s, "https://") ||
		strings.HasPrefix(s, "http://") ||
		strings.HasPrefix(s, "ssh://") ||
		strings.HasPrefix(s, "git@") ||
		strings.HasSuffix(s, ".git")
}
