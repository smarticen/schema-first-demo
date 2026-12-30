package integration

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	pb "example.com/wiki/api/retrieval/v1"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
)

// A user may log out from another tab while a search is waiting for the
// encoder. The session disappears but the account and membership stay valid.
// The old search, a prepared response and an open media stream must all stop.
func TestSearchStopsAfterSessionLogout(t *testing.T) {
	t.Setenv("WIKI_PG_DSN", "")
	t.Setenv("WIKI_EMBED_URL", "")
	t.Setenv("WIKI_EMBED_MODEL", "")
	s := example(t)
	ctx := t.Context()
	media, _ := testAnimation(t)
	doc := s.source("动画", "边框设置", nil, map[string]string{"asset": media})
	id := doc.ID.String()
	snap, _, err := s.work.Sync(ctx, id, false)
	checkCall(t, err)
	const email = "viewer@example.org"
	_, session, err := s.work.Signup(ctx, email, "Viewer", "temporary test passphrase")
	checkCall(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO members VALUES(?,?,'viewer')`, s.space, email)
	checkCall(t, err)
	req := &retrieve.SearchKnowledgeRequest{SpaceId: s.space, Query: "边框设置"}
	message := (&pb.SearchKnowledgeRequest{SpaceId: s.space, Query: req.Query}).ProtoReflect()
	search, err := s.work.Authenticate(ctx, message, session, "")
	checkCall(t, err)
	initial, err := s.work.SearchKnowledge(search, req)
	checkCall(t, err)
	if len(initial.RawHits) != 1 || initial.RawHits[0].SourceId != id {
		t.Fatal("fixture missing its private raw source", initial)
	}
	checkCall(t, s.work.CheckDelivery(search, message))
	asset, err := s.work.GetRawAsset(search, &retrieve.GetRawAssetRequest{SpaceId: s.space, AssetId: id, Version: snap.Cursor})
	checkCall(t, err)
	link, err := url.Parse(asset.SignedUrl)
	checkCall(t, err)
	stream, err := s.work.AuthorizeDownload(ctx, link.Query(), session, "")
	checkCall(t, err)
	checkCall(t, s.work.CheckDownload(stream, link.Query()))

	loggedOut := make(chan error, 1)
	var once sync.Once
	encoder := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { loggedOut <- s.work.Logout(r.Context(), session) })
		_, _ = w.Write([]byte(`{"vectors":[[1,0]]}`))
	}))
	defer encoder.Close()
	t.Setenv("WIKI_EMBED_URL", encoder.URL)
	t.Setenv("WIKI_EMBED_MODEL", "logout-test")
	response, err := s.work.SearchKnowledge(search, req)
	select {
	case logoutErr := <-loggedOut:
		checkCall(t, logoutErr)
	default:
		t.Fatal("query did not reach the encoder")
	}
	if err == nil || response != nil {
		t.Fatal("search returned after logout", response, err)
	}
	if s.work.CheckDelivery(search, message) == nil {
		t.Fatal("old search response deliverable after logout")
	}
	if s.work.CheckDownload(stream, link.Query()) == nil {
		t.Fatal("download stream still valid after logout")
	}
}
