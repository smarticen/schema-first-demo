package domain

import "testing"

func TestWikiPageResourceGuards(t *testing.T) {
	var actions WikiPageActions = NewWikiPageUsecase(nil)
	checkResourceGuards(t, ErrWikiPageInvalidArgument,
		actions.GetWikiPage, actions.CreateWikiPage, actions.UpdateWikiPage, actions.DeleteWikiPage)
}
