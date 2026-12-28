package sftypescript

import (
	"bytes"
	"html/template"
	"strings"

	"schema-first-demo/templates"
)

// WebView selects application assets independently from the SDK and the Node runtime.
type WebView uint8

const (
	Base WebView = iota // Editable layout, without a selected application.
	Headless
	Console
	CRUD
	Pages
)

type WebLayout struct {
	Name string
	Node bool
	DB   string
	View WebView
}

func (p *Plan) Layout(name string) WebLayout {
	view := Headless
	if len(p.Resources) != 0 {
		view = CRUD
	} else if len(p.pages) != 0 {
		view = Pages
	} else if p.Services.HasBrowserRPC {
		view = Console
	}
	return WebLayout{Name: name, Node: p.node, DB: p.db, View: view}
}

// Render emits one complete set of source assets relative to the web root.
// The destination decides whether this is a fresh project or an incremental
// install that must preserve application-owned files.
func (l WebLayout) Render(emit func(string, []byte) error) error {
	if err := templates.Walk("typescript", func(rel string, raw []byte) error {
		switch rel {
		case "buf.yaml", "buf.gen.typescript.yaml":
			return nil // Buf plans belong to the caller's source workspace.
		case "api-config.ts":
			if l.Node && (l.View != CRUD && l.View != Base) {
				return emit("server/config.ts", raw)
			}
			return nil
		case "public/icon.svg":
			if l.View == Console {
				return nil // The RPC console ships its own icon.
			}
		}
		switch {
		case strings.HasPrefix(rel, "console/"):
			if l.View != Console {
				return nil
			}
			rel = strings.TrimPrefix(rel, "console/")
		case strings.HasPrefix(rel, "server/"):
			if !l.Node {
				return nil
			}
		case l.View == Headless:
			switch rel {
			case "package.json", "package-lock.json", "tsconfig.json", "biome.json":
			default:
				return nil
			}
		}
		return emit(rel, raw)
	}); err != nil {
		return err
	}
	switch l.View {
	case Pages:
		if err := emit("src/main.tsx", []byte("import { mountApp } from \"./gen/pages/App.js\";\n\nmountApp();\n")); err != nil {
			return err
		}
	case CRUD:
		if err := templates.Walk("resource/web", emit); err != nil {
			return err
		}
	default:
		return nil
	}
	if l.View == CRUD && l.Node {
		if err := templates.Walk("resource/node", emit); err != nil {
			return err
		}
		if l.DB == "postgres" || l.DB == "mysql" {
			raw, err := templates.FS.ReadFile("resource/drivers/" + l.DB + "/package.json")
			if err != nil {
				return err
			}
			if err := emit("server/db/"+l.DB+"/package.json", raw); err != nil {
				return err
			}
		}
	}
	page, err := template.ParseFS(templates.FS, "resource/index.html.tmpl")
	if err != nil {
		return err
	}
	var html bytes.Buffer
	if err := page.Execute(&html, l); err != nil {
		return err
	}
	return emit("index.html", html.Bytes())
}
