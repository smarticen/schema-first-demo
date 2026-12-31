package biz

import (
	"context"
	"strings"

	"example.com/wiki/internal/domain"
	source "example.com/wiki/internal/domain/contracts/source"
	"example.com/wiki/internal/wikirules"
	"example.com/wiki/internal/connector"
	"github.com/samber/lo"
)

func isSystemField(name string) bool {
	switch name {
	case "content", "asset", "url", "schema_id", "event_id", "topic", "paused", "asset_anchor", "scopes":
		return true
	}
	return strings.HasPrefix(name, "@")
}
func (work *Workspace) validateInput(ctx context.Context, source, previous *domain.Source) error {
	if wikirules.IsOriginalSource(source.SourceType) {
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
		_, err := parseAttributes(raw)
		return err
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

func (work *Workspace) BeforeCreateSource(ctx context.Context, item *domain.Source) error {
	return work.prepareSource(ctx, item, false)
}

func (work *Workspace) BeforeUpdateSource(ctx context.Context, item *domain.Source) error {
	return work.prepareSource(ctx, item, true)
}

func (work *Workspace) prepareSource(ctx context.Context, item *domain.Source, update bool) error {
	if item == nil {
		return domain.ErrSourceInvalidArgument
	}
	var previous *domain.Source
	if update {
		var err error
		if previous, err = work.editableSource(ctx, item); err != nil {
			return err
		}
	}
	if err := work.validateInput(ctx, item, previous); err != nil {
		return err
	}
	old := lo.FromPtr(previous)
	if err := applySelection(item.Config, old.Config); err != nil {
		return err
	}
	item.SyncCursor = old.SyncCursor
	return nil
}

func (work *Workspace) editableSource(ctx context.Context, item *domain.Source) (*domain.Source, error) {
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
