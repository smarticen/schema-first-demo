import Rules
import Code

/-! Compare the independently supplied rules with the expressions extracted
    from Wiki's active Go package, including requests that would be rejected. -/
namespace Agreement

theorem requiresCron : ∀ x, BusinessCode.requiresCron x = Rules.requiresCron.expected x := by
  intro schedule
  apply Bool.eq_iff_iff.mpr
  simp [BusinessCode.requiresCron, Rules.requiresCron, not_or]

theorem validInstancePolicy :
    ∀ x, BusinessCode.validInstancePolicy x = Rules.validInstancePolicy.expected x := by
  rintro ⟨policy,choices⟩
  apply Bool.eq_iff_iff.mpr
  by_cases free : policy = "free" <;>
    simp [BusinessCode.validInstancePolicy, Rules.validInstancePolicy, free]

theorem createPageVersion :
    ∀ x, BusinessCode.createPageVersion x = Rules.createPageVersion.expected x := by
  rintro ⟨id,kind⟩
  apply Bool.eq_iff_iff.mpr
  simp [BusinessCode.createPageVersion, Rules.createPageVersion]

theorem skipSync : ∀ x, BusinessCode.skipSync x = Rules.skipSync.expected x := by
  rintro ⟨full,previous,next⟩
  apply Bool.eq_iff_iff.mpr
  cases full <;> simp [BusinessCode.skipSync, Rules.skipSync]

theorem reusePublication :
    ∀ x, BusinessCode.reusePublication x = Rules.reusePublication.expected x := by
  rintro ⟨full,previous,next,oldVersion,newVersion⟩
  apply Bool.eq_iff_iff.mpr
  cases full <;> simp [BusinessCode.reusePublication, Rules.reusePublication]

theorem mayRecordPublication :
    ∀ x, BusinessCode.mayRecordPublication x = Rules.mayRecordPublication.expected x := by
  intro count
  apply Bool.eq_iff_iff.mpr
  simp [BusinessCode.mayRecordPublication, Rules.mayRecordPublication]

theorem refreshStatus : ∀ x, BusinessCode.refreshStatus x = Rules.refreshStatus.expected x := by
  intro failed
  cases failed <;> rfl

theorem searchLimit : ∀ x, BusinessCode.searchLimit x = Rules.searchLimit.expected x := by
  intro k
  simp [BusinessCode.searchLimit, Rules.searchLimit]
  split
  · rfl
  · split <;> split <;> omega

end Agreement
