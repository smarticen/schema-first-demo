package integration

import (
	"net/http"
	"testing"

	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/google/uuid"

	pb "example.com/wiki/api/wiki/v1"
	space "example.com/wiki/internal/domain/contracts/space"
)

func (l liveTest) checkLibraryCreator(session, author string, want map[string]bool) {
	l.Helper()
	header := http.Header{"Cookie": {"wiki_session=" + session}}
	view, err := l.client.ListLibrary(l.ctx, &pb.ListLibraryRequest{SpaceId: l.space}, khttp.Header(&header))
	checkCall(l.T, err)
	for _, item := range view.Items {
		mine, tracked := want[item.Id]
		// The starter handbook is never attributed to the account signing up.
		if item.IsMine != mine || tracked && item.Author != author {
			l.Fatalf("%s: author %q, mine %v, want %v", item.Title, item.Author, item.IsMine, mine)
		}
		delete(want, item.Id)
	}
	if len(want) != 0 {
		l.Fatal("missing library entries", want)
	}
}

func TestLibraryCreatorIdentity(t *testing.T) {
	l, store, owner, editor := newLiveTest(t)
	// Two people, an agent and an old row share precisely the same label.
	const name = "Agent · 值班"
	_, err := store.db.ExecContext(l.ctx, "UPDATE accounts SET name=?", name)
	checkCall(t, err)
	legacy := uuid.NewString()
	_, err = store.db.ExecContext(l.ctx, "INSERT INTO library_items(id,space_id,title,kind,author) VALUES(?,?,'原记录','doc',?)", legacy, l.space, name)
	checkCall(t, err)
	save := func(session string, item *pb.LibraryItem) string {
		t.Helper()
		item.Author, item.IsMine = "冒名者", true
		header := http.Header{"Cookie": {"wiki_session=" + session}}
		r, err := l.client.SaveLibraryItem(l.ctx, &pb.SaveLibraryItemRequest{SpaceId: l.space, Item: item}, khttp.Header(&header))
		checkCall(t, err)
		return r.Id
	}
	folder := save(owner, &pb.LibraryItem{Kind: "folder", Title: "交接"})
	doc := save(editor, &pb.LibraryItem{Kind: "doc", Title: "在线文档"})
	save(owner, &pb.LibraryItem{Id: doc, Title: "改名并移动", Parent: folder})
	save(editor, &pb.LibraryItem{Id: legacy, Title: "旧文档改名"})

	upload := &pb.UploadDocumentRequest{SpaceId: l.space, Parent: folder, Filename: "交接.md", Content: []byte("交接记录")}
	a := http.Header{"Cookie": {"wiki_session=" + owner}}
	b := http.Header{"Cookie": {"wiki_session=" + editor}}
	file, err := l.client.UploadDocument(l.ctx, upload, khttp.Header(&a))
	checkCall(t, err)
	upload.ReplaceId, upload.BaseVersion, upload.Content = file.Id, file.Version, []byte("更新交接记录")
	_, err = l.client.UploadDocument(l.ctx, upload, khttp.Header(&b))
	checkCall(t, err)

	issued, err := l.work.IssueAgentToken(l.ctx, &space.IssueAgentTokenRequest{Label: "值班", SpaceId: l.space, FolderId: folder, Scopes: []string{"case:create"}})
	checkCall(t, err)
	w := caseWriter{l, folder, issued.Token}
	agent, err := w.submit(w.request("观察记录", "现场复核"))
	checkCall(t, err)
	var creator string
	checkCall(t, store.db.QueryRowContext(l.ctx, "SELECT creator_principal FROM library_items WHERE id=?", agent.Id).Scan(&creator))
	if creator != "case/"+issued.TokenId {
		t.Fatal("agent document lost its issuing principal")
	}
	l.checkLibraryCreator(owner, name, map[string]bool{folder: true, doc: false, file.Id: true, agent.Id: false, legacy: false})
	l.checkLibraryCreator(editor, name, map[string]bool{folder: false, doc: true, file.Id: false, agent.Id: false, legacy: false})
	_, err = store.db.ExecContext(l.ctx, "UPDATE accounts SET name='新署名' WHERE email='b@example.org'")
	checkCall(t, err)
	l.checkLibraryCreator(editor, name, map[string]bool{doc: true})
	if _, err = store.db.ExecContext(l.ctx, "UPDATE library_items SET creator_principal='' WHERE id=?", doc); err == nil {
		t.Fatal("overwrote an established creator")
	}
}
