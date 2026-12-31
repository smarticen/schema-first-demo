package cli

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"

	"schema-first-demo/internal/scaffold"
	"schema-first-demo/templates"

	"github.com/spf13/cobra"
)

// Apps and modules use the same renderer and write policy. A preset only
// supplies a template name for the package and lib shortcuts.
func newAddCmd(kind scaffold.Kind, preset, short, example string) *cobra.Command {
	var dir, purpose, data, schema, language, name string
	selected := preset
	var addMissing bool
	cmd := &cobra.Command{
		Short:   short,
		Example: example,
		RunE: func(cmd *cobra.Command, args []string) error {
			pattern := selected
			if len(args) == 2 {
				if cmd.Flags().Changed("template") {
					return fmt.Errorf("specify the template once, either before the directory or with --template")
				}
				pattern = args[0]
			}
			if pattern == "" {
				return fmt.Errorf("expected a %s template and a directory, see sf template list --kind %s", kind, kind)
			}
			dest := filepath.ToSlash(args[len(args)-1])
			id := name
			if id == "" {
				id = path.Base(dest)
			}
			if !scaffold.ValidName(pattern) || !scaffold.ValidName(id) || (language != "" && !scaffold.ValidName(language)) {
				return fmt.Errorf("invalid template, name or language")
			}
			opts := scaffold.Component{Kind: kind, Name: id, Path: dest, Pattern: pattern, Purpose: purpose, Language: language}
			if schema != "" && data == "" {
				return fmt.Errorf("--data-schema requires --data")
			}
			if data != "" {
				value, err := scaffold.LoadData(dir, data, schema)
				if err != nil {
					return err
				}
				opts.Data = value
			}
			return addComponent(dir, opts, addMissing, cmd.OutOrStdout())
		},
	}
	if preset == "" {
		cmd.Use = string(kind) + " [template] <dir>"
		cmd.Args = cobra.RangeArgs(1, 2)
		cmd.Flags().StringVarP(&selected, "template", "t", "", "select the template by name instead of a positional argument")
	} else {
		cmd.Use = preset + " <dir>"
		cmd.Args = cobra.ExactArgs(1)
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project root")
	cmd.Flags().StringVar(&language, "lang", "", "language directory under templates/languages")
	cmd.Flags().StringVar(&name, "name", "", "name to render (default: last directory component)")
	cmd.Flags().StringVar(&purpose, "purpose", "", "responsibility of this app or module")
	cmd.Flags().StringVar(&data, "data", "", "project-relative YAML or JSON input")
	cmd.Flags().StringVar(&schema, "data-schema", "", "project-relative JSON Schema for the input")
	cmd.Flags().BoolVar(&addMissing, "add-missing", false, "only add missing files, leave existing files untouched")
	return cmd
}

func addComponent(dir string, opts scaffold.Component, addMissing bool, out io.Writer) error {
	if !scaffold.ValidPath(opts.Path) || scaffold.Deferred(opts.Path+"/") {
		return fmt.Errorf("invalid output directory %q", opts.Path)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	source, err := scaffold.Resolve(root.FS(), templates.FS, opts.Kind, opts.Pattern, opts.Language)
	if err != nil {
		return err
	}
	dest := filepath.FromSlash(opts.Path)
	info, err := root.Lstat(dest)
	exists := err == nil
	if exists && !info.IsDir() {
		return fmt.Errorf("expected a directory at %s", dest)
	}
	if exists && !addMissing {
		return fmt.Errorf("%s already exists, use --add-missing to add missing files", dest)
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	var output *os.Root
	if exists {
		output, err = root.OpenRoot(dest)
		if err != nil {
			return err
		}
		defer func() { _ = output.Close() }()
	}
	files, err := scaffold.Expand(source.Files, opts, func(name string) (bool, error) {
		if !exists {
			return false, nil
		}
		info, err := output.Lstat(filepath.FromSlash(name))
		if os.IsNotExist(err) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !info.Mode().IsRegular() {
			return false, fmt.Errorf("expected file at %s", name)
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	if !exists {
		if err := root.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		if err := root.Mkdir(dest, 0755); err != nil {
			return err
		}
		output, err = root.OpenRoot(dest)
		if err != nil {
			return err
		}
		defer func() { _ = output.Close() }()
	}
	if err := scaffold.Create(output, files); err != nil {
		if !exists {
			_ = root.Remove(dest)
		}
		return err
	}
	for _, file := range files {
		if _, err := fmt.Fprintf(out, "[ADD] created %s\n", filepath.Join(dir, dest, filepath.FromSlash(file.Path))); err != nil {
			return err
		}
	}
	return nil
}
