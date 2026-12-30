package biz

import (
	"context"
	"strings"

	"example.com/wiki/app/internal/connector"
	gen "example.com/wiki/internal/biz"
	source "example.com/wiki/internal/biz/contracts/source"
)

func isSystemField(name string) bool {
	switch name {
	case "content", "asset", "url", "schema_id", "event_id", "topic", "paused", "asset_anchor", "scopes":
		return true
	}
	return strings.HasPrefix(name, "@")
}
func (work *Workspace) validateInput(ctx context.Context, source, previous *gen.Source) error {
	if source.SourceType == "library" || source.SourceType == "reference" || source.SourceType == "file" {
		return invalid("请在文档库中管理原稿")
	}
	if err := work.check(ctx, source.SpaceId); err != nil {
		return err
	}
	if connector.Known(source.SourceType) {
		return validateRoot(source)
	}
	if err := validateMetadata(source.Config); err != nil {
		return err
	}
	return work.validateSourceTypes(ctx, source, previous)
}
func validateMetadata(config map[string]string) error {
	for key := range config {
		if !strings.HasPrefix(key, "@") || strings.HasPrefix(key, "@entry.") {
			continue
		}
		switch key {
		case "@values", "@rules", "@scopes", "@targets", "@basis":
		default:
			return invalid("该原稿元数据由系统保存")
		}
	}
	if raw, found := config["@values"]; found {
		if _, err := parseAttributes(raw); err != nil {
			return err
		}
	}
	return nil
}

func applySelection(config, previous map[string]string) error {
	delete(config, "@basis")
	raw := config["@targets"]
	if raw == "" || raw == "[]" {
		return nil
	}
	if raw == previous["@targets"] && previous["@basis"] != "" {
		config["@basis"] = previous["@basis"]
		return nil
	}
	s := Snapshot{Content: config["content"], Attributes: config}
	var targets []*source.Classification
	if err := strictSource([]byte(raw), &targets); err != nil || targets == nil {
		return invalid("原稿归类无效")
	}
	if _, err := s.routes(); err != nil {
		return err
	}
	if basis := s.basis(targets); basis != "" {
		config["@basis"] = basis
	}
	return nil
}

func (work *Workspace) CreateSource(ctx context.Context, item *gen.Source) (*gen.Source, error) {
	return work.saveSource(ctx, item, false)
}

func (work *Workspace) UpdateSource(ctx context.Context, item *gen.Source) (*gen.Source, error) {
	return work.saveSource(ctx, item, true)
}

func (work *Workspace) editableSource(ctx context.Context, item *gen.Source) (*gen.Source, error) {
	previous, err := work.sources.GetSource(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	if previous.SpaceId != item.SpaceId || storedDocument(previous) || previous.SourceType == "reference" {
		return nil, Denied()
	}
	if (isRoot(previous) || connector.Known(item.SourceType)) && !sameBinding(previous, item) {
		return nil, invalid("连接范围不可覆盖，移除旧连接后可以重新接入")
	}
	return previous, nil
}

func (work *Workspace) saveSource(ctx context.Context, item *gen.Source, update bool) (*gen.Source, error) {
	if item == nil {
		return nil, gen.ErrSourceInvalidArgument
	}
	var saved *gen.Source
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		var previous *gen.Source
		var prior map[string]string
		var err error
		if update {
			previous, err = work.editableSource(ctx, item)
			if err != nil {
				return err
			}
			prior = previous.Config
		}
		if err = work.validateInput(ctx, item, previous); err != nil {
			return err
		}
		if err = applySelection(item.Config, prior); err != nil {
			return err
		}
		if update {
			item.SyncCursor = previous.SyncCursor
			saved, err = work.sources.UpdateSource(ctx, item)
		} else {
			item.SyncCursor = ""
			saved, err = work.sources.CreateSource(ctx, item)
		}
		return err
	})
	return saved, err
}
