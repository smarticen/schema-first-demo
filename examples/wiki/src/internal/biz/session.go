package biz

import (
	"context"

	gen "example.com/wiki/internal/biz"
)

func SessionToken(ctx context.Context) string {
	if state := gen.Session(ctx); state != nil {
		return state.Token
	}
	return ""
}

func setSession(ctx context.Context, token string) {
	if state := gen.Session(ctx); state != nil {
		state.Token = token
		state.Changed = true
	}
}
