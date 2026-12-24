package biz

import (
	"context"
	"example.com/demo/internal/biz/contracts/feed"
	"io"
)

type Application struct{}

func NewEventBus() {}
func (*Application) Echo(ctx context.Context, f *feed.Frame) (*feed.Frame, error) {
	if f.Text != nil && *f.Text == "invalid" {
		var level int32
		f.Level = &level
	}
	return f, ctx.Err()
}
func (*Application) Watch(ctx context.Context, f *feed.Frame, send func(*feed.Frame) error) error {
	if err := send(f); err != nil {
		return err
	}
	return send(f)
}
func (*Application) Upload(ctx context.Context, recv func() (*feed.Frame, error)) (*feed.Frame, error) {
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
func (*Application) Chat(ctx context.Context, recv func() (*feed.Frame, error), send func(*feed.Frame) error) error {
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
