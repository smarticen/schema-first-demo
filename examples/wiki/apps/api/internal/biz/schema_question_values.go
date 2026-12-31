package biz

import (
	"iter"
	"slices"
	"strings"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

// On normalized facts each literal occurs once. Validate the primary term
// before the additional axes, in the order declared by the fact.
func (k factKey) literalTerms(q *meta.QuestionDef) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		if q != nil && q.PrimaryKind == "text" && !yield(q.PrimaryField, k.Primary.Text) {
			return
		}
		for _, axis := range k.Axes {
			if !yield(axis.Id, axis.Value) {
				return
			}
		}
	}
}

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
	for id, value := range k.literalTerms(q) {
		f := propertyByKey(schema, id)
		if f == nil {
			return invalid("问题引用的条件不存在")
		}
		if f.RefRelationProp == "" {
			continue
		}
		relation, key, _ := strings.Cut(f.RefRelationProp, ".")
		if relation != q.OwnerRelation || !slices.Contains(choices(owner.attrs[key]), value) {
			return invalid("条件「" + f.Label + "」超出当前所属对象的取值清单")
		}
	}
	return nil
}
