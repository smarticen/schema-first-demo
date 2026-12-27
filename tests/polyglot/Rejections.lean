import Obligations

/- Reuse the exported program's real entry point and already checked certificate.
   Each input directory has one expected failure. Unexpected IO errors propagate. -/
private def rejection : IO String := do
  try
    main
    return "accepted"
  catch
    | .noFileOrDirectory file _ _ => return s!"missing file {file}"
    | .userError message => return message
    | other => throw other

#eval do
  let root ← IO.currentDir
  let cases ← (root / ".lake" / "rejections").readDir
  if cases.isEmpty then throw (IO.userError "no evidence cases")
  for entry in cases do
    let expected ← IO.FS.readFile (entry.path / "expected.txt")
    try
      IO.Process.setCurrentDir entry.path
      let actual ← rejection
      unless actual == expected do
        throw (IO.userError s!"{entry.fileName}: expected '{expected}', got '{actual}'")
    finally
      IO.Process.setCurrentDir root
  IO.println s!"Lean rejected {cases.size} changed raw inputs at the expected checks."
