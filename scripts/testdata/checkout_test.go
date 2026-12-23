package checkout

import (
	"context"
	"database/sql"
	"errors"
	"example.com/shop/backend/internal/biz/ledger"
	"example.com/shop/backend/internal/biz/stock"
	spb "example.com/shop/backend/internal/modules/stock/v1"
	"example.com/shop/backend/internal/txscope"
	db "example.com/shop/gen/go/db"
	pb "example.com/shop/gen/go/proto/checkout/v1"
	"fmt"
	_ "modernc.org/sqlite"
	"path/filepath"
	"testing"
)

func TestBoundary(t *testing.T) {
	pool, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "store.db")+"?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec("CREATE TABLE ledger(id TEXT PRIMARY KEY);CREATE TABLE stock(id TEXT PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	l := ledger.NewUseCase(pool, &ledger.Biz{})
	s := stock.NewUseCase(pool, &stock.Biz{})
	u := NewUseCase(pool, &Biz{LedgerService: l, StockService: s})
	call := func(id string) error { _, err := u.RunCheckout(ctx, &pb.RunCheckoutRequest{Value: id}); return err }
	counts := func(label string, want int) {
		var a, b int
		if err := pool.QueryRow("SELECT (SELECT count(*) FROM ledger),(SELECT count(*) FROM stock)").Scan(&a, &b); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s ledger=%d stock=%d", label, a, b)
		if a != want || b != want {
			t.FailNow()
		}
	}
	if _, err := s.RunStock(ctx, &spb.RunStockRequest{}); !errors.Is(err, txscope.ErrScope) {
		t.Fatal(err)
	}
	if err := call("fail"); err == nil || err.Error() != "forced after both writes" {
		t.Fatal(err)
	}
	counts("rollback", 0)
	func() {
		defer func() {
			if recover() != "after both writes" {
				t.Fatal("panic lost")
			}
		}()
		_ = call("panic")
	}()
	counts("panic", 0)
	c, cancel := context.WithCancel(ctx)
	_, err = txscope.Required(c, pool, func(scope *txscope.Scope, q db.Querier) (*pb.RunCheckoutResponse, error) {
		r, e := u.RunCheckoutWithTx(c, scope, &pb.RunCheckoutRequest{Value: "cancel"})
		if e != nil {
			t.Fatal(e)
		}
		cancel()
		return r, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	counts("cancel", 0)
	if err := call("ok"); err != nil {
		t.Fatal(err)
	}
	counts("commit", 1)
	const n = 6
	scopes := make(chan *txscope.Scope, n)
	done := make(chan error, n)
	start := make(chan struct{})
	for i := range n {
		go func() {
			_, e := txscope.Required(ctx, pool, func(scope *txscope.Scope, q db.Querier) (*pb.RunCheckoutResponse, error) {
				scopes <- scope
				<-start
				return u.RunCheckoutWithTx(ctx, scope, &pb.RunCheckoutRequest{Value: fmt.Sprint(i)})
			})
			done <- e
		}()
	}
	seen := map[*txscope.Scope]bool{}
	for range n {
		select {
		case scope := <-scopes:
			seen[scope] = true
		case e := <-done:
			t.Fatal(e)
		}
	}
	close(start)
	for range n {
		if e := <-done; e != nil {
			t.Fatal(e)
		}
	}
	if len(seen) != n {
		t.Fatal("shared concurrent scope")
	}
	counts("concurrent", n+1)
	// Deferred constraints let both INSERTs succeed and only COMMIT fail.
	if _, err := pool.Exec("CREATE TABLE parent(id TEXT PRIMARY KEY); CREATE TABLE deferred(id TEXT REFERENCES parent(id) DEFERRABLE INITIALLY DEFERRED); CREATE TRIGGER fail_commit AFTER INSERT ON stock BEGIN INSERT INTO deferred VALUES(new.id); END"); err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	if r, e := u.RunCheckout(ctx, &pb.RunCheckoutRequest{Value: "deferred"}); e == nil || r != nil {
		t.Fatal("commit failure lost")
	} else {
		t.Log(e)
	}
	counts("commit failure", n+1)
}
