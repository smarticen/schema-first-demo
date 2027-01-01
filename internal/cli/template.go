package cli

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"schema-first-demo/internal/scaffold"
	"schema-first-demo/templates"

	"github.com/spf13/cobra"
)

func newTemplateCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "template", Short: "Find, extract and customize templates"}
	var dir, filter, listKind string
	list := &cobra.Command{
		Use: "list", Short: "List templates by kind, name, language and source", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return listTemplates(dir, scaffold.Kind(listKind), filter, cmd.OutOrStdout())
		},
	}
	list.Flags().StringVarP(&dir, "dir", "d", ".", "project root")
	list.Flags().StringVar(&listKind, "kind", "", "show only app or module templates")
	list.Flags().StringVar(&filter, "lang", "", "show templates available for this language")

	var from, lang, initKind string
	init := &cobra.Command{
		Use: "init <dir>", Short: "Copy a built-in template for editing", Args: cobra.ExactArgs(1),
		Example: "  sf template init templates/languages/go/apps/internal-api --from api\n  sf template init templates/languages/go/modules/subscriber --from actor",
		RunE: func(_ *cobra.Command, args []string) error {
			return initTemplate(args[0], scaffold.Kind(initKind), from, lang)
		},
	}
	init.Flags().StringVar(&initKind, "kind", "", "source kind (app or module, inferred from the template directory)")
	init.Flags().StringVar(&from, "from", "", "source template name (default: blank app or basic module)")
	init.Flags().StringVar(&lang, "lang", "", "source language")

	export := &cobra.Command{
		Use: "export <dir>", Short: "Export a complete editable layout for sf new -r", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			dst := args[0]
			if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
				return err
			}
			if err := os.Mkdir(dst, 0755); err != nil {
				return err
			}
			for _, name := range append([]string{"layout"}, scaffold.TemplateDirs()...) {
				sub, err := fs.Sub(templates.FS, name)
				if err != nil {
					return err
				}
				target := dst
				if name != "layout" {
					target = filepath.Join(dst, "templates", name)
				}
				if err := os.CopyFS(target, sub); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.AddCommand(list, init, export, newExtractCmd())
	return cmd
}

func newExtractCmd() *cobra.Command {
	var dir, from, name string
	var examples []string
	var pascal bool
	cmd := &cobra.Command{
		Use:   "extract <dir> <file>...",
		Short: "Extract a reusable template from selected source files and tests",
		Args:  cobra.MinimumNArgs(2),
		Example: "  sf template extract templates/languages/go/modules/resource --from internal/domain " +
			"--name invoice --pascal --example receipt invoice.go invoice_test.go",
		RunE: func(cmd *cobra.Command, args []string) error {
			dest := filepath.ToSlash(args[0])
			from = filepath.ToSlash(from)
			if !scaffold.ValidPath(dest) || (from != "." && !scaffold.ValidPath(from)) {
				return fmt.Errorf("expected project-relative template and source directories")
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				return err
			}
			defer func() { _ = root.Close() }()
			source, err := root.OpenRoot(filepath.FromSlash(from))
			if err != nil {
				return err
			}
			defer func() { _ = source.Close() }()
			var paths []string
			for _, file := range args[1:] {
				paths = append(paths, filepath.ToSlash(file))
			}
			files, err := scaffold.Extract(source, paths, name, pascal, examples...)
			if err != nil {
				return err
			}
			if err := scaffold.CreateDirectory(root, filepath.FromSlash(dest), files); err != nil {
				return err
			}
			cmd.Printf("[EXTRACT] verified %d files per instance across %d instances\n", len(files), len(examples)+1)
			for _, file := range files {
				cmd.Printf("[EXTRACT] created %s\n", filepath.Join(dir, dest, file.Path))
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project root")
	cmd.Flags().StringVar(&from, "from", ".", "source directory relative to the project root")
	cmd.Flags().StringVar(&name, "name", "", "original literal name in paths and text")
	_ = cmd.MarkFlagRequired("name")
	cmd.Flags().StringArrayVar(&examples, "example", nil, "require a matching instance in the source directory (repeatable)")
	cmd.Flags().BoolVar(&pascal, "pascal", false, "also replace the PascalCase name in text")
	return cmd
}

// A language filter shows the same winning variants as sf add.
func listTemplates(dir string, filter scaffold.Kind, language string, out io.Writer) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	kinds := scaffold.Kinds()
	if filter != "" {
		kinds = []scaffold.Kind{filter}
	}
	var rows []string
	for _, kind := range kinds {
		patterns, err := scaffold.Catalog(root.FS(), templates.FS, kind)
		if err != nil {
			return err
		}
		if language != "" {
			patterns = scaffold.ForLanguage(patterns, language)
		}
		for _, p := range patterns {
			label := p.Language
			if label == "" {
				label = "*"
			}
			source := p.Source
			if !p.Local {
				source = "built-in"
			}
			rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s", kind, p.Name, label, source))
		}
	}
	slices.Sort(rows)
	for _, row := range rows {
		if _, err := fmt.Fprintln(out, row); err != nil {
			return err
		}
	}
	return nil
}

func initTemplate(out string, kind scaffold.Kind, from, lang string) error {
	dir := filepath.Dir(filepath.Clean(out))
	parent := filepath.Dir(dir)
	for _, candidate := range scaffold.Kinds() {
		if filepath.Base(dir) != candidate.Dir() {
			continue
		}
		if kind == "" {
			kind = candidate
		}
		if lang == "" && filepath.Base(filepath.Dir(parent)) == "languages" {
			lang = filepath.Base(parent)
		}
		break
	}
	if kind == "" {
		kind = scaffold.Module
	}
	if from == "" {
		from = "module"
		if kind == scaffold.App {
			from = "blank"
		}
	}
	source, err := scaffold.Resolve(nil, templates.FS, kind, from, lang)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if err := os.Mkdir(out, 0755); err != nil {
		return err
	}
	return os.CopyFS(out, source.Files)
}
