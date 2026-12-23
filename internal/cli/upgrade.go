package cli

import (
	"fmt"
	"path/filepath"

	"schema-first-demo/internal/tmplpack"
	"schema-first-demo/templates"
)

// Upgrade refreshes embedded platform schemas and missing governance dotfiles in an existing project.
func Upgrade(projectDir string) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
	if err != nil {
		return err
	}
	if cfg.Template == "go-review" {
		return fmt.Errorf("export go-review and review-contract to compare manually")
	}
	if cfg.isReviewWorker() {
		return fmt.Errorf("review-worker has no platform schemas; export the new preset with sf template export review-worker and review changes manually")
	}
	if err := SyncPlatformProtos(absDir, cfg); err != nil {
		return err
	}
	data := tmplpack.TemplateData{Name: cfg.Name, GoModule: cfg.GoModule, DB: cfg.DB, Template: cfg.Template}
	if err := tmplpack.RenderTree(templates.FS, "modules/base", absDir, data, [2]string{}, false); err != nil {
		return err
	}
	fmt.Printf("[%s] Upgraded embedded .sf-proto schemas and missing governance files. Run `sf generate` to refresh gen/.\n", cfg.Name)
	return nil
}
