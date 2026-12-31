// Run after generating the fullstack examples. Pass examples/todo for the
// smaller comparison. Percentages are ceilings pending per-artifact review.
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, readFileSync, statSync, readdirSync } from 'node:fs'
import { basename, join, relative, resolve, sep } from 'node:path'

const root = execFileSync('git', ['rev-parse','--show-toplevel'], {encoding:'utf8'}).trim()
const app = resolve(root, process.argv[2] ?? 'examples/wiki')
const out = join(app, 'out', basename(app))
const manifest = JSON.parse(readFileSync(join(out, '.sf/app.json'), 'utf8')).files
const code = /\.(go|ts|tsx|py|mjs|css|html)$/
const test = /(^|\/)(integration|test|tests|e2e|testdata|test_[^/]+\.py|playwright\.config\.ts)(\/|$)|(_test\.go|\.(spec|test)\.tsx?)$/
const inputs = /^(proto\/(api|conf)\/.*\.proto|schema\/.*\.(sql|yaml|tmpl)|sf\.yaml|buf\..*\.yaml)$/
const bindings = /(\.pb\.go|_pb\.ts|_connectquery\.ts)$/
const count = data => data.toString('utf8').split(/\r?\n/).filter(x => x.trim()).length
const names = execFileSync('git', ['ls-files','--cached','--others','--exclude-standard','-z'],
  {cwd:app, encoding:'utf8'}).split('\0').filter(Boolean)
