package sfapp

import (
	"os"
	"path"
	"path/filepath"
)

// splitHandlers enables per-RPC files only for a managed project. Retain the
// exact prior inline form so an untouched standalone project can be adopted
// without claiming a file the application already edited.
func (cfg Config) splitHandlers(prefix string, templates ...string) func(string, []byte) {
	if cfg.legacyFiles == nil {
		return nil
	}
	// A service-level override owns its method layout.
	if cfg.TemplateDir != "" {
		for _, name := range templates {
			if _, err := os.Stat(filepath.Join(cfg.TemplateDir, name)); !os.IsNotExist(err) {
				return nil
			}
		}
	}
	return func(name string, body []byte) {
		cfg.legacyFiles[path.Join(prefix, name)] = body
	}
}
