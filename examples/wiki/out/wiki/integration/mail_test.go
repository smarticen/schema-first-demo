package integration

import (
	"crypto/rand"
	"example.com/wiki/internal/biz"
	"strings"
	"testing"
)

func TestPasswordReset(test *testing.T) {
	test.Setenv("SMTP_HOST", "")
	test.Setenv("WIKI_DEV_MAIL", "1")
	ctx := test.Context()
	store := newTestData(test)
	work := biz.NewWorkspace(store, nil, nil, nil, nil, nil, nil)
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
	work := biz.NewWorkspace(store, nil, nil, nil, nil, nil, nil)
	ctx := test.Context()
	if _, _, err := work.Signup(ctx, "field@example.org", "Observer", rand.Text()); err != nil {
		test.Fatal(err)
	}
	var count int
	err := store.db.QueryRowContext(ctx, `SELECT count(DISTINCT item.id) FROM wiki_pages page
JOIN library_items item ON page.space_id=item.space_id AND json_extract(page.source_refs,'$[0]')LIKE item.id||'@initial#p%' AND json_array_length(page.source_refs)=12
JOIN library_updates u ON u.item_id=item.id AND length(u.payload)>0
JOIN source_versions v ON v.source_id=item.id AND length(v.content)>0
WHERE instr(page.markdown_body,'(/field/')>0 AND instr(page.markdown_body,'|---|')>0 AND instr(page.markdown_body,'(#original)')>0`).Scan(&count)
	if err != nil || count != 15 {
		test.Fatalf("handbook entries %d, error %v", count, err)
	}
}