const manual = {go:0,web:0,python:0,tests:0,inputs:0,extras:0}
// Report operational tasks separately to keep the historical schema baseline reproducible.
const taskInputs = count(readFileSync(join(app, 'Taskfile.yml')))
const generated = {code:0,tests:0,bindings:0}
const extra = {}
// A second dimension of the same H. Each production source belongs to one
// subsystem, including the Go embed entry point under src/web.
const subsystems = {}
function wikiSubsystem(name) {
  if (/^src\/internal\/(biz|criteria|vocabulary)\//.test(name)) return 'domain'
  if (/^src\/internal\/(document|ingest|realtime)\//.test(name)) return 'documents'
  if (/^src\/internal\/(agent|connector)\//.test(name)) return 'integrations'
  if (name.startsWith('src/cmd/') || /^src\/web\/.*\.go$/.test(name)) return 'startup'
  if (name.endsWith('.css')) return 'styles'
  if (name.startsWith('src/web/src/data/')) return 'webData'
  if (name.startsWith('src/web/')) return 'webUI'
  return 'other'
}
for (const name of new Set(names)) {
  const file = join(app,name)
  if (!existsSync(file) || !statSync(file).isFile()) continue
  if (inputs.test(name)) manual.inputs += count(readFileSync(file))
  else if (test.test(name) && code.test(name)) manual.tests += count(readFileSync(file))
  else if (name.startsWith('src/') && code.test(name)) {
    const k = name.endsWith('.go') ? 'go' : name.endsWith('.py') ? 'python' : 'web'
    const lines = count(readFileSync(file))
    manual[k] += lines
    if (app === join(root,'examples/wiki')) {
      const area = wikiSubsystem(name)
      subsystems[area] = (subsystems[area] ?? 0) + lines
    }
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
// Count only projections consumed by a production call site. These are
// upper bounds, since a lexical match alone cannot prove reachability.
const source = [...new Set(names)].filter(n=>n.startsWith("src/") && !test.test(n) &&
  /\.(go|ts|tsx)$/.test(n) && existsSync(join(app,n))).map(n=>readFileSync(join(app,n),'utf8')).join('\n')
const output = n => Object.hasOwn(manifest,n) ? readFileSync(join(out,n),'utf8') : ''
const pages = Object.keys(manifest).filter(n=>/^web\/pages\/.*\.tsx?$/.test(n)).map(output).join('\n')
const adapters = output('gen/operations/sqlc_adapters_gen.go')
const wrappers = [...adapters.matchAll(/^func \(s \w+\) (\w+)\([\s\S]*?^\}/gm)]
const excluded = {}
for(const [body,name] of wrappers){
  if(!new RegExp('\\.\\s*'+name+'\\(').test(source)) excluded[name]=(excluded[name]??0)+count(body)
}
for(const [body,name] of adapters.matchAll(/^func (Project\w+)\([\s\S]*?^\}/gm)){
  if(!new RegExp('\\.'+name+'\\b').test(source)) excluded[name]=count(body)
}
// Optional form definitions reference every command. A self-reference is
// not a production consumer. Keep the shared Fields implementation.
const forms = output('web/pages/controls.tsx').match(/^\/\/ Host-selected commands\.[\s\S]*?^} as const;/m)?.[0]
const hostPages = forms ? pages.replace(forms, '') : pages
const mounted = forms && /\bcommandForms\b/.test(source + '\n' + hostPages)
if (forms && !mounted) excluded.commandForms = count(forms)
const callers = source + '\n' + (mounted ? pages : hostPages)
for(const [body,name] of output('web/views.ts').matchAll(/^  async \["([^"]+)"\]\([\s\S]*?^  \},/gm)){
  if(!callers.includes('readers.'+name+'(') && !callers.includes('readers["'+name+'"]('))
    excluded['readers.'+name]=count(body)
}
const runtime = output('internal/biz/arch_runtime_gen.go')
for(const [body,name] of runtime.matchAll(/^func (New\w+Pipeline)\[[\s\S]*?^\}/gm)){
  if(!source.includes('.'+name+'(')) excluded[name]=count(body)
}
// A diagram or generated test does not establish a production caller. Omit
// each unused state machine, including its constants and configured edges.
const behavior = output('internal/biz/arch_behavior_gen.go')
let usesChoice = false
for(const [body,name] of behavior.matchAll(/^const \(\n\s+(\w+)InitialState\s[\s\S]*?^func \1Step\([\s\S]*?^\}/gm)){
  if(!source.includes('.'+name+'Step(') && !runtime.includes(name+'Step,')) excluded[name+'Step']=count(body)
  else usesChoice ||= body.includes('behaviorChoice(')
}
const choice=behavior.match(/^func behaviorChoice\([\s\S]*?^\}/m)
if(choice && !usesChoice) excluded.behaviorChoice=count(choice[0])
let usesNative = false
for(const [body,name] of runtime.matchAll(/^func (New\w+Props)\([\s\S]*?^\}/gm)){
  if(!source.includes('.'+name+'(') && !runtime.includes('return '+name+'(')) excluded[name]=count(body)
  else usesNative=true
}
const admission=runtime.match(/^\/\/ Raw PIDs[\s\S]*?^func \(i limitedInvoker\) InvokeUserMessage\([\s\S]*?^\}/m)
if(admission && !usesNative) excluded.limitedMailbox=count(admission[0])
const dispatch=runtime.match(/^\/\/ IgnoreDeadLetterLogging keeps late results[\s\S]*?^func \(p \*LocalPipeline\[In, Out\]\) TryDispatch\([\s\S]*?^\}/m)
if(dispatch && !source.includes('.TryDispatch(') && !output('internal/biz/arch_dispatch_gen.go'))
  excluded.TryDispatch=count(dispatch[0])
for(const [,key] of output('web/views.ts').matchAll(/^\s*"(\/[^"]+)": command\(/gm)){
  if(!callers.includes(key)) excluded[key]=1
}
const helper=output('internal/biz/application_gen.go').match(/^func CheckOperationDelivery\([\s\S]*?^\}/m)
if(helper && !source.includes('CheckOperationDelivery(') && !output('internal/server/hooks.go').includes('CheckOperationDelivery(')){
  excluded['CheckOperationDelivery (test callers only)']=count(helper[0])
}
const unused=Object.values(excluded).reduce((a,b)=>a+b,0)
const G=generated.code-unused
const pct = n => +(100*n).toFixed(3)
// Only Wiki has a measured fixed historical baseline. Never transfer its
// denominator or target line budgets to a different application.
const history = {}
if (app === join(root,'examples/wiki')) {
  const X=Math.max(0,D-4004)+manual.extras
  const caps = [0.8,0.9].map(rate=>{
    const maxHX = Math.floor(73044 / (rate===0.8 ? 5 : 10))
    return {target:pct(rate),maxHX,minReduction:Math.max(0,H+X-maxHX),maxHAtCurrentG:Math.floor(G/(rate===0.8?4:9))}
  })
  Object.assign(history, {X, HplusX:H+X, A:pct(1-(H+X)/73044), caps, subsystems})
  // Wiki supplies all three views. Keep the historical whole-page adjustment
  // separate from the additional review of the partially reused Space page.
  const workspace = join(app,'src/web/src/app/KnowledgeBase.tsx')
  const views = existsSync(workspace) && readFileSync(workspace,'utf8').match(/views=\{\{[\s\S]*?\}\}/)?.[0]
  if (views && ['Source: resource(', 'WikiPage: reader', 'Space: resource('].every(k => views.includes(k))) {
    const overridden = Object.fromEntries(['Source','WikiPage'].map(k => [k,count(output('web/pages/'+k+'.tsx'))]))
    const space = output('web/pages/Space.tsx')
    const unusedSpace = {}
    for(const [body,name] of space.matchAll(/^export function (useSpaces|SpaceDetail|SpaceDelete|SpaceList|SpacePage)\b[\s\S]*?^}$/gm)){
      if(!new RegExp('\\b'+name+'\\b').test(source)) unusedSpace[name] = count(body)
    }
    const total = values => Object.values(values).reduce((a,b) => a+b,0)
    const ceiling = g => ({G:g, R:pct(g/(g+H))})
    const rest = G-total(overridden)
    history.pageReview = {overridden, afterPages:ceiling(rest), unusedSpace, afterFunctions:ceiling(rest-total(unusedSpace))}
  }
}
console.log(JSON.stringify({H,G,D,R:pct(G/(G+H)),...history,
  maintained:H+D+manual.extras+taskInputs, manual,generated,extra,taskInputs,
  manifestFiles:Object.keys(manifest).length, wrappers:wrappers.length, unused, excluded},null,2))
