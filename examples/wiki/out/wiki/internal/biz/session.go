package biz

import "context"

type SessionState struct {
	Token   string
	Changed bool
}
type sessionKey struct{}

func WithSession(ctx context.Context, state *SessionState) context.Context {
	return context.WithValue(ctx, sessionKey{}, state)
}
func SessionToken(ctx context.Context) string {
	state, _ := ctx.Value(sessionKey{}).(*SessionState)
	if state == nil {
		return ""
	}
	return state.Token
}
func setSession(ctx context.Context, token string) {
	state := ctx.Value(sessionKey{}).(*SessionState)
	state.Token = token
	state.Changed = true
}
