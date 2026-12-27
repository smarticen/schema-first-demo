import SfCore.Trace
import SfCore.Examples

/-! Interleavings and negative controls for the finite trace checker. -/
namespace SfCore.Trace.Examples

open SfCore.Examples (chain linked_chain)

def requests : List Case := [
  ⟨7, [10,11,12,13], .ok⟩, ⟨8, [5,6], .failed⟩, ⟨9, [], .rejected⟩,
  ⟨10, [1], .cancelled⟩, ⟨11, [], .cancelled⟩, ⟨12, [3,4,5], .invalid⟩
]

def interleaved : List Event := [
  .enter 7 0 10, .enter 8 0 5, .enter 8 1 6, .fail 8 1, .enter 7 1 11,
  .reply 8 .failed 0, .enter 7 2 12, .reply 7 .ok 13, .reply 9 .rejected 0,
  .enter 10 0 1, .reply 11 .cancelled 0, .reply 10 .cancelled 0,
  .enter 12 0 3, .enter 12 1 4, .enter 12 2 5, .reply 12 .invalid 0
]

def sequential : List Event := [
  .enter 7 0 10, .enter 7 1 11, .enter 7 2 12, .reply 7 .ok 13,
  .enter 8 0 5, .enter 8 1 6, .fail 8 1, .reply 8 .failed 0,
  .reply 9 .rejected 0, .enter 10 0 1, .reply 10 .cancelled 0,
  .reply 11 .cancelled 0, .enter 12 0 3, .enter 12 1 4, .enter 12 2 5,
  .reply 12 .invalid 0
]

theorem reordered (id : Nat) : project id interleaved = project id sequential :=
  Valid.agree (sound chain requests interleaved linked_chain.pipeline (by decide +kernel))
    (sound chain requests sequential linked_chain.pipeline (by decide +kernel)) id

def good : List Case := [⟨7, [1,2,3,4], .ok⟩]
def okLog : List Event := [.enter 7 0 1, .enter 7 1 2, .enter 7 2 3, .reply 7 .ok 4]

-- Independent mutations of the ID, visit order, intermediate value, final
-- result and number of receipts must all invalidate the same case list.
theorem corrupted_logs_rejected :
    [[], okLog.drop 1, okLog.take 3, okLog ++ [.reply 7 .ok 4],
     okLog ++ [.reply 8 .ok 4], okLog ++ [.enter 7 0 1],
     okLog.set 1 (.enter 8 1 2), okLog.set 1 (.enter 7 0 2),
     okLog.set 1 (.enter 7 2 2), okLog.set 1 (.enter 7 1 9),
     okLog.set 3 (.reply 7 .ok 99), okLog.set 3 (.reply 7 .cancelled 0)
    ].all (fun log => !(check chain good log)) = true := by decide +kernel

theorem malformed_cases_rejected :
    check chain [] [] = false ∧
    check chain (good ++ good) okLog = false ∧
    check chain [⟨7,[4],.ok⟩] [.reply 7 .ok 4] = false ∧
    check chain [⟨7,[1],.rejected⟩] [.enter 7 0 1, .reply 7 .rejected 0] = false ∧
    check chain [⟨7,[],.failed⟩] [.fail 7 0, .reply 7 .failed 0] = false ∧
    check chain [⟨7,[1,2,3,4],.cancelled⟩]
      [.enter 7 0 1, .enter 7 1 2, .enter 7 2 3, .enter 7 3 4, .reply 7 .cancelled 0] = false :=
  by decide +kernel

theorem failure_is_terminal :
    check chain [⟨7,[1],.failed⟩] [.enter 7 0 1, .reply 7 .failed 0] = false ∧
    check chain [⟨7,[1],.failed⟩] [.enter 7 0 1, .fail 7 1, .reply 7 .failed 0] = false ∧
    check chain [⟨7,[1],.failed⟩]
      [.enter 7 0 1, .fail 7 0, .enter 7 1 2, .reply 7 .failed 0] = false ∧
    check chain [⟨7,[1],.cancelled⟩]
      [.enter 7 0 1, .reply 7 .cancelled 0, .enter 7 1 2] = false ∧
    check chain [⟨7,[],.invalid⟩] [.reply 7 .invalid 1] = false := by decide +kernel

/-- Count-only testing misses an omitted request whose receipt is attributed
    to an already completed one. Both sides here have two receipts. -/
theorem crossed_receipts_rejected :
    check chain [⟨7,[],.rejected⟩, ⟨8,[],.rejected⟩]
      [.reply 7 .rejected 0, .reply 7 .rejected 0] = false := by decide +kernel

end SfCore.Trace.Examples
