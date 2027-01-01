package domain

import "testing"

func TestReadingListResourceGuards(t *testing.T) {
	var actions ReadingListActions = NewReadingListUsecase(nil)
	checkResourceGuards(t, ErrReadingListInvalidArgument,
		actions.GetReadingList, actions.CreateReadingList, actions.UpdateReadingList, actions.DeleteReadingList)
}
