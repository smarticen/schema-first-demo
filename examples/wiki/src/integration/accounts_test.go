package integration

import (
	"crypto/rand"
	"testing"

	"example.com/wiki/app/internal/biz"
)

func TestAccountLifecycle(test *testing.T) {
	store := newTestData(test)
	work := store.work
	ctx := test.Context()
	secret := rand.Text()
	user, token, err := work.Signup(ctx, "member@example.org", "Member", secret)
	if err != nil {
		test.Fatal(err)
	}
	if _, err = work.Session(ctx, token); err != nil {
		test.Fatal(err)
	}
	if err = work.Change(biz.WithUser(ctx, user), secret, rand.Text()); err != nil {
		test.Fatal(err)
	}
	if _, err = work.Session(ctx, token); err == nil {
		test.Fatal("expired session accepted")
	}
}
func TestMembership(test *testing.T) {
	store := newTestData(test)
	ctx := test.Context()
	if err := store.exec(ctx, "INSERT INTO spaces(id,slug,created_at,updated_at) VALUES('test','test','','')"); err != nil {
		test.Fatal(err)
	}
	if err := store.Manage(ctx, "test", "alice", "create", biz.Member{}); err != nil {
		test.Fatal(err)
	}
	if err := store.Invite(biz.WithUser(ctx, biz.Account{Email: "alice"}), "id", "test", "bob", "editor", "digest"); err != nil {
		test.Fatal(err)
	}
	if _, _, err := store.Accept(biz.WithUser(ctx, biz.Account{Email: "alice"}), "digest"); err == nil {
		test.Fatal("wrong invitee")
	}
	if _, _, err := store.Accept(biz.WithUser(ctx, biz.Account{Email: "bob"}), "digest"); err != nil {
		test.Fatal(err)
	}
	if err := store.Manage(ctx, "test", "alice", "transfer", biz.Member{Email: "bob"}); err != nil {
		test.Fatal(err)
	}
	if role, err := store.Role(ctx, "test", "bob"); err != nil || role != "owner" {
		test.Fatal(role, err)
	}
}
