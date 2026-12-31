package biz

import (
	"context"

	"example.com/wiki/internal/domain"
)

func SessionToken(ctx context.Context) string {
	if state := domain.Session(ctx); state != nil {
		return state.Token
	}
	return ""
}

func setSession(ctx context.Context, token string) {
	if state := domain.Session(ctx); state != nil {
		state.Token = token
		state.Changed = true
	}
}
