package sfpolicy

import "google.golang.org/protobuf/compiler/protogen"

// singleflight.Do cannot cancel a waiter. DoChan can, but normally executes fn
// in another goroutine where Kratos recovery doesn't apply and transport state
// may outlive the request. Elect a leader with DoChan and run the actual
// handler synchronously on that leader's request goroutine.
func emitPolicyFlight(g *protogen.GeneratedFile, svc string) {
	ctx := protogen.GoImportPath("context")
	group := protogen.GoImportPath("golang.org/x/sync/singleflight")
	kerrors := protogen.GoImportPath("github.com/go-kratos/kratos/v3/errors")
	g.P("// Waiters can cancel independently. The leader owns its request until fn returns.")
	g.P("func policyFlight", svc, "(ctx ", ctx.Ident("Context"), ", group *", group.Ident("Group"), ", key string, fn func() (any,error)) (any,error) {")
	g.P("if err:=ctx.Err(); err!=nil {return nil,err}")
	g.P("selected, finished := make(chan struct{}),make(chan struct{})")
	g.P("var value any")
	g.P("var err error")
	g.P("result := group.DoChan(key, func() (any,error) {")
	g.P("close(selected)")
	g.P("<-finished")
	g.P("return value, err")
	g.P("})")
	g.P("select {")
	g.P("case <-ctx.Done():")
	g.P("err=ctx.Err()")
	g.P("close(finished)")
	g.P("return nil,err")
	g.P("case r:=<-result:")
	g.P("if cause:=ctx.Err(); cause!=nil {return nil,cause}")
	g.P("return r.Val,r.Err")
	g.P("case <-selected:")
	g.P("func() {")
	g.P("defer func(){")
	g.P("if cause:=recover();cause!=nil{")
	g.P("err=", kerrors.Ident("InternalServer"), "(\"INTERNAL\",\"request failed\")")
	g.P("close(finished)")
	g.P("<-result")
	g.P("panic(cause)")
	g.P("}")
	g.P("close(finished)")
	g.P("}()")
	g.P("if err=ctx.Err(); err==nil {value,err=fn()}")
	g.P("}()")
	g.P("<-result")
	g.P("return value,err")
	g.P("}")
	g.P("}")
	g.P()
}
