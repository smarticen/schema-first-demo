package sfpolicy

import "google.golang.org/protobuf/compiler/protogen"

// The pending and completed entries share one lock. Only completed responses
// can be evicted. The owner runs on its request goroutine, under Kratos recovery.
func emitIdempotencyStore(g *protogen.GeneratedFile) {
	t := protogen.GoImportPath("time")
	lru := protogen.GoImportPath("github.com/hashicorp/golang-lru/v2/simplelru")
	g.P("maxIdem := cfg.MaxIdempotencyItems")
	g.P("if maxIdem <= 0 { maxIdem = 4096 }")
	g.P("maxPending := cfg.MaxPendingWrites")
	g.P("if maxPending <= 0 { maxPending = 1024 }")
	g.P("idemTTL := cfg.IdempotencyTTL")
	g.P("if idemTTL <= 0 { idemTTL = 24 * ", t.Ident("Hour"), " }")
	g.P("type replayEntry struct { hash string; done chan struct{}; val any; err error; exp ", t.Ident("Time"), " }")
	g.P("var idemMu ", protogen.GoImportPath("sync").Ident("Mutex"))
	g.P("pending := make(map[string]*replayEntry)")
	g.P("idemStore, _ := ", lru.Ident("NewLRU"), "[string,*replayEntry](maxIdem,nil)")
}

// Unlike a read flight, a write must reject a conflicting input immediately,
// even when the original call is still in progress and will eventually fail.
func emitIdempotentCall(g *protogen.GeneratedFile, svc string) {
	now := protogen.GoImportPath("time").Ident("Now")
	sprintf := protogen.GoImportPath("fmt").Ident("Sprintf")
	kerrors := protogen.GoImportPath("github.com/go-kratos/kratos/v3/errors")
	proto := protogen.GoImportPath("google.golang.org/protobuf/proto")
	g.P("var owner *replayEntry")
	g.P("if hdr:=tr.RequestHeader().Get(\"Idempotency-Key\"); policy.Idempotent && hdr!=\"\" {")
	g.P("if len(hdr)>256 {return nil,", kerrors.Ident("BadRequest"), "(\"INVALID_IDEMPOTENCY_KEY\",\"idempotency key exceeds 256 bytes\")}")
	g.P("key:=", sprintf, "(\"%q/%q/%q\",tr.Operation(),principal.ID,hdr)")
	g.P("hash:=requestHash", svc, "(req)")
	g.P("if hash==\"\" {return nil,", kerrors.Ident("BadRequest"), "(\"INVALID_REQUEST\",\"cannot fingerprint request\")}")
	g.P("idemMu.Lock()")
	g.P("entry := pending[key]")
	g.P("if entry == nil {")
	g.P("if cached,ok:=idemStore.Get(key); ok && ", now, "().Before(cached.exp) { entry=cached }")
	g.P("}")
	g.P("if entry == nil {")
	g.P("if len(pending) >= maxPending {")
	g.P("idemMu.Unlock()")
	g.P("return nil,", kerrors.Ident("TooManyRequests"), "(\"SERVER_BUSY\",\"server busy\")")
	g.P("}")
	g.P("owner=&replayEntry{hash:hash, done:make(chan struct{})}")
	g.P("pending[key]=owner")
	g.P("}")
	g.P("idemMu.Unlock()")
	g.P("if entry != nil {")
	g.P("if entry.hash!=hash {return nil,", kerrors.Ident("Conflict"), "(\"IDEMPOTENCY_CONFLICT\",\"idempotency key used for a different request\")}")
	g.P("select {case <-ctx.Done(): return nil,ctx.Err(); case <-entry.done:}")
	g.P("if entry.err!=nil {return nil,entry.err}")
	g.P("tr.ReplyHeader().Set(\"X-Idempotency-Replay\",\"true\")")
	g.P("if m,ok:=entry.val.(", proto.Ident("Message"), ");ok {return ", proto.Ident("Clone"), "(m),nil}")
	g.P("return entry.val,nil")
	g.P("}")
	g.P("defer func(){")
	g.P("// A panic propagates to recovery. Do not expose it to waiting callers.")
	g.P("if owner.err == nil && owner.exp.IsZero() { owner.err=", kerrors.Ident("InternalServer"), "(\"INTERNAL\",\"request failed\") }")
	g.P("idemMu.Lock()")
	g.P("delete(pending,key)")
	g.P("if owner.err == nil { idemStore.Add(key,owner) }")
	g.P("idemMu.Unlock()")
	g.P("close(owner.done)")
	g.P("}()")
	g.P("if owner.err=ctx.Err();owner.err!=nil {return nil,owner.err}")
	g.P("}")
}

// Publish a private copy only after invalidating any cached reads. A cancelled
// caller cannot undo a successful write, so replay stays available.
func emitIdempotentResult(g *protogen.GeneratedFile) {
	proto := protogen.GoImportPath("google.golang.org/protobuf/proto")
	g.P("if owner != nil {")
	g.P("owner.err = err")
	g.P("if err == nil {")
	g.P("owner.val=res")
	g.P("if m,ok:=res.(", proto.Ident("Message"), "); ok { owner.val=", proto.Ident("Clone"), "(m) }")
	g.P("owner.exp=", protogen.GoImportPath("time").Ident("Now"), "().Add(idemTTL)")
	g.P("}")
	g.P("}")
}
