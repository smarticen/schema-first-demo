// Run from the project after generating Wiki. Read-only, including unstaged source.
// The two reported percentages are ceilings pending per-artifact review.
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, readFileSync, statSync, readdirSync } from 'node:fs'
import { join, relative, sep } from 'node:path'

const root = execFileSync('git', ['rev-parse','--show-toplevel'], {encoding:'utf8'}).trim()
const app = join(root, 'examples/wiki')
const out = join(app, 'out/wiki')
const manifest = JSON.parse(readFileSync(join(out, '.sf/app.json'), 'utf8')).files
const code = /\.(go|ts|tsx|py|mjs|css|html)$/
const test = /(^|\/)(integration|test|tests|e2e|testdata|test_[^/]+\.py|playwright\.config\.ts)(\/|$)|(_test\.go|\.(spec|test)\.tsx?)$/
const inputs = /^(proto\/(api|conf)\/.*\.proto|schema\/.*\.(sql|yaml|tmpl)|sf\.yaml|buf\..*\.yaml)$/
const bindings = /(\.pb\.go|_pb\.ts|_connectquery\.ts)$/
const count = data => data.toString('utf8').split(/\r?\n/).filter(x => x.trim()).length
const start = {H:53968,G:26696,D:5673,X:1741}
const names = execFileSync('git', ['ls-files','--cached','--others','--exclude-standard','-z'],
  {cwd:app, encoding:'utf8'}).split('\0').filter(Boolean)
const manual = {go:0,web:0,python:0,tests:0,inputs:0,extras:0}
const generated = {code:0,tests:0,bindings:0}
const extra = {}
for (const name of new Set(names)) {
  const file = join(app,name)
  if (!existsSync(file) || !statSync(file).isFile()) continue
  if (inputs.test(name)) manual.inputs += count(readFileSync(file))
  else if (test.test(name) && code.test(name)) manual.tests += count(readFileSync(file))
  else if (/^(src|retrieval)\//.test(name) && code.test(name)) {
    const k = name.endsWith('.go') ? 'go' : name.endsWith('.py') ? 'python' : 'web'
    manual[k] += count(readFileSync(file))
  } else if (/^schema\/.*\.(json|yml|partial|gotmpl|go|py|ts|tsx|mjs|html|css)$/.test(name)) {
    extra[name] = count(readFileSync(file))
    manual.extras += extra[name]
  }
}
for (const [path, expected] of Object.entries(manifest)) {
  const bytes = readFileSync(join(out,path))
  if ('sha256:'+createHash('sha256').update(bytes).digest('hex') !== expected)
    throw Error('Manifest mismatch in '+path)
  if (!code.test(path) || /(^|\/)(node_modules|dist|vendor|\.venv|coverage)\//.test(path)) continue
  generated[test.test(path) ? 'tests' : bindings.test(path) ? 'bindings' : 'code'] += count(bytes)
}
for (const file of readdirSync(out,{recursive:true,withFileTypes:true})) {
  if (!file.isFile() || !code.test(file.name)) continue
  const path = relative(out, join(file.parentPath,file.name)).split(sep).join('/')
  if (/(^|\/)(node_modules|dist|vendor|\.venv|coverage)\//.test(path)) continue
  if (!Object.hasOwn(manifest,path)) throw Error('Unlisted output '+path)
}
const H=manual.go+manual.web+manual.python
const D=manual.inputs
const X=Math.max(0,D-4004)+manual.extras
// Count only projections consumed by a production call site. These are
// upper bounds, since a lexical match alone cannot prove reachability.
const source = [...new Set(names)].filter(n=>n.startsWith("src/") && !test.test(n) &&
  /\.(go|ts|tsx)$/.test(n) && existsSync(join(app,n))).map(n=>readFileSync(join(app,n),'utf8')).join('\n')
const output = n => Object.hasOwn(manifest,n) ? readFileSync(join(out,n),'utf8') : ''
const pages = Object.keys(manifest).filter(n=>/^web\/pages\/.*\.tsx?$/.test(n)).map(output).join('\n')
const wrappers = [...output('gen/operations/scopes_gen.go').matchAll(/^func \(s \w+\) (\w+)\([\s\S]*?^\}/gm)]
const excluded = {}
for(const [body,name] of wrappers){
  if(!source.includes('.'+name+'(')) excluded[name]=count(body)
}
for(const [,key] of output('web/views.ts').matchAll(/^\s*"(\/[^"]+)": command\(/gm)){
  if(!source.includes(key) && !pages.includes(key)) excluded[key]=1
}
const helper=output('internal/biz/application_gen.go').match(/^func CheckOperationDelivery\([\s\S]*?^\}/m)
if(helper && !source.includes('CheckOperationDelivery(') && !output('internal/server/hooks.go').includes('CheckOperationDelivery(')){
  excluded['CheckOperationDelivery (test callers only)']=count(helper[0])
}
const unused=Object.values(excluded).reduce((a,b)=>a+b,0)
const G=generated.code-unused
const pct = n => +(100*n).toFixed(3)
const caps = [0.8,0.9].map(rate=>{
  const maxHX = Math.floor(73044 / (rate===0.8 ? 5 : 10))
  return {target:pct(rate),maxHX,minReduction:Math.max(0,H+X-maxHX),maxHAtCurrentG:Math.floor(G/(rate===0.8?4:9))}
})
console.log(JSON.stringify({H,G,D,X, HplusX:H+X,
  R:pct(G/(G+H)), A:pct(1-(H+X)/73044), manual,generated,extra,caps,
  manifestFiles:Object.keys(manifest).length, wrappers:wrappers.length, unused, excluded},null,2))
