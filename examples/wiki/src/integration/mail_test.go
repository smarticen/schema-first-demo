package integration

import (
	"crypto/rand"
	"net/http"
	"strings"
	"testing"

	"connectrpc.com/connect"
	space "example.com/wiki/api/space/v1"
	"example.com/wiki/app/internal/biz"
)

func TestPasswordReset(test *testing.T) {
	test.Setenv("SMTP_HOST", "")
	test.Setenv("WIKI_DEV_MAIL", "1")
	ctx := test.Context()
	store := newTestData(test)
	work := store.work
	secret := rand.Text()
	user, _, err := work.Signup(ctx, "reset@example.org", "Team", secret)
	if err != nil {
		test.Fatal(err)
	}
	if err = work.SendReset(ctx, user.Email); err != nil {
		test.Fatal(err)
	}
	code := strings.TrimPrefix(biz.LocalLetters()[0].Link, "/#reset=")
	next := rand.Text()
	if err = work.ResetSecret(ctx, code, next); err != nil {
		test.Fatal(err)
	}
	if err = work.ResetSecret(ctx, code, secret); err == nil {
		test.Fatal("reused reset")
	}
	if _, _, err = work.Login(ctx, user.Email, next); err != nil {
		test.Fatal(err)
	}
}
func TestSignupHandbook(test *testing.T) {
	store := newTestData(test)
	work := store.work
	ctx := test.Context()
	if _, _, err := work.Signup(ctx, "field@example.org", "Observer", rand.Text()); err != nil {
		test.Fatal(err)
	}
	var count int
	query := `SELECT count(DISTINCT item.id) FROM wiki_pages page
JOIN library_items item ON page.space_id=item.space_id AND json_extract(page.source_refs,'$[0]')LIKE item.id||'@initial#p%' AND json_array_length(page.source_refs)=CASE WHEN page.page_key='water/3' THEN 11 ELSE 12 END
AND json_array_length(page.entries)=json_array_length(page.source_refs) AND page.schema_id<>''
JOIN publications pub ON pub.page_id=page.id AND pub.source_id=item.id AND pub.cursor='initial'
JOIN search_chunks idx ON idx.space_id=page.space_id AND idx.channel='wiki' AND idx.subject=page.page_key
JOIN library_updates u ON u.item_id=item.id AND length(u.payload)>0
JOIN source_versions v ON v.source_id=item.id AND length(v.content)>0
WHERE instr(page.markdown_body,'(/field/')>0 AND instr(page.markdown_body,'|---|')>0 AND instr(page.markdown_body,'(#original)')>0`
	if store.db.postgres {
		query = strings.NewReplacer("instr(", "strpos(", "json_array_length(page.entries)", "jsonb_array_length(page.entries::jsonb)", "json_array_length(page.source_refs)", "jsonb_array_length(page.source_refs::jsonb)").Replace(query)
	}
	err := store.db.QueryRowContext(ctx, query).Scan(&count)
	if err != nil || count != 15 {
		test.Fatalf("handbook entries %d, error %v", count, err)
	}
}

// The development mailbox must apply the same restrictions to the new
// Connect endpoint as to the HTTP binding. No token can enable it remotely.
func TestDevMailboxConnect(t *testing.T) {
	t.Setenv("WIKI_DEV_MAIL", "1")
	t.Setenv("SMTP_HOST", "")
	l, _, _, _ := newLiveTest(t)
	client := connect.NewClient[space.ListDevLettersRequest, space.ListDevLettersResponse](
		http.DefaultClient, l.url+"/rpc"+space.OperationSpaceServiceListDevLetters,
	)
	read := func(header, forwarded string, want connect.Code) {
		t.Helper()
		req := connect.NewRequest(&space.ListDevLettersRequest{})
		req.Header().Set("X-Wiki-Dev", header)
		if forwarded != "" {
			req.Header().Set("Forwarded", forwarded)
		}
		reply, err := client.CallUnary(l.ctx, req)
		if want == 0 {
			if err != nil || reply.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("mailbox headers or response: %v", err)
			}
		} else if connect.CodeOf(err) != want {
			t.Fatalf("mailbox status: got %v, want %v", err, want)
		}
	}
	read("local", "", 0)
	read("", "", connect.CodeNotFound)
	read("local", "for=192.0.2.1", connect.CodeNotFound)
	t.Setenv("WIKI_DEV_MAIL", "0")
	read("local", "", connect.CodeNotFound)
}
