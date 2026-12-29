import Rules
import Code

theorem Agreement.shouldNotify :
    ∀ x, BusinessCode.shouldNotify x = Rules.shouldNotify.expected x := by
  rintro ⟨ok,bus⟩
  cases ok <;> cases bus <;> rfl

theorem Agreement.nextOrdinal :
    ∀ x, BusinessCode.nextOrdinal x = Rules.nextOrdinal.expected x := by
  intro n
  rfl

-- The ordinal wraps while the audit log remains nonempty.
example : BusinessCode.nextOrdinal 18446744073709551615 = 0 := by decide +kernel
