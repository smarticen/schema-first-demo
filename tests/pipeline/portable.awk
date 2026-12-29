# Both pipeline fixtures deploy all nodes in one local unit. Validate the
# target in both declarations before comparing the remaining Lean terms.
BEGIN {
    reader = "def language : Nat := " language
    unit = "def units : List Deployment.Slice := [⟨\"monolith\"," language ",[" nodes "],[],[]⟩]"
}
# Each backend's descriptor bytes and provenance are checked independently.
/^import SfCore$/ { started = 1 }
!started { next }
/^def rawInput :/ { raw = 1 }
/^def roots :/ { raw = 0 }
raw { next }
$0 == reader { readers++; next }
$0 == unit { units++; next }
{ print }
END {
    if (readers != 1 || units != 1) {
        print FILENAME ": expected exactly one " reader " and one " unit > "/dev/stderr"
        exit 1
    }
}
