package biz

import (
	"errors"
	"slices"
	"testing"

	"example.com/wiki/app/internal/connector"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
)

func TestHealthSourceProblemKind(t *testing.T) {
	cause := errors.New("同一段提示")
	for _, tc := range []struct {
		err  error
		kind string
	}{
		{cause, syncProblem}, {&connector.ParseError{Cause: cause}, parseProblem}, {errRevisionConflict, syncProblem},
	} {
		p := storedProblem("article-1", encodeProblem(tc.err))
		if p.Kind != tc.kind || p.Message != tc.err.Error() || !errors.Is(tc.err, cause) && tc.err != errRevisionConflict {
			t.Fatal(p)
		}
	}
	if got := storedProblem("", "旧错误"); got.Kind != syncProblem || got.Message != "旧错误" {
		t.Fatal(got)
	}
	if got := storedProblem("article-1", "旧错误"); got.Kind != "document_error" || got.Message != "旧错误" {
		t.Fatal(got)
	}
}

func TestHealthJointConflictAnchors(t *testing.T) {
	values, refs := conflictSources([]*retrieve.FactAlternative{
		{Value: "开", Evidence: []string{"A", "共同依据"}},
		{Value: "关", Evidence: []string{"B", "共同依据"}},
	})
	if !slices.Equal(refs, []string{"A", "共同依据", "B"}) || values != "「开」（原文 1、2），「关」（原文 3、2）" {
		t.Fatal(values, refs)
	}
}
