package cli

import (
	"fmt"
	"os"

	"schema-first-demo/internal/scaffold"

	"github.com/spf13/cobra"
)

func Execute() {
	if err := NewRootCommand().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "sf",
		Short: "Create projects and reuse tested app and module templates",
		Example: "  sf template list --kind module --lang go\n" +
			"  sf template extract templates/modules/record --from src --name invoice --example receipt invoice.txt invoice_test.txt\n" +
			"  sf add module record src --name order --add-missing --dry-run",
		SilenceUsage: true, SilenceErrors: true,
	}
	add := &cobra.Command{
		Use: "add", Short: "Extend an existing project", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	add.AddCommand(
		newAddCmd(scaffold.App, "", "Create a runnable application from a template",
			"  sf add app api apps/orders --lang go\n  sf add app web apps/storefront --lang typescript\n  sf add app worker apps/reports --lang python"),
		newAddCmd(scaffold.Module, "", "Create an editable module from a template",
			"  sf add module actor apps/orders/internal/counter --lang go"),
		newAddCmd(scaffold.Module, "package", "Create a shared package",
			"  sf add package packages/ui --lang typescript"),
		newAddCmd(scaffold.Module, "lib", "Create a shared library",
			"  sf add lib libs/pricing"),
	)
	root.AddCommand(newNewCmd(), newTemplateCmd(), add)
	return root
}
