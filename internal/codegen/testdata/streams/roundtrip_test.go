package service

import (
	"context"
	pb "example.com/demo/api/stream/v1"
	"example.com/demo/internal/biz"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"io"
	"net"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSession(t *testing.T) {
	ctx := t.Context()
	state := &biz.SessionState{Token: "before"}
	request := biz.WithSession(ctx, state)
	session := biz.Session(request)
	if biz.Session(ctx) != nil || session != state {
		t.Fatal("session must be scoped to the current request")
	}
	session.Token, session.Changed = "after", true
	if !state.Changed || state.Token != "after" {
		t.Fatal("session changes did not reach the response writer")
	}
}

func TestRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	listener := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	defer srv.Stop()
	pb.RegisterFeedServiceServer(srv, NewFeedService(nil, &biz.FeedHandler{}))
	go srv.Serve(listener)
	conn, err := grpc.NewClient("passthrough:///feed", grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := pb.NewFeedServiceClient(conn)
	a := &pb.Frame{Sequence: proto.Int64(0), Payload: &pb.Frame_Text{}, Flags: map[bool]pb.Level{false: pb.Level_HIGH}, Blobs: map[string][]byte{"x": {1, 2}}, Children: map[int64]*pb.Frame{42: {Payload: &pb.Frame_Level{}}}}
	b := &pb.Frame{Payload: &pb.Frame_Nested{Nested: &pb.Frame{Payload: &pb.Frame_Raw{Raw: []byte{}}}}}
	check := func(want *pb.Frame) func(*pb.Frame, error) {
		return func(got *pb.Frame, err error) {
			t.Helper()
			if err != nil || !proto.Equal(want, got) {
				t.Fatalf("want %v, got %v, %v", want, got, err)
			}
		}
	}
	check(a)(client.Echo(ctx, a))
	if _, err = client.Echo(ctx, &pb.Frame{Payload: &pb.Frame_Text{Text: "invalid"}}); err == nil {
		t.Fatal("multiple oneof alternatives accepted")
	}
	watch, err := client.Watch(ctx, b)
	if err != nil {
		t.Fatal(err)
	}
	check(b)(watch.Recv())
	check(b)(watch.Recv())
	if _, err = watch.Recv(); err != io.EOF {
		t.Fatal(err)
	}
	upload, err := client.Upload(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []*pb.Frame{a, b} {
		if err = upload.Send(f); err != nil {
			t.Fatal(err)
		}
	}
	check(b)(upload.CloseAndRecv())
	chat, err := client.Chat(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []*pb.Frame{a, b} {
		if err = chat.Send(f); err != nil {
			t.Fatal(err)
		}
		check(f)(chat.Recv())
	}
	if err = chat.CloseSend(); err != nil {
		t.Fatal(err)
	}
	if _, err = chat.Recv(); err != io.EOF {
		t.Fatal(err)
	}
}
func TestKratosHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	server := khttp.NewServer()
	pb.RegisterFeedServiceHTTPServer(server, NewFeedService(nil, &biz.FeedHandler{}))
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	transport, err := khttp.NewClient(ctx, khttp.WithEndpoint(httpServer.URL))
	if err != nil {
		t.Fatal(err)
	}
	client := pb.NewFeedServiceHTTPClient(transport)
	want := &pb.Frame{Payload: &pb.Frame_Text{Text: "hello"}, Children: map[int64]*pb.Frame{5: {Payload: &pb.Frame_Level{Level: pb.Level_HIGH}}}}
	check := func(got *pb.Frame, err error) {
		t.Helper()
		if err != nil || !proto.Equal(want, got) {
			t.Fatalf("got %v, error %v", got, err)
		}
	}
	watch, err := client.Watch(ctx, want)
	if err != nil {
		t.Fatal(err)
	}
	check(watch.Recv())
	check(watch.Recv())
	if _, err = watch.Recv(); err != io.EOF {
		t.Fatal(err)
	}
	chat, err := client.Chat(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = chat.Send(want); err != nil {
		t.Fatal(err)
	}
	check(chat.Recv())
	if err = chat.CloseSend(); err != nil {
		t.Fatal(err)
	}
	upload, err := client.Upload(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = upload.Send(want); err != nil {
		t.Fatal(err)
	}
	check(upload.CloseAndRecv())
}
