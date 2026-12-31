#!/bin/sh
# The two-column product specification owns the scenarios and expectations.
# The audit table adds the original line numbers and executable checks.
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp "${TMPDIR:-/tmp}/wiki-acceptance.XXXXXX")
trap 'rm -f "$tmp"' EXIT
# A Markdown link to a file can survive the removal or renaming of a test.
# Check every cited regression, including secondary tests omitted from the site.
awk -F'|' '
function check(list,    n,j,refs) {
  n=split(list,refs,"、")
  if (!n) {print "缺少验证依据 " $2 > "/dev/stderr"; failed=1}
  for (j=1;j<=n;j++) if (!(refs[j] in declarations)) {
    print "验收引用失效 " $2 " " refs[j] > "/dev/stderr"
    failed=1
  }
}
FILENAME ~ /_test\.go$/ {
  if (/^func Test/) {
    split($0,tokens,/[ (]/)
    declarations["[" tokens[2] "](../" FILENAME ")"]=1
  }
  next
}
$2 ~ /^[0-9]+$/ {check($4)}
END {exit failed}
' ../apps/api/tests/integration/*_test.go ../apps/api/internal/*/*_test.go ../apps/api/cmd/server/*_test.go v3/product-audit.md
sed '/^acceptance:$/,$d' site.yaml > "$tmp"
awk -F'|' '
function fail(msg) {print msg > "/dev/stderr"; failed=1; exit 1}
function trim(s) {sub(/^ +/,"",s); sub(/ +$/,"",s); return s}
function quote(s) {gsub(/\047/,"\047\047",s); return "\047" s "\047"}
# Preserve the seven ids present before the full specification was imported.
function number(line) {
  if (line>=427 && line<=430) return line-426
  if (line>=453 && line<=455) return line-448
  if (line>=431 && line<=452) return line-423
  if (line>=456) return line-426
  fail("未知的原始场景行号 " line)
}
FNR==NR {
  if ($2 ~ /^[0-9]+$/) {
    if ($3 in row) fail("验收对照场景重复 " $3)
    if (!match($4, /\[Test[A-Za-z0-9_]+\]/)) fail("缺少回归入口 " $2)
    test[$3]=substr($4,RSTART+1,RLENGTH-2)
    row[$3]=$2
    total++
  }
  next
}
/^### 关键验收场景$/ {inside=1; print "acceptance:"; next}
inside && /^#/ {inside=0}
inside && /^\|/ && $2 !~ /^ (操作|---) $/ {
  key=trim($2)
  if (NF!=4 || !(key in row) || !trim($3)) fail("请核对场景与原始行号 " key)
  id=number(row[key])
  if (seen[id]++) fail("验收编号重复 " id)
  count++
  printf "  - id: ACC-%02d\n",id
  print "    phase: " (key ~ /^二期/ ? "P2" : "P1")
  print "    scenario: " quote(key)
  print "    expected: " quote(trim($3))
  print "    test_ref: " test[key]
}
END {
  if (!failed && (total==0 || count!=total)) fail("产品规格和验收对照的条目数不一致")
}
' v3/product-audit.md product-spec.md >> "$tmp"
case "${1:-}" in
  --write) cat "$tmp" > site.yaml ;;
  "") diff -u site.yaml "$tmp" ;;
  *) echo 'sh docs/acceptance.sh [--write]' >&2; exit 2 ;;
esac
