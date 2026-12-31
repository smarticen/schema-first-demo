package integration

import (
	"encoding/json"
	"strings"
	"testing"

	"example.com/wiki/internal/agent"
	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	retrieval "example.com/wiki/internal/domain/contracts/retrieval"
	space "example.com/wiki/internal/domain/contracts/space"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestGeneratedMCPRoundTrip(t *testing.T) {
	l, f, _, _ := newLiveTest(t)
	media, _ := testAnimation(t)
	doc, err := f.deps.Source.CreateSource(l.ctx, &domain.Source{SpaceId: l.space, Name: "报表", SourceType: "markdown", Config: map[string]string{"content": "查看故障 ERR_921", "asset": media}})
	checkCall(t, err)
	id := doc.ID.String()
	snap, _, err := l.work.Sync(l.ctx, id, false)
	checkCall(t, err)
	tid, token, err := l.work.Issue(l.ctx, l.space, "客服读者", []string{"retrieval:read", "wiki:read"})
	checkCall(t, err)
	cs := l.mcp(l.space, token)
	list, err := cs.ListTools(l.ctx, nil)
	checkCall(t, err)
	if len(list.Tools) != 6 {
		t.Fatal(list)
	}
	for _, tool := range list.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Fatal(tool)
		}
		schema := jsonString(tool.InputSchema)
		if strings.Contains(schema, "space_id") || strings.Contains(schema, "spaceId") {
			t.Fatalf("bound scope exposed in %s", tool.Name)
		}
		if tool.Name == "wiki_search" && (!strings.Contains(schema, `"question_id"`) || !strings.Contains(schema, `"axes"`)) {
			t.Fatalf("missing nested selector: %s", schema)
		}
	}
	for _, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"wiki_list_pages", map[string]any{"include_recent": true}, "天空观察"},
		{"wiki_read_page", map[string]any{"page_key": "sky/1"}, "月相记录方法"},
		{"wiki_search", map[string]any{"query": "ERR_921", "top_k": 2}, "raw_hits"},
		{"raw_read_source", map[string]any{"source_id": id, "anchor": "p1", "version": snap.Cursor}, "查看故障"},
		{"raw_get_file", map[string]any{"file_id": id, "version": snap.Cursor}, "download_url"},
		{"raw_get_asset", map[string]any{"asset_id": id, "version": snap.Cursor}, "poster_url"},
	} {
		reply, err := cs.CallTool(l.ctx, &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
		checkCall(t, err)
		if len(reply.Content) != 1 {
			t.Fatal(reply)
		}
		text := reply.Content[0].(*mcp.TextContent).Text
		if reply.IsError || !strings.Contains(text, tc.want) || strings.Contains(text, token) {
			t.Fatalf("%s: %.240s", tc.name, text)
		}
	}
	checkError := func(args map[string]any) {
		t.Helper()
		reply, err := cs.CallTool(l.ctx, &mcp.CallToolParams{Name: "wiki_list_pages", Arguments: args})
		if err == nil && !reply.IsError {
			t.Fatal("unscoped or revoked MCP grant accepted")
		}
	}
	checkError(map[string]any{"space_id": "override"})
	checkError(map[string]any{"space_id": ""})
	checkError(map[string]any{"spaceId": nil})
	checkError(map[string]any{"spaceId": "override"})
	checkError(map[string]any{"unknown_option": true})
	_, err = l.work.RevokeAgentToken(l.ctx, &space.RevokeAgentTokenRequest{SpaceId: l.space, TokenId: tid})
	checkCall(t, err)
	checkError(map[string]any{})
}

