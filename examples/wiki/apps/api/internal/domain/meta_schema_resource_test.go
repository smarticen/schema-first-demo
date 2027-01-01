package domain

import "testing"

func TestMetaSchemaResourceGuards(t *testing.T) {
	var actions MetaSchemaActions = NewMetaSchemaUsecase(nil)
	checkResourceGuards(t, ErrMetaSchemaInvalidArgument,
		actions.GetMetaSchema, actions.CreateMetaSchema, actions.UpdateMetaSchema, actions.DeleteMetaSchema)
}
