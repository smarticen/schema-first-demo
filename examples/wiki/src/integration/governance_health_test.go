package integration

import (
	"strings"
	"testing"
	"time"

	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

func (s scenario) findings(kind string) []*meta.GovernanceIssue {
	s.Helper()
	var out []*meta.GovernanceIssue
	for _, item := range s.inspect().Issues {
		if item.Kind == kind {
			out = append(out, item)
		}
	}
	return out
}

func TestGovernanceCurrentFactConflicts(t *testing.T) {
	s := example(t)
	typ := switchType(s)
	yes := s.source("打印", factBlock(switchClaim("$page", "稳定", "开")), typ, nil)
	s.refresh("succeeded")
	page := s.read("settings/打印.md")
	no := s.source("答疑", factBlock(switchClaim(page.TopicId, "稳定", "关")+","+switchClaim(page.TopicId, "体验", "关")), nil, nil)
	_, _, err := s.work.Sync(t.Context(), no.ID.String(), false)
	checkCall(t, err)
	issues := s.findings("conflict")
	if len(issues) != 1 || issues[0].PageKey != page.PageKey || issues[0].SchemaId != typ.ID.String() ||
		!strings.Contains(issues[0].Detail, "稳定") || !strings.Contains(issues[0].Detail, "开关状态") ||
		strings.Contains(issues[0].Detail, "体验") || len(issues[0].Evidence) != 2 {
		t.Fatalf("wrong current conflict: %s", jsonString(issues))
	}
	for _, id := range []string{yes.ID.String(), no.ID.String()} {
		if !strings.Contains(strings.Join(issues[0].Evidence, " "), id+"@") {
			t.Fatal("missing side", id)
		}
	}
	checkCall(t, s.work.DeleteSource(t.Context(), no.ID))
	if issues = s.findings("conflict"); len(issues) != 0 {
		t.Fatal("withdrawn rival still reported", issues)
	}
}

func TestGovernanceCurrentInputFailures(t *testing.T) {
	s := example(t)
	ctx := t.Context()
	bad := s.source("原稿", "只有正文", nil, nil)
	_, err := s.db.ExecContext(ctx, `UPDATE sources SET config=json_set(config,'$.content','') WHERE id=?`, bad.ID.String())
	checkCall(t, err)
	if _, _, err = s.work.Sync(ctx, bad.ID.String(), false); err == nil {
		t.Fatal("expected rejected observation")
	}
	issues := s.findings("source_sync_failed")
	if len(issues) != 1 || issues[0].SourceId != bad.ID.String() || !strings.Contains(issues[0].Detail, "请导入来源正文") {
		t.Fatal(issues)
	}
	_, err = s.db.ExecContext(ctx, `UPDATE sources SET config=json_set(config,'$.content','已修订') WHERE id=?`, bad.ID.String())
	checkCall(t, err)
	_, _, err = s.work.Sync(ctx, bad.ID.String(), false)
	checkCall(t, err)
	if issues = s.findings("source_sync_failed"); len(issues) != 0 {
		t.Fatal("recovery must clear the diagnostic", issues)
	}
	raw := s.source("损坏的声明", factBlock("{"), nil, nil)
	snap, _, err := s.work.Sync(ctx, raw.ID.String(), false)
	checkCall(t, err)
	issues = s.findings("parse_error")
	if len(issues) != 1 || issues[0].SourceId != raw.ID.String() || len(issues[0].Evidence) != 1 ||
		issues[0].Evidence[0] != raw.ID.String()+"@"+snap.Cursor || strings.Contains(issues[0].Detail, "metadata =") {
		t.Fatal(issues)
	}
	checkCall(t, s.work.DeleteSource(ctx, raw.ID))
	if issues = s.findings("parse_error"); len(issues) != 0 {
		t.Fatal("withdrawn malformed document", issues)
	}
}

func TestGovernanceStaleCurrentPages(t *testing.T) {
	s := example(t)
	t.Setenv("WIKI_STALE_DAYS", "10")
	typ := switchType(s)
	s.source("旧内容", "应当复查", typ, nil)
	s.source("已归档", "不应当提示", typ, nil)
	s.source("已撤回", "不应当提示", typ, nil)
	s.source("新内容", "刚刚编译", typ, nil)
	s.refresh("succeeded")
	date := time.Now().UTC().AddDate(0, 0, -12).Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(t.Context(), `UPDATE wiki_pages SET updated_at=?,archived=title='已归档',status=title<>'已撤回' WHERE space_id=? AND title<>'新内容'`, date, s.space)
	checkCall(t, err)
	issues := s.findings("stale")
	if len(issues) != 1 || issues[0].PageKey != "settings/旧内容.md" || !strings.Contains(issues[0].Detail, "10 天") {
		t.Fatal(jsonString(issues))
	}
	t.Setenv("WIKI_STALE_DAYS", "invalid")
	if issues = s.findings("stale"); len(issues) > 0 {
		t.Fatal("invalid threshold must restore default", issues)
	}
}
