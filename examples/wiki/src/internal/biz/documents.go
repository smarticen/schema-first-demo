package biz

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"

	gen "example.com/wiki/internal/biz"
)

type Field struct {
	Key, Title, Options string
	Policy              string `json:"value_policy"`
	Target              string `json:"target_type"`
	Multiple            bool
	Type                string `json:"value_type"`
	Required            bool
}

func compare(previous, next json.RawMessage) ([]string, error) {
	var before, after []Field
	if json.Unmarshal(previous, &before) != nil || json.Unmarshal(next, &after) != nil {
		return nil, gen.ErrMetaSchemaInvalidArgument
	}
	remaining := map[string]Field{}
	for _, field := range after {
		if _, exists := remaining[field.Key]; exists || field.Key == "" {
			return nil, invalid("字段标识不能为空或重复")
		}
		remaining[field.Key] = field
	}
	var changes []string
	for _, old := range before {
		field, found := remaining[old.Key]
		if !found || incompatible(old, field) {
			changes = append(changes, "删除或变更字段 "+old.Key)
		}
		delete(remaining, old.Key)
	}
	for _, field := range remaining {
		if field.Required {
			changes = append(changes, "新增必填项 "+field.Key)
		}
	}
	return changes, nil
}
func (work *Workspace) Diff(ctx context.Context, id string, properties, blocks json.RawMessage) ([]string, []string, error) {
	current, err := work.schemas.GetMetaSchema(ctx, uuidFrom(id))
	if err != nil {
		return nil, nil, err
	}
	fields, err := compare(current.Properties, properties)
	if err != nil {
		return nil, nil, err
	}
	sections, err := compare(current.Blocks, blocks)
	if err != nil {
		return nil, nil, err
	}
	warnings := append(fields, sections...)
	if len(warnings) == 0 {
		return nil, nil, nil
	}
	keys, err := work.store.Uses(ctx, id)
	return warnings, keys, err
}
func (work *Workspace) Guard(ctx context.Context, id string) error {
	if err := work.checkDependents(ctx, id); err != nil {
		return err
	}
	keys, err := work.store.Uses(ctx, id)
	if err != nil {
		return err
	}
	if len(keys) > 0 {
		return errors.Conflict("IN_USE", "蓝图仍被页面引用")
	}
	return nil
}

type Edge struct{ From, To string }

var reference = regexp.MustCompile(`\[\[([^\]]+)\]\]|\]\(([^)]+)\)`)

func (work *Workspace) Graph(ctx context.Context, id string) (string, []Edge, error) {
	page, err := work.pages.GetWikiPage(ctx, uuidFrom(id))
	if err != nil {
		return "", nil, err
	}
	pages, err := work.pages.ListWikiPages(ctx, gen.ListScope("space_id", page.SpaceId), gen.ListLimit(100000))
	if err != nil {
		return "", nil, err
	}
	known := map[string]bool{}
	for _, entry := range pages {
		known[entry.PageKey] = true
	}
	var edges []Edge
	seen := map[Edge]bool{}
	for _, entry := range pages {
		for _, link := range reference.FindAllStringSubmatch(entry.MarkdownBody, -1) {
			key, _, _ := strings.Cut(link[1]+link[2], "#")
			edge := Edge{entry.PageKey, key}
			if known[key] && !seen[edge] && (edge.From == page.PageKey || edge.To == page.PageKey) {
				edges = append(edges, edge)
				seen[edge] = true
			}
		}
	}
	return page.PageKey, edges, nil
}
func (work *Workspace) Read(ctx context.Context, space, id, version string) (Snapshot, error) {
	return work.store.Read(ctx, space, id, version)
}
func (snap Snapshot) Section(anchor string) (string, error) {
	if anchor == "" {
		return snap.Content, nil
	}
	if strings.HasPrefix(anchor, "p") {
		if position, err := strconv.Atoi(anchor[1:]); err == nil {
			parts := paragraphs(snap.Content)
			if position < 1 || position > len(parts) {
				return "", gen.ErrSourceNotFound
			}
			return parts[position-1], nil
		}
	}
	var lines []string
	for _, line := range strings.Split(snap.Content, "\n") {
		if strings.HasPrefix(line, "#") {
			if len(lines) > 0 {
				break
			}
			if strings.TrimLeft(line, "# ") == anchor {
				lines = append(lines, line)
			}
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return "", gen.ErrSourceNotFound
	}
	return strings.Join(lines, "\n"), nil
}
func (work *Workspace) Page(ctx context.Context, id uuid.UUID) (*gen.WikiPage, error) {
	return work.pages.GetWikiPage(ctx, id)
}
func incompatible(old, field Field) bool {
	return field.Type != old.Type || field.Required && !old.Required
}
func (work *Workspace) checkDependents(ctx context.Context, id string) error {
	current, err := work.schemas.GetMetaSchema(ctx, uuidFrom(id))
	if err != nil {
		return err
	}
	schemas, err := work.schemas.ListMetaSchemas(ctx, gen.ListScope("space_id", current.SpaceId), gen.ListLimit(100000))
	if err != nil {
		return err
	}
	for _, schema := range schemas {
		var fields []Field
		if err := json.Unmarshal(schema.Properties, &fields); err != nil {
			return err
		}
		for _, field := range fields {
			if field.Target == id && field.Type == "relation" {
				return errors.Conflict("IN_USE", "关联类型仍被引用："+schema.Title)
			}
		}
	}
	return nil
}
