package domain

import "testing"

func TestSpaceResourceGuards(t *testing.T) {
	var actions SpaceActions = NewSpaceUsecase(nil)
	checkResourceGuards(t, ErrSpaceInvalidArgument,
		actions.GetSpace, actions.CreateSpace, actions.UpdateSpace, actions.DeleteSpace)
}
