package contracts

type Timestamp struct {
	Seconds int64 "json:\"seconds,omitempty\""
	Nanos   int32 "json:\"nanos,omitempty\""
}
type Dimension struct {
	Id    string "json:\"id,omitempty\""
	Value string "json:\"value,omitempty\""
}
type FactAlternative struct {
	Value    string   "json:\"value,omitempty\""
	Evidence []string "json:\"evidence,omitempty\""
}
type FactDecision struct {
	Key             *FactSelector      "json:\"key,omitempty\""
	Status          string             "json:\"status,omitempty\""
	Value           string             "json:\"value,omitempty\""
	Evidence        []string           "json:\"evidence,omitempty\""
	Alternatives    []*FactAlternative "json:\"alternatives,omitempty\""
	QuestionLabel   string             "json:\"question_label,omitempty\""
	TopicTitle      string             "json:\"topic_title,omitempty\""
	OwnerTitle      string             "json:\"owner_title,omitempty\""
	Reason          string             "json:\"reason,omitempty\""
	MemberLabel     string             "json:\"member_label,omitempty\""
	BranchLabel     string             "json:\"branch_label,omitempty\""
	QuestionMeaning string             "json:\"question_meaning,omitempty\""
}
type FactSelector struct {
	TopicId    string       "json:\"topic_id,omitempty\""
	QuestionId string       "json:\"question_id,omitempty\""
	OwnerId    string       "json:\"owner_id,omitempty\""
	Primary    *Point       "json:\"primary,omitempty\""
	Axes       []*Dimension "json:\"axes,omitempty\""
}
type Point struct {
	Kind     string "json:\"kind,omitempty\""
	Text     string "json:\"text,omitempty\""
	SetId    string "json:\"set_id,omitempty\""
	BranchId string "json:\"branch_id,omitempty\""
	Revision int32  "json:\"revision,omitempty\""
	MemberId string "json:\"member_id,omitempty\""
}
