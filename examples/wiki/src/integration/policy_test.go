package integration

import (
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	khttp "github.com/go-kratos/kratos/v3/transport/http"

	pb "example.com/wiki/api/wiki/v1"
	"example.com/wiki/app/internal/biz"
)

func (l liveTest) checkHTTP(method, path, body, session, bearer string, want int) string {
	l.Helper()
	req, err := http.NewRequestWithContext(l.ctx, method, l.url+path, strings.NewReader(body))
	if err != nil {
		l.Fatal(err)
	}
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "wiki_session", Value: session})
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		l.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != want {
		payload, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
		l.Fatalf("%s %s: got %d, want %d: %s", method, path, res.StatusCode, want, payload)
	}
	for _, cookie := range res.Cookies() {
		if cookie.Name == "wiki_session" {
			if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
				l.Fatal("insecure wiki_session cookie")
			}
			return cookie.Value
		}
	}
	return ""
}

func TestHTTPAccountAccess(t *testing.T) {
	t.Setenv("SMTP_HOST", "")
	t.Setenv("WIKI_DEV_MAIL", "1")
	l, _, _, _ := newLiveTest(t)
	l.checkHTTP("GET", "/v1/auth/me", "", "", "", 401)
	l.checkHTTP("POST", "/v1/auth/logout", "{}", "", "", 401)
	l.checkHTTP("POST", "/v1/auth/change", "{}", "", "", 401)
	secret, next := rand.Text(), rand.Text()
	body := fmt.Sprintf(`{"email":"new@example.org","name":"New","passphrase":%q}`, secret)
	session := l.checkHTTP("POST", "/v1/auth/register", body, "", "", 200)
	l.checkHTTP("GET", "/v1/auth/me", "", session, "", 200)
	l.checkHTTP("POST", "/v1/auth/logout", "{}", session, "", 200)
	l.checkHTTP("GET", "/v1/auth/me", "", session, "", 401)

	login := fmt.Sprintf(`{"email":"new@example.org","passphrase":%q}`, secret)
	session = l.checkHTTP("POST", "/v1/auth/login", login, "", "", 200)
	change := fmt.Sprintf(`{"passphrase":%q,"replacement":%q}`, secret, next)
	l.checkHTTP("POST", "/v1/auth/change", change, session, "", 200)
	l.checkHTTP("GET", "/v1/auth/me", "", session, "", 401)
	l.checkHTTP("POST", "/v1/auth/forgot", `{"email":"new@example.org"}`, "", "", 200)
	letters := biz.LocalLetters()
	if len(letters) == 0 || letters[0].To != "new@example.org" {
		t.Fatal("missing reset link")
	}
	reset := fmt.Sprintf(`{"token":%q,"replacement":%q}`, strings.TrimPrefix(letters[0].Link, "/#reset="), rand.Text())
	l.checkHTTP("POST", "/v1/auth/reset", reset, "", "", 200)
	l.checkHTTP("POST", "/v1/auth/reset", reset, "", "", 400)
}

