package biz

import (
	"context"
	"io"
	"log/slog"
	"net/url"
	"time"

	"example.com/demo/internal/biz/contracts/feed"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type EventBus struct{}

func NewEventBus() *EventBus { return new(EventBus) }

type FeedHandler struct{}

var _ Application = (*FeedHandler)(nil)

func (*FeedHandler) Principal(context.Context) (string, []string, []string, []string, error) {
	return "", nil, nil, nil, nil
}
func (*FeedHandler) Authenticate(ctx context.Context, _ protoreflect.Message, _, _ string) (context.Context, error) {
	return ctx, nil
}
func (*FeedHandler) LocalEnabled() bool { return false }
func (*FeedHandler) LocalData() any     { return nil }
func (*FeedHandler) Download(context.Context, url.Values) ([]byte, string, string, error) {
	return nil, "", "", nil
}
func (*FeedHandler) Tick(context.Context, time.Time, *slog.Logger) {}

func (*FeedHandler) Echo(ctx context.Context, f *feed.Frame) (*feed.Frame, error) {
	if f.Text != nil && *f.Text == "invalid" {
		var level int32
		f.Level = &level
	}
	return f, ctx.Err()
}
func (*FeedHandler) Watch(ctx context.Context, f *feed.Frame, send func(*feed.Frame) error) error {
	if err := send(f); err != nil {
		return err
	}
	return send(f)
}
func (*FeedHandler) Upload(ctx context.Context, recv func() (*feed.Frame, error)) (*feed.Frame, error) {
	var last *feed.Frame
	for {
		f, err := recv()
		if err == io.EOF {
			return last, nil
		}
		if err != nil {
			return nil, err
		}
		last = f
	}
}
func (*FeedHandler) Chat(ctx context.Context, recv func() (*feed.Frame, error), send func(*feed.Frame) error) error {
	for {
		f, err := recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err = send(f); err != nil {
			return err
		}
	}
}
