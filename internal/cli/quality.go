package cli

import (
	"fmt"
	"path/filepath"

	"schema-first-demo/internal/quality"

	"github.com/spf13/cobra"
)

func qualitySpecFromConfig(cfg *ProjectConfig) quality.Spec {
	return quality.NormalizeSpec(quality.Spec{
		Name:             cfg.Name,
		TypeScriptOnly:   cfg.Target == targetTypeScript,
		GoModule:         cfg.GoModule,
		DB:               cfg.DB,
		Preset:           cfg.Quality.Preset,
		MaxCCN:           cfg.Quality.MaxCCN,
		MaxFuncLines:     cfg.Quality.MaxFuncLines,
		JSCPDMinTokens:   cfg.Quality.JSCPDMinTokens,
		JSCPDMinLines:    cfg.Quality.JSCPDMinLines,
		ExcludeGenerated: cfg.Quality.ExcludesGenerated(),
		ExtraIgnore:      cfg.Quality.ExtraIgnore,
		WebDir:           cfg.Web.Dir,
	})
}

func newQualityCmd() *cobra.Command {
	qcmd := &cobra.Command{
		Use:   "quality",
		Short: "Initialize and run generated-file-aware quality shift-left checks",
	}

	var initDir string
	var force bool
	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Write quality tool configs, empty .jscpd-baseline.json, and install lefthook when available",
		RunE: func(_ *cobra.Command, _ []string) error {
			absDir, err := filepath.Abs(initDir)
			if err != nil {
				return err
			}
			cfg, err := LoadConfig(absDir)
			if err != nil {
				return err
			}
			written, err := quality.Init(absDir, qualitySpecFromConfig(cfg), force, buildToolEnv())
			if err != nil {
				return err
			}
			fmt.Printf("[%s] quality init wrote %d file(s)\n", cfg.Name, len(written))
			for _, f := range written {
				fmt.Printf("  - %s\n", f)
			}
			return nil
		},
	}
	initCmd.Flags().StringVarP(&initDir, "dir", "d", ".", "project directory")
	initCmd.Flags().BoolVar(&force, "force", false, "overwrite existing quality config files")

	var checkDir string
	var staged, full, strictTools bool
	checkCmd := &cobra.Command{
		Use:   "check",
		Short: "Run built-in and installed external quality checks (excluding generated files)",
		RunE: func(_ *cobra.Command, _ []string) error {
			mode := "full"
			if staged && !full {
				mode = "staged"
			}
			return runQualityCheck(checkDir, mode, strictTools)
		},
	}
	checkCmd.Flags().StringVarP(&checkDir, "dir", "d", ".", "project directory")
	checkCmd.Flags().BoolVar(&staged, "staged", false, "run fast incremental checks on staged files")
	checkCmd.Flags().BoolVar(&full, "full", false, "run full quality check suite")
	checkCmd.Flags().BoolVar(&strictTools, "strict-tools", false, "fail if optional external quality tools are missing")

	var baseDir string
	baseCmd := &cobra.Command{
		Use:   "baseline",
		Short: "Update .jscpd-baseline.json so only newly introduced clones fail",
		RunE: func(_ *cobra.Command, _ []string) error {
			absDir, err := filepath.Abs(baseDir)
			if err != nil {
				return err
			}
			cfg, err := LoadConfig(absDir)
			if err != nil {
				return err
			}
			n, err := quality.UpdateBaseline(absDir, buildToolEnv(), qualitySpecFromConfig(cfg))
			if err != nil {
				return err
			}
			fmt.Printf("[%s] updated %s with %d clone fingerprint(s)\n", cfg.Name, quality.BaselineFile, n)
			return nil
		},
	}
	baseCmd.Flags().StringVarP(&baseDir, "dir", "d", ".", "project directory")

	qcmd.AddCommand(initCmd, checkCmd, baseCmd)
	return qcmd
}

func runQualityCheck(dir, mode string, strictTools bool) error {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
	if err != nil {
		return err
	}
	if !cfg.Quality.IsEnabled() {
		fmt.Printf("[%s] quality checks disabled in sf.yaml\n", cfg.Name)
		return nil
	}
	return runQualityCheckAbs(absDir, cfg, mode, strictTools, buildToolEnv())
}

func runQualityCheckAbs(absDir string, cfg *ProjectConfig, mode string, strictTools bool, env []string) error {
	rep, err := quality.Check(quality.CheckOptions{
		Root:        absDir,
		Spec:        qualitySpecFromConfig(cfg),
		Mode:        mode,
		StrictTools: strictTools,
		Env:         env,
	})
	if err != nil {
		return err
	}
	fmt.Printf("\n[%s] Quality check (%s):\n", cfg.Name, rep.Mode)
	for _, s := range rep.Steps {
		label := "OK"
		switch s.Status {
		case "fail":
			label = "FAIL"
		case "skip":
			label = "SKIP"
		}
		if s.Note != "" {
			fmt.Printf("  [%-4s] %-18s %s\n", label, s.Tool, s.Note)
		} else {
			fmt.Printf("  [%-4s] %-18s (%dms)\n", label, s.Tool, s.Duration.Milliseconds())
		}
		for _, iss := range s.Issues {
			fmt.Printf("         %s\n", iss.String())
		}
	}
	if !rep.Passed {
		return fmt.Errorf("[%s] quality check (%s) FAILED", cfg.Name, rep.Mode)
	}
	return nil
}
