package biz

import (
	"slices"
	"strings"
)

// normalize has already verified the complete combination and actual
// topic→owner relationship. A dynamic enum additionally depends on the
// current values of that particular owner, both at publish and delivery.
func (c *factCatalog) checkQuestionValues(k factKey) error {
	q, ok := c.Question(k.Question)
	owner, active := c.topics[k.Owner]
	if !ok || !active || c.retired[k.Owner] {
		return invalid("问题的所属对象已失效")
	}
	schema := c.definitions[c.Schema(k.Question)]
	check := func(id, value string) error {
		f := propertyByKey(schema, id)
		if f == nil {
			return invalid("问题引用的条件不存在")
		}
		if f.RefRelationProp == "" {
			return nil
		}
		relation, key, _ := strings.Cut(f.RefRelationProp, ".")
		if relation != q.OwnerRelation || !slices.Contains(choices(owner.attrs[key]), value) {
			return invalid("条件「" + f.Label + "」超出当前所属对象的取值清单")
		}
		return nil
	}
	if q.PrimaryKind == "text" {
		if err := check(q.PrimaryField, k.Primary.Text); err != nil {
			return err
		}
	}
	for _, d := range k.Axes {
		if err := check(d.Id, d.Value); err != nil {
			return err
		}
	}
	return nil
}
