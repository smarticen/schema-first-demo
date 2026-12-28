package integration

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/types/known/fieldmaskpb"

	schema "example.com/wiki/api/metaschema/v1"
	source "example.com/wiki/api/source/v1"
	space "example.com/wiki/api/space/v1"
	wiki "example.com/wiki/api/wiki/v1"
	"example.com/wiki/app/internal/biz"
	"example.com/wiki/internal/service"
)

// Use the generated services so an omitted override in the bindings cannot
// silently bypass the application's ownership or validation rules.
func TestSpaceOverrides(t *testing.T) {
	f := newTestData(t)
	spaces := service.NewSpaceService(f.deps.Space, f.work)
	ctx := biz.WithUser(t.Context(), biz.Account{Email: "owner@example.org"})
	item, err := spaces.CreateSpace(ctx, &space.CreateSpaceRequest{
		Space: &space.Space{Name: "Notes", Slug: "notes", RefreshSchedule: "manual"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if role, err := f.work.Role(ctx, item.Id); err != nil || role != "owner" {
		t.Fatalf("creator role = %q, err = %v", role, err)
	}
	other := biz.WithUser(t.Context(), biz.Account{Email: "other@example.org"})
	if list, err := f.work.Spaces(other); err != nil || len(list) != 0 {
		t.Fatalf("nonmember sees %v, err = %v", list, err)
	}
	req := &space.UpdateSpaceRequest{
		Space:      &space.Space{Id: item.Id, Version: item.Version, RefreshSchedule: "not-a-schedule"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"refresh_schedule"}},
	}
	if _, err := spaces.UpdateSpace(ctx, req); err == nil {
		t.Fatal("invalid schedule accepted")
	}
	req.Space.RefreshSchedule = "0 * * * *"
	if updated, err := spaces.UpdateSpace(ctx, req); err != nil || updated.RefreshSchedule != req.Space.RefreshSchedule {
		t.Fatalf("schedule update = %v, err = %v", updated, err)
	}
}

func TestServerOwnedCitationFields(t *testing.T) {
	f := newTestData(t)
	ctx := biz.WithUser(t.Context(), biz.Account{Email: "owner@example.org"})
	spaces := service.NewSpaceService(f.deps.Space, f.work)
	sources := service.NewSourceService(f.deps.Source, f.work)
	pages := service.NewWikiService(f.deps.WikiPage, f.work)
	parent, err := spaces.CreateSpace(ctx, &space.CreateSpaceRequest{Space: &space.Space{Name: "Docs", Slug: "docs"}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sources.CreateSource(ctx, &source.CreateSourceRequest{Source: &source.Source{
		SpaceId: parent.Id, Name: "Notes", Config: map[string]string{"content": "First\n\nSecond"}, SyncCursor: "client",
	}})
	if err != nil || raw.SyncCursor != "" {
		t.Fatalf("client supplied a sync cursor: %v, %v", raw, err)
	}
	snap, _, err := f.work.Sync(ctx, raw.Id, false)
	if err != nil || snap.Cursor == "" {
		t.Fatalf("sync failed: %v", err)
	}
	raw.Name = "Revised"
	raw.SyncCursor = "client"
	updated, err := sources.UpdateSource(ctx, &source.UpdateSourceRequest{
		Source: raw, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"*"}},
	})
	if err != nil || updated.Name != raw.Name || updated.SyncCursor != snap.Cursor {
		t.Fatalf("wildcard update lost the stored cursor: %v, %v", updated, err)
	}
	ref := raw.Id + "@" + snap.Cursor
	page, err := pages.CreateWikiPage(ctx, &wiki.CreateWikiPageRequest{WikiPage: &wiki.WikiPage{
		SpaceId: parent.Id, Title: "Notes", PageKey: "notes", MarkdownBody: "First", SourceRefs: []string{ref},
	}})
	if err != nil {
		t.Fatal(err)
	}
	// A sparse edit must match the original snapshot even if the client omits the citations.
	req := &wiki.UpdateWikiPageRequest{
		WikiPage:   &wiki.WikiPage{Id: page.Id, Version: page.Version, MarkdownBody: "Missing", Summary: "client"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"markdown_body", "summary"}},
	}
	if _, err := pages.UpdateWikiPage(ctx, req); err == nil {
		t.Fatal("accepted an uncited paragraph")
	}
	req.WikiPage.MarkdownBody = "Second"
	saved, err := pages.UpdateWikiPage(ctx, req)
	if err != nil || saved.Summary != "Second" || !slices.Equal(saved.SourceRefs, []string{ref + "#p2"}) {
		t.Fatalf("missing derived summary or citation: %v, %v", saved, err)
	}
}

func TestBlueprintOverrides(t *testing.T) {
	f := newTestData(t)
	ctx := biz.WithUser(t.Context(), biz.Account{Email: "owner@example.org"})
	spaces := service.NewSpaceService(f.deps.Space, f.work)
	schemas := service.NewMetaSchemaService(f.deps.MetaSchema, f.work)
	createSpace := func(slug string) string {
		t.Helper()
		item, err := spaces.CreateSpace(ctx, &space.CreateSpaceRequest{Space: &space.Space{Slug: slug, Name: slug}})
		if err != nil {
			t.Fatal(err)
		}
		return item.Id
	}
	first, second := createSpace("first"), createSpace("second")
	target, err := schemas.CreateMetaSchema(ctx, &schema.CreateMetaSchemaRequest{
		MetaSchema: &schema.MetaSchema{SpaceId: first, SchemaKey: "plants", Title: "Plants"},
	})
	if err != nil || target.Kind != "entity" || target.InstancePolicy != "free" {
		t.Fatalf("blueprint defaults = %v, err = %v", target, err)
	}
	req := &schema.CreateMetaSchemaRequest{MetaSchema: &schema.MetaSchema{
		SpaceId: second, SchemaKey: "notes", Title: "Notes",
		Properties: []*schema.PropertyDef{{Key: "plant", ValueType: "relation", TargetType: target.Id}},
	}}
	if _, err := schemas.CreateMetaSchema(ctx, req); err == nil {
		t.Fatal("cross-space relation accepted")
	}
	req.MetaSchema.SpaceId = first
	if _, err := schemas.CreateMetaSchema(ctx, req); err != nil {
		t.Fatal(err)
	}
	if _, err := schemas.DeleteMetaSchema(ctx, &schema.DeleteMetaSchemaRequest{Id: target.Id}); err == nil {
		t.Fatal("referenced schema deleted")
	}
}