func (l liveTest) mcp(target, token string) *mcp.ClientSession {
	t := l.T
	t.Helper()
	srv, err := agent.New(l.url, target, token)
	checkCall(t, err)
	client := mcp.NewClient(&mcp.Implementation{Name: "integration", Version: "1"}, nil)
	a, b := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(l.ctx, a, nil)
	checkCall(t, err)
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := client.Connect(l.ctx, b, nil)
	checkCall(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func (l liveTest) callOutput(cs *mcp.ClientSession, name string, args map[string]any) []byte {
	l.Helper()
	reply, err := cs.CallTool(l.ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	checkCall(l.T, err)
	if reply.IsError || len(reply.Content) != 1 || reply.StructuredContent == nil {
		l.Fatalf("invalid %s response %v", name, reply)
	}
	raw := []byte(reply.Content[0].(*mcp.TextContent).Text)
	var content any
	checkCall(l.T, json.Unmarshal(raw, &content))
	if jsonString(content) != jsonString(reply.StructuredContent) {
		l.Fatalf("MCP plain text and structured output diverge for %s", name)
	}
	return raw
}

func assertPageDecision(t *testing.T, entries []*wiki.KnowledgeEntry, status, value string) {
	t.Helper()
	var facts []*wiki.FactDecision
	for _, e := range entries {
		facts = append(facts, e.Facts...)
	}
	if len(facts) != 1 || facts[0].Status != status || facts[0].Value != value {
		t.Fatalf("expected one %s %q decision, got %s", status, value, jsonString(facts))
	}
}

func (s scenario) checkPageDelivery(key, status, value string) {
	s.Helper()
	page := s.read(key)
	assertPageDecision(s.T, page.Entries, status, value)
	id := uuid.MustParse(page.Id)
	p, err := s.getWikiPage(s.Context(), id)
	checkCall(s.T, err)
	pages, err := s.listWikiPages(s.Context(), aipquery.ListScope("space_id", s.space))
	checkCall(s.T, err)
	found := 0
	for _, item := range append(pages, p) {
		if item.ID != id {
			continue
		}
		found++
		var entries []*wiki.KnowledgeEntry
		checkCall(s.T, json.Unmarshal(item.Entries, &entries))
		assertPageDecision(s.T, entries, status, value)
	}
	if found != 2 {
		s.Fatalf("missing subject %s in by-ID or list response", id)
	}
	original, err := s.deps.WikiPage.GetWikiPage(s.Context(), id)
	checkCall(s.T, err)
	if strings.Contains(string(original.Entries), `"facts":`) {
		s.Fatal("stored a delivery decision as a new source of truth")
	}
}

func TestMCPResolvesWholeSpace(t *testing.T) {
	l, f, _, _ := newLiveTest(t)
	withPublisher(t, f)
	target, err := f.deps.Space.CreateSpace(l.ctx, &domain.Space{Name: "MCP Support", Slug: "mcp-support"})
	checkCall(t, err)
	s := scenario{t, f, target.ID.String()}
	_, source, id := s.textQuestion()
	_, token, err := s.work.Issue(l.ctx, s.space, "助手", []string{"retrieval:read", "wiki:read"})
	checkCall(t, err)
	client := l.mcp(s.space, token)
	key := "settings/打印.md"
	check := func(status, value string) {
		t.Helper()
		s.checkPageDelivery(key, status, value)
		page := l.callOutput(client, "wiki_read_page", map[string]any{"page_key": key})
		var parsed struct {
			Entries []*wiki.KnowledgeEntry `json:"entries"`
		}
		checkCall(t, json.Unmarshal(page, &parsed))
		assertPageDecision(t, parsed.Entries, status, value)
		raw := l.callOutput(client, "wiki_search", map[string]any{"fact": switchRequest(id, "R2").Fact, "top_k": 1, "source_id": source.ID.String()})
		var result struct {
			Decision *retrieval.FactDecision `json:"decision"`
		}
		checkCall(t, json.Unmarshal(raw, &result))
		d := result.Decision
		if d == nil || d.Status != status || d.Value != value || (status == "certain") != (len(d.Evidence) > 0) {
			t.Fatalf("MCP filtered answer diverged: %s", raw)
		}
	}
	check("certain", "开")
	rival := s.source("补充", factBlock(switchClaim(id, "R2", "关")), nil, nil)
	_, _, err = s.work.Sync(l.ctx, rival.ID.String(), false)
	checkCall(t, err)
	check("conflict", "")
	checkCall(t, s.deleteSource(l.ctx, rival.ID))
	check("certain", "开")
}