func TestHTTPScopedMemberAccess(t *testing.T) {
	l, store, owner, editor := newLiveTest(t)
	var other string
	if err := store.db.QueryRowContext(l.ctx, "SELECT space_id FROM members WHERE email='b@example.org' AND role='owner'").Scan(&other); err != nil {
		t.Fatal(err)
	}
	_, agent, err := l.work.Issue(l.ctx, l.space, "reader", []string{"wiki:read"})
	if err != nil {
		t.Fatal(err)
	}
	const save = `{"item":{"kind":"doc","title":"Meeting notes"}}`
	const sync = `{"peer":{"client":"browser"},"mutation":"edit","payload":"AAA="}`
	const manage = `{"email":"b@example.org","action":"role","role":"viewer"}`
	base := "/v1/spaces/" + l.space
	foreign := "/v1/spaces/" + other
	syncPath := "/library/" + l.id + "/sync"
	for _, req := range []struct{ method, path, body string }{
		{"GET", "/members", ""}, {"GET", "/graph", ""}, {"GET", "/library", ""},
		{"POST", "/members", manage}, {"POST", "/library", save}, {"POST", syncPath, sync},
	} {
		l.checkHTTP(req.method, base+req.path, req.body, "", "", 401)
		l.checkHTTP(req.method, foreign+req.path, req.body, owner, "", 403)
		l.checkHTTP(req.method, base+req.path, req.body, owner, agent, 403)
	}
	// A member of both spaces cannot attach one space's document to another.
	l.checkHTTP("POST", foreign+syncPath, sync, editor, "", 404)
	l.checkHTTP("POST", base+"/library", save, editor, "", 200)
	l.checkHTTP("POST", base+syncPath, sync, editor, "", 200)
	l.checkHTTP("POST", base+"/members", manage, editor, "", 403)
	l.checkHTTP("POST", base+"/members", manage, owner, "", 200)
	for _, path := range []string{"/members", "/graph", "/library"} {
		l.checkHTTP("GET", base+path, "", editor, "", 200)
	}
	l.checkHTTP("POST", base+"/library", save, editor, "", 403)
	l.checkHTTP("POST", base+syncPath, sync, editor, "", 403)
}

// Exercise the complete HTTP middleware chain, including the generated
// policies, not only the in-process role checks.
func TestPolicyIdentityAndSpaceIsolation(t *testing.T) {
	l, store, owner, editor := newLiveTest(t)
	var other, page string
	if err := store.db.QueryRowContext(l.ctx, "SELECT space_id FROM members WHERE email='b@example.org' AND role='owner'").Scan(&other); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRowContext(l.ctx, "SELECT id FROM wiki_pages WHERE space_id=? LIMIT 1", l.space).Scan(&page); err != nil {
		t.Fatal(err)
	}
	l.checkHTTP("GET", "/v1/spaces", "", "", "", 401)
	l.checkHTTP("GET", "/v1/spaces", "", owner, "", 200)
	// The generated client must bind {space_id} while retaining the default JSON name spaceId.
	header := http.Header{"Cookie": {"wiki_session=" + owner}}
	items, err := l.client.ListLibrary(l.ctx, &pb.ListLibraryRequest{SpaceId: l.space}, khttp.Header(&header))
	if err != nil || len(items.Items) == 0 {
		t.Fatal(items, err)
	}
	l.checkHTTP("POST", "/v1/spaces", `{"name":"Docs","slug":"docs"}`, owner, "", 200)
	list := "/v1/wiki-pages?space_id="
	l.checkHTTP("GET", list+l.space, "", editor, "", 200)
	l.checkHTTP("GET", list+other, "", owner, "", 403)
	// A caller in both spaces must not be able to point a scoped update
	// at a different space from the one that owns the row.
	l.checkHTTP("PUT", "/v1/wiki-pages/"+page+"?update_mask=title", fmt.Sprintf(`{"id":%q,"space_id":%q,"title":"Wrong"}`, page, other), editor, "", 403)
	_, token, err := l.work.Issue(l.ctx, l.space, "agent", []string{"wiki:read"})
	if err != nil {
		t.Fatal(err)
	}
	l.checkHTTP("GET", list+l.space, "", "", token, 200)
	l.checkHTTP("GET", list+other, "", "", token, 403)
	l.checkHTTP("DELETE", "/v1/wiki-pages/"+page, "", "", token, 403)
	for _, session := range []string{editor, owner} {
		l.checkHTTP("DELETE", "/v1/wiki-pages/"+page, "", session, "", 403)
		l.checkHTTP("PUT", "/v1/wiki-pages/"+page+"?update_mask=title", fmt.Sprintf(`{"id":%q,"space_id":%q,"title":"Overwritten"}`, page, l.space), session, "", 403)
	}
	if _, err = store.db.ExecContext(l.ctx, "DELETE FROM members WHERE space_id=? AND email='b@example.org'", l.space); err != nil {
		t.Fatal(err)
	}
	l.checkHTTP("GET", list+l.space, "", editor, "", 403)
}
