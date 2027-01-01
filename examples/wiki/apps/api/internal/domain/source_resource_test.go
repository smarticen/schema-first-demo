package domain

import "testing"

func TestSourceResourceGuards(t *testing.T) {
	var actions SourceActions = NewSourceUsecase(nil)
	checkResourceGuards(t, ErrSourceInvalidArgument,
		actions.GetSource, actions.CreateSource, actions.UpdateSource, actions.DeleteSource)
}
