package modelproof

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"schema-first-demo/formal"
	kerrors "schema-first-demo/gen/go/errors"
	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

const goLang = v2.TargetLanguage_TARGET_LANGUAGE_GO

func TestRanks(t *testing.T) {
	// A diamond, repeated call, and disconnected node.
	got, err := decreasingRanks([][]int{{1, 2, 1}, {3}, {3}, nil, nil})
	if err != nil || !slices.Equal(got, []int{2, 1, 1, 0, 0}) {
		t.Fatalf("ranks %v, %v", got, err)
	}
	for _, cycle := range [][][]int{{{0}}, {{1}, {2}, {1}}} {
		if _, err = decreasingRanks(cycle); err == nil {
			t.Fatalf("ranked a cycle %v", cycle)
		}
	}
	if _, err := Generate(&descriptorpb.FileDescriptorSet{}, goLang); err == nil {
		t.Fatal("empty model accepted")
	}
}

func sample(t *testing.T, name string) *Proof {
	t.Helper()
	entry := name + "/v1/" + name + ".proto"
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires buf")
	}
	path := filepath.Join(t.TempDir(), "api.binpb")
	cmd := exec.CommandContext(t.Context(), "buf", "build",
		"--path", filepath.Join("proto/testdata", entry), "--as-file-descriptor-set", "-o", path)
	cmd.Dir = "../.."
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("buf: %v\n%s", err, log)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fds := new(descriptorpb.FileDescriptorSet)
	if err = proto.Unmarshal(data, fds); err != nil {
		t.Fatal(err)
	}
	include := func(file string) bool { return file == entry }
	first, err := GenerateForInputs(fds, goLang, include)
	if err != nil {
		t.Fatal(err)
	}
	next, err := GenerateForInputs(fds, goLang, include)
	if err != nil || !bytes.Equal(first.Source, next.Source) {
		t.Fatalf("unstable certificate: %v", err)
	}
	return first
}

func TestDescriptorProjection(t *testing.T) {
	cases := map[string][6]int{
		"feedback": {2, 2, 1, 0, 2, 0},
		"ring":     {3, 2, 0, 0, 2, 0},
		"remote":   {4, 3, 0, 3, 0, 0},
		"shard":    {2, 1, 0, 0, 1, 0},
		"pipeline": {3, 2, 0, 0, 2, 1},
		"behavior": {1, 0, 0, 0, 0, 0},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			p := sample(t, name)
			if got := [6]int{p.Cells, p.Internal, p.External, p.Synchronous, p.Bounded, len(p.Pipelines)}; got != want {
				t.Fatalf("model changed: got %v, want %v", got, want)
			}
			if (name == "behavior") != strings.Contains(string(p.Source), "theorem allBehaviors") {
				t.Fatal("incorrect behavior coverage claim")
			}
			if name == "pipeline" && (len(p.Pipelines[0].Stages) != 3 || p.Pipelines[0].Budget != 119) {
				t.Errorf("bad stage projection: %+v", p.Pipelines)
			}
		})
	}
}

// Each mutation must fail for the claimed reason, not from a broken import,
// a syntax error, or simply a missing Lean installation.
func TestLeanCertificates(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Lean")
	}
	if _, err := exec.LookPath("lake"); err != nil {
		t.Skip("requires Lean")
	}
	dir := t.TempDir()
	src, err := fs.Sub(formal.FS, "lean")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.CopyFS(dir, src); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(t.Context(), "lake", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := run("build"); err != nil {
		t.Fatalf("lake build: %v\n%s", err, out)
	}
	check := func(t *testing.T, source, rejection string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "Check.lean"), []byte(source), 0644); err != nil {
			t.Fatal(err)
		}
		out, err := run("env", "lean", "Check.lean")
		if rejection == "" {
			if err != nil || !strings.Contains(out, "SfCore checked") {
				t.Fatalf("valid proof rejected: %v\n%s", err, out)
			}
		} else if err == nil || !strings.Contains(out, rejection) {
			t.Fatalf("expected refusal %q, got %v\n%s", rejection, err, out)
		}
	}
	// Simulate a broken reader and backend that agree only because both
	// omit a complete class of declarations. No observed row is left to
	// compare, so the independent catalog must expose the omission.
	checkOmission := func(t *testing.T, p *Proof, rows ...*string) {
		t.Helper()
		for _, field := range rows {
			if *field == "" || *field == "[]" {
				t.Fatal("expected a nonempty projection")
			}
			*field = "[]"
		}
		if err := p.render(); err != nil {
			t.Fatal(err)
		}
		check(t, string(p.Source), "decide")
	}
	// An application module can compile and pass the global axiom audit
	// even when its own obligations are absent or have been weakened.
	checkImport := func(t *testing.T, proof *Proof, source, rejection string) {
		t.Helper()
		for file, data := range map[string][]byte{"Application.lean": []byte(source), "Obligations.lean": proof.obligations} {
			if err := os.WriteFile(filepath.Join(dir, file), data, 0644); err != nil {
				t.Fatal(err)
			}
		}
		out, err := run("env", "lean", "-o", ".lake/build/lib/lean/Application.olean", "Application.lean")
		if err != nil || !strings.Contains(out, "SfCore checked ") {
			t.Fatalf("the example must pass the library audit: %v\n%s", err, out)
		}
		out, err = run("env", "lean", "Obligations.lean")
		if rejection == "" {
			if err != nil || !strings.Contains(out, "SfCore checked ") {
				t.Fatalf("valid application rejected: %v\n%s", err, out)
			}
		} else if err == nil || !strings.Contains(out, rejection) {
			t.Fatalf("expected failure %q, got %v\n%s", rejection, err, out)
		}
	}
	t.Run("Protobuf vocabulary", func(t *testing.T) { check(t, vocabularyCases(t), "") })
	checkJob := func(t *testing.T, p *Proof) {
		t.Helper()
		traced, err := p.WithTraces(jobTraces(t))
		if err != nil {
			t.Fatal(err)
		}
		bound, err := traced.WithRefinement(jobModule(t))
		if err != nil {
			t.Fatal(err)
		}
		checkImport(t, bound, string(bound.Source), "")
		testRefinementModule(t, traced, dir, run)
	}
	t.Run("behavior source and terminal states", func(t *testing.T) {
		p := sample(t, "behavior")
		if !slices.Equal(p.BehaviorServices, []string{"behavior.v1.JobService"}) {
			t.Fatalf("expected one job contract, found %v", p.BehaviorServices)
		}
		checkJob(t, p)
		t.Run("source decisions", func(t *testing.T) { testDecisionModule(t, p, dir, run) })
		// Even a valid replacement (the event name changes) must fail
		// when the new rows no longer describe the original source.
		original := p.data.Behaviors
		for _, changed := range []string{"[]", strings.Replace(original, `"attempt"`, `"other"`, 1)} {
			p.data.Behaviors = changed
			if err := p.render(); err != nil {
				t.Fatal(err)
			}
			check(t, string(p.Source), "decide")
		}
	})
	t.Run("paired job refinement", func(t *testing.T) {
		checkJob(t, pairedJob(t))
	})
	models := map[string]string{}
	for _, name := range []string{"pipeline", "remote", "feedback", "ring", "shard"} {
		p := sample(t, name)
		models[name] = string(p.Source)
		code := models[name]
		if name == "remote" {
			// Exercise the cut checker in the same kernel run as the binary proof.
			code += deploymentDrift
		}
		t.Run("model "+name, func(t *testing.T) {
			checkImport(t, p, code, "")
		})
	}
	t.Run("source and emitted bindings", func(t *testing.T) {
		p := sample(t, "pipeline")
		if err := p.Bind(Evidence{Routes: p.Contract.Routes, Backend: p.Contract.Descriptors.File}); err != nil {
			t.Fatal(err)
		}
		code := string(p.Source)
		checkImport(t, p, code, "")
		for _, bad := range []struct{ name, from, to string }{
			{"lost whole route", "paths : List (List Translation.Decl) := [declarations0]", "paths : List (List Translation.Decl) := []"},
			{"kernel on two paths", "paths : List (List Translation.Decl) := [declarations0]", "paths : List (List Translation.Decl) := [declarations0,declarations0]"},
			{"same budget, different workers", "⟨1,⟨0,0,2,64⟩⟩,\n    ⟨0,⟨0,0,4,32⟩⟩", "⟨1,⟨0,0,4,64⟩⟩,\n    ⟨0,⟨0,0,2,32⟩⟩"},
			{"same type, different handler", "⟨0,⟨0,0,4,32⟩⟩", "⟨2,⟨0,0,4,32⟩⟩"},
			{"omitted final handler", ",\n    ⟨2,⟨0,0,1,16⟩⟩", ""},
			{"drop instead of blocking", "1,0,2,4,32,1,1,2,2", "1,0,2,6,32,1,1,2,2"},
			{"remote instead of local", "1,0,2,4,32,1,1,2,2", "1,0,2,4,32,1,3,2,2"},
			{"external ingress", `"pipeline.v1.BatchRef",""⟩],[]⟩`, `"pipeline.v1.BatchRef",""⟩],[⟨3,1,2,4,16,1,1,2,2,"external","in","pipeline.v1.BatchRef",""⟩]⟩`},
			{"unknown boundary", `"pipeline.v1.BatchRef",""⟩],[]⟩`, `"pipeline.v1.BatchRef",""⟩],[⟨3,9,2,4,16,1,1,2,2,"external","in","pipeline.v1.BatchRef",""⟩]⟩`},
			{"invalid external ring", `"pipeline.v1.BatchRef",""⟩],[]⟩`, `"pipeline.v1.BatchRef",""⟩],[⟨3,1,2,2,7,1,2,0,2,"camera","in","pipeline.v1.BatchRef",""⟩]⟩`},
			{"unknown source port", `16,1,1,2,2,"out","in"`, `16,1,1,2,2,"other","in"`},
			{"wrong target port", `16,1,1,2,2,"out","in"`, `16,1,1,2,2,"out","out"`},
			{"wrong channel message", `16,1,1,2,2,"out","in","pipeline.v1.BatchRef"`, `16,1,1,2,2,"out","in","pipeline.v1.Other"`},
			{"partitioned channel", `"pipeline.v1.BatchRef",""⟩],[]⟩`, `"pipeline.v1.BatchRef","slot"⟩],[]⟩`},
			{"entry capacity drift", `1,2,0,0,0,4,64⟩`, `1,2,0,0,0,4,63⟩`},
			{"unbounded final port", `2,2,0,0,0,0,0⟩,"worker",true,true,true,0,4,1⟩]`, `2,2,0,0,0,1,0⟩,"worker",true,true,true,0,4,1⟩]`},
			{"other unit", `"worker",true,true,true,0,4,6⟩`, `"remote",true,true,true,0,4,6⟩`},
			{"import only", `"worker",true,true,true,0,4,6⟩`, `"worker",false,true,true,0,4,6⟩`},
			{"public pipeline", `"worker",true,true,true,0,4,6⟩`, `"worker",true,true,false,0,4,6⟩`},
			{"duplicate identity", "\"pipeline.v1.InspectService\",\n", "\"pipeline.v1.PublishService\",\n"},
			{"IR identity drift", `⟨"pipeline.v1.InspectService", `, `⟨"pipeline.v1.OtherService", `},
			{"undeclared input type", "⟨1,0,0,2,4,64,", "⟨1,9,0,2,4,64,"},
		} {
			t.Run(bad.name, func(t *testing.T) {
				if strings.Count(code, bad.from) != 1 {
					t.Fatalf("not a unique term: %s", bad.from)
				}
				check(t, strings.Replace(code, bad.from, bad.to, 1), "decide")
			})
		}
		// Replacement used to be rejected only when a separate importing
		// module pinned the old graph. Now the input theorem itself fails.
		check(t, strings.ReplaceAll(code, `"pipeline.v1.InspectService"`, `"pipeline.v1.InferService"`), "decide")
		checkImport(t, p, strings.ReplaceAll(code, "chain0Emitted", "ignoredObservation"), "chain0Emitted")
		checkImport(t, p, strings.Replace(code, "theorem realized", "theorem unclaimed", 1), "realized")
	})
	t.Run("parallel chains with identical types and budgets", func(t *testing.T) {
		// Duplicate the complete path using the same message type, queues,
		// workers and port names. Only the service identities distinguish it.
		src := sample(t, "pipeline").Contract
		fds := proto.CloneOf(src.Descriptors)
		second := func(s string) string { return strings.Replace(s, "pipeline.v1.", "pipeline.v1.Second", 1) }
		for _, f := range fds.File {
			if !src.Files[f.GetName()] {
				continue
			}
			file := proto.GetExtension(f.Options, v2.E_FileArch).(*v2.FileArchOptions)
			top := file.Manifest.Topology
			for _, srv := range f.Service {
				other := proto.CloneOf(srv)
				other.Name = proto.String("Second" + srv.GetName())
				f.Service = append(f.Service, other)
				top.Units[0].Cells = append(top.Units[0].Cells, "pipeline.v1."+other.GetName())
			}
			for _, link := range top.Channels {
				other := proto.CloneOf(link)
				other.Id = "second-" + other.Id
				other.Src.Cell, other.Dst.Cell = second(other.Src.Cell), second(other.Dst.Cell)
				top.Channels = append(top.Channels, other)
			}
		}
		p, err := GenerateForInputs(fds, goLang, func(name string) bool { return src.Files[name] })
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Pipelines) != 2 || p.Pipelines[0].Budget != p.Pipelines[1].Budget {
			t.Fatalf("expected two equal-budget paths, got %+v", p.Pipelines)
		}
		if err := p.Bind(Evidence{Routes: p.Contract.Routes, Backend: fds.File}); err != nil {
			t.Fatal(err)
		}
		code := string(p.Source)
		checkImport(t, p, code, "")
		for _, replaced := range []string{"[bindings1, bindings0]", "[bindings0]", "[bindings0, bindings1, bindings0]"} {
			bad := strings.Replace(code, "[bindings0, bindings1]", replaced, 1)
			if bad == code {
				t.Fatal("missing list of observed routes")
			}
			check(t, bad, "mismatch")
		}
	})
	t.Run("role closure and runtime decisions", func(t *testing.T) {
		fds := serviceContract()
		f := fds.File[0]
		f.Service = f.Service[:1]
		f.Service[0].Method = f.Service[0].Method[:1]
		f.Options = new(descriptorpb.FileOptions)
		proto.SetExtension(f.Options, v2.E_FileArch, &v2.FileArchOptions{Roles: []*v2.RoleSpec{
			{Name: "author", Inherits: []string{"viewer"}},
			{Name: "viewer", Permissions: []string{"read"}},
			{Name: "account", Permissions: []string{"read"}},
		}})
		proto.SetExtension(f.Service[0].Method[0].Options, v2.E_Port, &v2.PortOptions{
			Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{Roles: []string{"viewer"}, Permissions: []string{"read"}}},
		})
		p, err := Generate(fds, goLang)
		if err != nil {
			t.Fatal(err)
		}
		e := Evidence{Backend: fds.File, Server: operations(p.Contract)}
		add := func(auth bool, permissions, roles []string, n, code int, reason string) {
			e.Access = append(e.Access, semantics.AccessTrial{Service: "app.PublicService", Method: "Read",
				Authenticated: auth, Permissions: permissions, Roles: roles, Validations: n, Code: code, Reason: reason})
		}
		read, other := []string{"read"}, []string{"sf_probe_other"}
		add(false, nil, nil, 0, 16, "UNAUTHENTICATED")
		add(true, nil, nil, 0, 7, "PERMISSION_DENIED")
		add(true, other, nil, 0, 7, "PERMISSION_DENIED")
		add(true, read, nil, 0, 7, "ROLE_DENIED")
		add(true, read, other, 0, 7, "ROLE_DENIED")
		add(true, read, []string{"viewer"}, 1, 3, "VALIDATOR")
		add(true, nil, []string{"author"}, 1, 3, "VALIDATOR")
		add(true, nil, []string{"viewer"}, 1, 3, "VALIDATOR")
		add(true, nil, []string{"account"}, 0, 7, "ROLE_DENIED")
		if err = p.Bind(e); err != nil {
			t.Fatal(err)
		}
		code := string(p.Source)
		checkImport(t, p, code, "")
		// Alter a claimed closure, an observed outcome, then the source and
		// all matching rows in tandem. Each must fail in the kernel.
		for _, bad := range []string{
			strings.Replace(code, `"viewer"],["read"]⟩`, `"viewer"],[]⟩`, 1),
			strings.Replace(code, `["author"]⟩,⟨1,3,"VALIDATOR"⟩`, `["author"]⟩,⟨0,7,"ROLE_DENIED"⟩`, 1),
			strings.ReplaceAll(code, `"author"`, `"editor"`),
		} {
			if bad == code {
				t.Fatal("expected a role projection")
			}
			check(t, bad, "decide")
		}
	})
	t.Run("exposure and policy", func(t *testing.T) {
		makeApp := func(t *testing.T, mutate func(*Evidence)) *Proof {
			t.Helper()
			p, err := Generate(serviceContract(), goLang)
			if err != nil {
				t.Fatal(err)
			}
			e := Evidence{Web: true, Backend: p.Contract.Descriptors.File, Client: p.Contract.Descriptors.File}
			for _, m := range operations(p.Contract) {
				if m.Service != "app.PublicService" {
					continue
				}
				e.Server = append(e.Server, m)
				// These observations are intentionally independent of the
				// implementation of the Lean policy evaluator.
				row := func(auth bool, perms, roles []string, n, code int, reason string) {
					e.Access = append(e.Access, semantics.AccessTrial{Service: m.Service, Method: m.Method,
						Authenticated: auth, Permissions: perms, Roles: roles, Validations: n, Code: code, Reason: reason})
				}
				row(false, nil, nil, 0, 16, "UNAUTHENTICATED")
				perms := m.Policy.Permissions
				roles := []string{"reader", "operator"}
				const other = "sf_probe_other"
				row(true, perms[1:], roles, 0, 7, "PERMISSION_DENIED")
				row(true, []string{other, perms[1], perms[2]}, roles, 0, 7, "PERMISSION_DENIED")
				row(true, []string{perms[0], perms[2]}, roles, 0, 7, "PERMISSION_DENIED")
				row(true, []string{perms[0], other, perms[2]}, roles, 0, 7, "PERMISSION_DENIED")
				row(true, perms[:2], roles, 0, 7, "PERMISSION_DENIED")
				row(true, []string{perms[0], perms[1], other}, roles, 0, 7, "PERMISSION_DENIED")
				row(true, perms, nil, 0, 7, "ROLE_DENIED")
				row(true, perms, []string{other}, 0, 7, "ROLE_DENIED")
				row(true, perms, roles[:1], 1, 3, "VALIDATOR")
				row(true, perms, roles[1:], 1, 3, "VALIDATOR")
				e.SDK = append(e.SDK, m)
				if !m.ClientStream {
					e.Browser = append(e.Browser, m)
				}
			}
			if mutate != nil {
				mutate(&e)
			}
			if err = p.Bind(e); err != nil {
				t.Fatal(err)
			}
			return p
		}
		p := makeApp(t, nil)
		checkImport(t, p, string(p.Source), "")
		t.Run("coordinated reader and observer drift", func(t *testing.T) {
			// Change every source method, server, SDK, browser and access
			// trial at once. The old theorem set still accepts this change.
			// Only the independently decoded service options distinguish it.
			code := string(p.Source)
			changed := strings.ReplaceAll(code, `"read"`, `"view"`)
			if strings.Count(code, `"read"`) < 10 {
				t.Fatal("expected repeated source and runtime permission evidence")
			}
			i, j := strings.Index(changed, "theorem fromProtobuf :"), strings.Index(changed, "def paths :")
			if i < 0 || i >= j {
				t.Fatal("missing binary proof boundary")
			}
			check(t, changed[:i]+changed[j:], "")
			check(t, changed, "decide failed for raw Protobuf")
			checkImport(t, p, code[:i]+code[j:], "fromProtobuf")
		})
		t.Run("paired applications", func(t *testing.T) {
			n, err := p.Retarget(v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Pair(p, p); err == nil || !strings.Contains(err.Error(), "backends") {
				t.Fatalf("paired two Go backends: %v", err)
			}
			if _, err := Pair(p, n); err == nil || !strings.Contains(err.Error(), "observations") {
				t.Fatalf("paired model without observing Node: %v", err)
			}
			var e Evidence
			makeApp(t, func(observed *Evidence) { e = *observed })
			e.Client = nil
			if err := n.Bind(e); err != nil {
				t.Fatal(err)
			}
			pair, err := Pair(p, n)
			if err != nil {
				t.Fatal(err)
			}
			swapped, err := Pair(n, p)
			if err != nil || !bytes.Equal(pair.Source, swapped.Source) || !bytes.Equal(pair.obligations, swapped.obligations) {
				t.Fatalf("paired proof depends on target order: %v", err)
			}
			source := string(pair.Source)
			checkImport(t, pair, source, "")
			// Keep both application proofs and the audit, but omit a cross-target claim.
			checkImport(t, pair, strings.Replace(source, "theorem admission", "theorem unused", 1), "Comparison.admission")
			// Replacing a common claim in just the peer must also be caught.
			checkImport(t, pair, strings.Replace(source, "theorem foreignRoleDenied", "theorem unused", 1), "foreignRoleDenied")
			// A different model can have exactly the same wire and policy rows.
			other := proto.CloneOf(n.Contract.Descriptors)
			other.File[0].Options = &descriptorpb.FileOptions{JavaPackage: proto.String("changed")}
			m, err := Generate(other, n.Contract.Target)
			if err != nil {
				t.Fatal(err)
			}
			if err = m.Bind(e); err != nil {
				t.Fatal(err)
			}
			if _, err := Pair(p, m); err == nil || !strings.Contains(err.Error(), "descriptor set") {
				t.Fatalf("different model provenance accepted: %v", err)
			}
		})
		t.Run("all RPCs missing on both sides", func(t *testing.T) {
			q := makeApp(t, nil)
			checkOmission(t, q, &q.data.Methods, &q.data.Server, &q.data.SDK, &q.data.Browser, &q.data.Access)
		})
		// Change source and every observed copy together. Equality alone
		// would accept an impossible backoff or self-referencing rollback.
		term := `⟨"tx",3,10,100,".app.PublicService.Upload"⟩`
		if strings.Count(string(p.Source), term) != 4 {
			t.Fatal("expected workflow in source and all three surfaces")
		}
		for _, invalid := range []string{`⟨"tx",3,101,100,"Upload"⟩`, `⟨"tx",3,10,100,"Read"⟩`, `⟨"tx",3,10,100,"app.HiddenService.Upload"⟩`} {
			check(t, strings.ReplaceAll(string(p.Source), term, invalid), "decide")
		}
		// Change the descriptor projection and all observations together.
		// Only the independent Lean rule for the write's service can reject it.
		lost := strings.ReplaceAll(string(p.Source), `,true,⟨"",0,0,0,""⟩`, `,false,⟨"",0,0,0,""⟩`)
		if lost == string(p.Source) {
			t.Fatal("expected a write that invalidates the same service's read")
		}
		check(t, lost, "decide")
		for name, mutation := range map[string]func(*Evidence){
			"wrong cache effect":         func(e *Evidence) { e.Server[1].Policy.InvalidatesCache = false },
			"missing all trials":         func(e *Evidence) { e.Access = nil },
			"lost challenge":             func(e *Evidence) { e.Access = e.Access[1:] },
			"validation before login":    func(e *Evidence) { e.Access[0].Validations++ },
			"wrong permission outcome":   func(e *Evidence) { e.Access[1].Code = 3 },
			"same size wrong grant":      func(e *Evidence) { e.Access[2].Validations++ },
			"unrelated role":             func(e *Evidence) { e.Access[8].Validations++ },
			"wrong reason only":          func(e *Evidence) { e.Access[7].Reason = "PERMISSION_DENIED" },
			"repeated validation":        func(e *Evidence) { e.Access[9].Validations++ },
			"replaced alternative role":  func(e *Evidence) { e.Access[10].Roles = e.Access[9].Roles },
			"lost method":                func(e *Evidence) { e.Server = e.Server[1:] },
			"unregistered client method": func(e *Evidence) { e.SDK = e.SDK[1:] },
			"exposed internal": func(e *Evidence) {
				e.Server = append(e.Server, semantics.Endpoint{Service: "app.HiddenService", Method: "Read"})
			},
			"browser upload":         func(e *Evidence) { e.Browser = e.SDK },
			"lost transaction":       func(e *Evidence) { e.SDK[0].Policy.Transaction = "" },
			"retry count":            func(e *Evidence) { e.Server[0].Policy.RetryMaxAttempts++ },
			"lost compensation":      func(e *Evidence) { e.Browser[0].Policy.CompensationMethod = "" },
			"wrong response":         func(e *Evidence) { e.Server[0].Output = "app.Request" },
			"lost stream flag":       func(e *Evidence) { e.SDK[1].ClientStream = false },
			"secret became public":   func(e *Evidence) { e.Server[0].Policy.Public = true },
			"permission disappeared": func(e *Evidence) { e.Browser[0].Policy.Permissions = nil },
		} {
			t.Run(name, func(t *testing.T) { check(t, string(makeApp(t, mutation).Source), "decide") })
		}
	})
	t.Run("error contract", func(t *testing.T) {
		f := &descriptorpb.FileDescriptorProto{
			Name: proto.String("app.proto"), Package: proto.String("app"), Syntax: proto.String("proto3"),
			Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("TestService")}},
		}
		f.MessageType = []*descriptorpb.DescriptorProto{{Name: proto.String("Request")}}
		f.Service[0].Method = []*descriptorpb.MethodDescriptorProto{{
			Name: proto.String("Read"), InputType: proto.String(".app.Request"), OutputType: proto.String(".app.Request"),
		}}
		e := &descriptorpb.EnumDescriptorProto{Name: proto.String("ErrorReason"), Options: &descriptorpb.EnumOptions{AllowAlias: proto.Bool(true)}}
		f.EnumType = append(f.EnumType, e)
		add := func(name string, n int32) *descriptorpb.EnumValueOptions {
			o := new(descriptorpb.EnumValueOptions)
			e.Value = append(e.Value, &descriptorpb.EnumValueDescriptorProto{Name: proto.String(name), Number: proto.Int32(n), Options: o})
			return o
		}
		proto.SetExtension(e.Options, kerrors.E_DefaultCode, int32(503))
		add("UNSPECIFIED", 0)
		o := add("BUSY", 1)
		proto.SetExtension(o, v1.E_Error, &v1.ErrorOptions{Message: "old", I18NKey: "retry", Retryable: true, HttpStatus: 404})
		proto.SetExtension(o, v2.E_ErrorContract, &v2.ErrorContractOptions{StatusCode: 400, Message: "95% 负载", FaultClass: v2.FaultClass_FAULT_CLASS_TRANSIENT})
		proto.SetExtension(o, kerrors.E_Code, int32(429))
		add("ALIAS", 1)
		internal := add("IDEMPOTENCY_CONFLICT", 2)
		proto.SetExtension(internal, kerrors.E_Code, int32(500))
		proto.SetExtension(internal, v2.E_ErrorContract, &v2.ErrorContractOptions{Message: "private", I18NKey: " unsafe"})
		contract := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{f}}
		observed := []semantics.Fault{
			{Enum: "app.ErrorReason", Name: "BUSY", Number: 1, Reason: "BUSY", Status: 429, GRPCCode: 8, Message: "95% 负载", I18nKey: "retry", Retryable: true, FaultClass: 2},
			{Enum: "app.ErrorReason", Name: "ALIAS", Number: 1, Reason: "BUSY", Status: 503, GRPCCode: 14},
			{Enum: "app.ErrorReason", Name: "IDEMPOTENCY_CONFLICT", Number: 2, Reason: "IDEMPOTENCY_CONFLICT", Status: 500, GRPCCode: 13, Message: "private", I18nKey: " unsafe"},
		}
		replies := []semantics.Response{
			{Enum: "app.ErrorReason", Name: "BUSY", Code: 8, Message: "95% 负载", Reason: "BUSY", I18nKey: "retry", Retryable: "true", FaultClass: "2"},
			{Enum: "app.ErrorReason", Name: "ALIAS", Code: 14, Reason: "BUSY"},
			{Enum: "app.ErrorReason", Name: "IDEMPOTENCY_CONFLICT", Code: 13, Message: "internal server error", Reason: "IDEMPOTENCY_CONFLICT"},
		}
		makeApp := func(t *testing.T, drift func([]semantics.Fault)) *Proof {
			t.Helper()
			p, err := Generate(contract, goLang)
			if err != nil {
				t.Fatal(err)
			}
			rows := slices.Clone(observed)
			if drift != nil {
				drift(rows)
			}
			// Both compilers can be wrong in exactly the same way.
			ops := operations(p.Contract)
			if err = p.Bind(Evidence{Web: true, Backend: contract.File, Client: contract.File, Server: ops, SDK: ops, Browser: ops,
				Access:        []semantics.AccessTrial{{Service: "app.TestService", Method: "Read", Validations: 1, Code: 3, Reason: "VALIDATOR"}},
				BackendFaults: rows, ClientFaults: rows, BackendResponses: replies, ClientResponses: replies}); err != nil {
				t.Fatal(err)
			}
			return p
		}
		good := makeApp(t, nil)
		checkImport(t, good, string(good.Source), "")
		for name, drift := range map[string]func([]semantics.Response){
			"hidden message leaked":     func(rs []semantics.Response) { rs[2].Message = "private" },
			"internal reason collision": func(rs []semantics.Response) { rs[2].Code = 6 },
			"unsafe header":             func(rs []semantics.Response) { rs[2].I18nKey = " unsafe" },
			"missing retry header":      func(rs []semantics.Response) { rs[0].Retryable = "" },
			"alias header":              func(rs []semantics.Response) { rs[1].Reason = "ALIAS" },
		} {
			t.Run(name, func(t *testing.T) {
				changed := slices.Clone(replies)
				drift(changed)
				code := string(good.Source)
				if strings.Count(code, responseRows(replies)) != 2 {
					t.Fatal("expected independent server and SDK replies")
				}
				check(t, strings.ReplaceAll(code, responseRows(replies), responseRows(changed)), "decide")
			})
		}
		for name, drift := range map[string]func([]semantics.Fault){
			"alias name as canonical":  func(fs []semantics.Fault) { fs[1].Reason = fs[1].Name },
			"enum default beats value": func(fs []semantics.Fault) { fs[0].Status, fs[0].GRPCCode = 503, 14 },
			"missing retry":            func(fs []semantics.Fault) { fs[0].Retryable = false },
			"missing class":            func(fs []semantics.Fault) { fs[0].FaultClass = 0 },
			"stale message":            func(fs []semantics.Fault) { fs[0].Message = "old" },
			"success code":             func(fs []semantics.Fault) { fs[0].GRPCCode = 0 },
		} {
			t.Run(name, func(t *testing.T) { check(t, string(makeApp(t, drift).Source), "decide") })
		}
	})
	t.Run("wire correspondence", func(t *testing.T) {
		sample := sample(t, "wire")
		proof := func(t *testing.T, mutate func(*descriptorpb.FileDescriptorProto), backend bool) string {
			t.Helper()
			p, err := GenerateForInputs(sample.Contract.Descriptors, goLang, func(path string) bool { return sample.Contract.Files[path] })
			if err != nil {
				t.Fatal(err)
			}
			ops := operations(p.Contract)
			e := Evidence{Web: true, Backend: proto.CloneOf(p.Contract.Descriptors).File, Client: proto.CloneOf(p.Contract.Descriptors).File, SDK: ops, Browser: ops, Server: ops}
			for _, op := range ops {
				e.Access = append(e.Access, semantics.AccessTrial{Service: op.Service, Method: op.Method, Validations: 1, Code: 3, Reason: "VALIDATOR"})
			}
			files := e.Client
			if backend {
				files = e.Backend
			}
			if mutate != nil {
				for _, file := range files {
					if p.Contract.Files[file.GetName()] {
						mutate(file)
					}
				}
			}
			if err = p.Bind(e); err != nil {
				t.Fatal(err)
			}
			if mutate == nil {
				checkImport(t, p, string(p.Source), "")
			}
			return string(p.Source)
		}
		proof(t, nil, false)
		for i, drift := range []struct {
			name   string
			mutate func(*descriptorpb.FileDescriptorProto)
		}{
			{"field number", func(f *descriptorpb.FileDescriptorProto) { f.MessageType[0].Field[0].Number = proto.Int32(3) }},
			{"wire compatible scalar", func(f *descriptorpb.FileDescriptorProto) {
				f.MessageType[1].Field[4].Type = descriptorpb.FieldDescriptorProto_TYPE_UINT64.Enum()
			}},
			{"proto3 optional", func(f *descriptorpb.FileDescriptorProto) { f.MessageType[1].Field[0].Proto3Optional = nil }},
			{"oneof grouping", func(f *descriptorpb.FileDescriptorProto) { f.MessageType[1].Field[1].OneofIndex = nil }},
			{"enum renumber", func(f *descriptorpb.FileDescriptorProto) { f.EnumType[0].Value[1].Number = proto.Int32(91) }},
			{"nested map", func(f *descriptorpb.FileDescriptorProto) {
				f.MessageType[1].NestedType[0].NestedType[0].Options.MapEntry = nil
			}},
			{"json name", func(f *descriptorpb.FileDescriptorProto) {
				f.MessageType[0].Field[1].JsonName = proto.String("renamed")
			}},
			{"list became singular", func(f *descriptorpb.FileDescriptorProto) {
				f.MessageType[0].Field[0].Label = descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()
			}},
			{"packing option", func(f *descriptorpb.FileDescriptorProto) {
				f.MessageType[1].Field[12].Options = &descriptorpb.FieldOptions{Packed: proto.Bool(false)}
			}},
		} {
			t.Run(drift.name, func(t *testing.T) { check(t, proof(t, drift.mutate, i%2 == 0), "decide") })
		}
	})
	t.Run("mailbox contract", func(t *testing.T) {
		makeApp := func(t *testing.T, mutate func(*semantics.Worker)) *Proof {
			t.Helper()
			p, err := Generate(actorContract(), goLang)
			if err != nil {
				t.Fatal(err)
			}
			w := semantics.Worker{Service: "app.CountService", Input: "app.Command", State: "app.Counter", KeyField: "key", Capacity: 3, Parallelism: 1, Shards: 4}
			if mutate != nil {
				mutate(&w)
			}
			if err = p.Bind(Evidence{Workers: []semantics.Worker{w}, Backend: p.Contract.Descriptors.File}); err != nil {
				t.Fatal(err)
			}
			return p
		}
		p := makeApp(t, nil)
		checkImport(t, p, string(p.Source), "")
		t.Run("both mailboxes absent", func(t *testing.T) {
			checkOmission(t, p, &p.data.Actors, &p.data.Mailboxes)
		})
		for name, drift := range map[string]func(*semantics.Worker){
			"workers":           func(w *semantics.Worker) { w.Parallelism++ },
			"shards":            func(w *semantics.Worker) { w.Shards = 1 },
			"implicit capacity": func(w *semantics.Worker) { w.Capacity = 256 },
			"pressure":          func(w *semantics.Worker) { w.Block = true },
			"key":               func(w *semantics.Worker) { w.KeyField = "other" },
			"state":             func(w *semantics.Worker) { w.State = w.Input },
			"input":             func(w *semantics.Worker) { w.Input = w.State },
		} {
			t.Run(name, func(t *testing.T) { check(t, string(makeApp(t, drift).Source), "decide") })
		}
	})
	t.Run("standalone mailbox binding", func(t *testing.T) {
		fds := actorContract()
		opts := proto.GetExtension(fds.File[0].Service[0].Options, v2.E_Cell).(*v2.CellOptions)
		opts.Concurrency = &v2.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE}
		opts.State = nil
		opts.Ports[0].Backpressure = nil
		p, err := Generate(fds, goLang)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Bind(Evidence{Backend: fds.File}); err == nil || !strings.Contains(err.Error(), "standalone") {
			t.Fatalf("ignored missing standalone stage: %v", err)
		}
		w := semantics.Worker{Service: "app.CountService", Input: "app.Command", Capacity: 256, Parallelism: 1, Shards: 1, Block: true}
		if err = p.Bind(Evidence{Workers: []semantics.Worker{w}, Backend: fds.File}); err != nil {
			t.Fatal(err)
		}
		code := string(p.Source)
		checkImport(t, p, code, "")
		t.Run("both operators absent", func(t *testing.T) {
			checkOmission(t, p, &p.data.Operators, &p.data.Workers)
		})
		for _, drift := range []string{"1,1,1,true", "256,4,1,true", "256,1,2,true", "256,1,1,false"} {
			t.Run(drift, func(t *testing.T) {
				check(t, strings.Replace(code, "256,1,1,true", drift, 1), "decide")
			})
		}
	})
	t.Run("imported command", func(t *testing.T) {
		fds := actorContract()
		file := fds.File[0]
		file.Dependency = []string{"external.proto"}
		external := &descriptorpb.FileDescriptorProto{
			Name: proto.String("external.proto"), Package: proto.String("ext"), Syntax: proto.String("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{file.MessageType[0], {Name: proto.String("Unused")}},
		}
		file.MessageType = file.MessageType[1:]
		fds.File = []*descriptorpb.FileDescriptorProto{external, file}
		opts := proto.GetExtension(file.Service[0].Options, v2.E_Cell).(*v2.CellOptions)
		opts.Ports[0].MessageType = "ext.Command"
		proof := func() *Proof {
			p, err := GenerateForInputs(fds, goLang, func(path string) bool { return path == "count.proto" })
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(p.Source, []byte(`⟨"ext.Command","external.proto"`)) || bytes.Contains(p.Source, []byte("Unused")) {
				t.Fatal("missing used or included unused external type")
			}
			return p
		}
		w := semantics.Worker{Service: "app.CountService", Input: "ext.Command", State: "app.Counter", KeyField: "key", Capacity: 3, Parallelism: 1, Shards: 4}
		e := Evidence{Workers: []semantics.Worker{w}, Backend: []*descriptorpb.FileDescriptorProto{file}}
		if err := proof().Bind(e); err == nil || !strings.Contains(err.Error(), "ext.Command") {
			t.Fatalf("missing imported field accepted: %v", err)
		}
		e.Backend = fds.File
		p := proof()
		if err := p.Bind(e); err != nil {
			t.Fatal(err)
		}
		checkImport(t, p, string(p.Source), "")
		p = proof()
		e.Backend = proto.CloneOf(fds).File
		e.Backend[0].MessageType[0].Field[0].Type = descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum()
		if err := p.Bind(e); err != nil {
			t.Fatal(err)
		}
		check(t, string(p.Source), "decide")
	})
	t.Run("unbound sharded mailbox cannot disappear", func(t *testing.T) {
		fds := actorContract()
		fds.File[0].MessageType[0].Field[0].Type = descriptorpb.FieldDescriptorProto_TYPE_UINT64.Enum()
		p, err := Generate(fds, goLang)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Actors) != 0 || !slices.Equal(p.Unbound, []string{"app.CountService"}) {
			t.Fatalf("missing coverage gap: %v", p.Unbound)
		}
		if err = p.Bind(Evidence{Backend: fds.File}); err != nil {
			t.Fatal(err)
		}
		body := string(p.Source)
		checkImport(t, p, body, "")
		forged := strings.Replace(body, `def unbound : List String := ["app.CountService"]`, `def unbound : List String := []`, 1)
		if forged == body {
			t.Fatal("missing gap witness")
		}
		check(t, forged, "decide")
	})
	t.Run("coordinated pipeline change against independent bytes", func(t *testing.T) {
		original := sample(t, "pipeline")
		altered := proto.CloneOf(original.Contract.Descriptors)
		for _, f := range altered.File {
			if !original.Contract.Files[f.GetName()] {
				continue
			}
			for _, srv := range f.Service {
				cell := proto.GetExtension(srv.Options, v2.E_Cell).(*v2.CellOptions)
				cell.Concurrency.Parallelism++
			}
		}
		p, err := GenerateForSnapshot(altered, original.snapshot, goLang, func(path string) bool { return original.Contract.Files[path] })
		if err != nil {
			t.Fatal(err)
		}
		if p.Pipelines[0].Budget != original.Pipelines[0].Budget+3 {
			t.Fatal("failed to mutate all stages")
		}
		if err := p.Bind(Evidence{Routes: p.Contract.Routes, Backend: altered.File}); err != nil {
			t.Fatal(err)
		}
		code := string(p.Source)
		i, j := strings.Index(code, "theorem fromProtobuf :"), strings.Index(code, "def paths :")
		if i < 0 || i >= j {
			t.Fatal("missing binary proof boundary")
		}
		check(t, code[:i]+code[j:], "")
		check(t, code, "decide failed for raw Protobuf")
	})
	t.Run("reused file read", func(t *testing.T) {
		set := serviceContract()
		f := set.File[0]
		f.SourceCodeInfo = &descriptorpb.SourceCodeInfo{Location: []*descriptorpb.SourceCodeInfo_Location{
			{Path: []int32{5, 0, 2, 0}, Span: []int32{1, 1, 20}, LeadingComments: proto.String("keep this record")},
			{Path: []int32{6, 0}, Span: []int32{2, 0, 20}, LeadingComments: proto.String("a service comment")},
		}}
		p, err := Generate(set, goLang)
		if err != nil {
			t.Fatal(err)
		}
		p.data.FileHints = fileWitnesses(p.snapshot, map[string]bool{f.GetName(): true})
		if p.data.FileHints == "" {
			t.Fatal("no file witness")
		}
		if err = p.render(); err != nil {
			t.Fatal(err)
		}
		checkImport(t, p, string(p.Source), "")
		packets, err := servicePackets(p.snapshot)
		if err != nil {
			t.Fatal(err)
		}
		a, err := archir.BuildForInputs(set, goLang, nil)
		if err != nil {
			t.Fatal(err)
		}
		p.data.ChunkProof = serviceChunks(a, p.Contract, packets)
		if p.data.ChunkProof == nil {
			t.Fatal("missing service packet witness")
		}
		if err = p.render(); err != nil {
			t.Fatal(err)
		}
		checkImport(t, p, string(p.Source), "")
		// Changing just the ownership bit invalidates the entire hint.
		mutated := strings.Replace(p.data.FileHints, "true,", "false,", 1)
		if mutated == p.data.FileHints {
			t.Fatal("missing root bit")
		}
		check(t, strings.Replace(string(p.Source), p.data.FileHints, mutated, 1), "decide failed for raw Protobuf file contents")
	})
	t.Run("multi-block service decoding", func(t *testing.T) {
		set := serviceContract()
		f := set.File[0]
		for i := 0; i < servicesPerChunk; i++ {
			f.Service = append(f.Service, &descriptorpb.ServiceDescriptorProto{Name: proto.String(fmt.Sprintf("Extra%04dService", i))})
		}
		p, err := Generate(set, goLang)
		if err != nil {
			t.Fatal(err)
		}
		source := string(p.Source)
		if strings.Count(source, "Protobuf.read_append readBlock0 readBlock1") != 1 {
			t.Fatal("missing append proof")
		}
		checkImport(t, p, source, "")
		for _, mutation := range []string{"readBlock0 readBlock0", "readBlock1 readBlock0"} {
			check(t, strings.Replace(source, "readBlock0 readBlock1", mutation, 1), "decide")
		}
	})
	t.Run("long synchronous chain", func(t *testing.T) {
		// A legal graph can exceed the elaborator's default recursion
		// depth both in decide and when comparing the imported literals.
		const n = 1024
		file := &descriptorpb.FileDescriptorProto{Name: proto.String("chain.proto"), Package: proto.String("chain.v1"), Syntax: proto.String("proto3")}
		for i := range n {
			svc := &descriptorpb.ServiceDescriptorProto{Name: proto.String(fmt.Sprintf("S%04dService", i)), Options: new(descriptorpb.ServiceOptions)}
			if i > 0 {
				proto.SetExtension(svc.Options, v2.E_Cell, &v2.CellOptions{DependsOn: []string{fmt.Sprintf("chain.v1.S%04dService", i-1)}})
			}
			file.Service = append(file.Service, svc)
		}
		p, err := Generate(&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{file}}, goLang)
		if err != nil || p.Cells != n || p.Synchronous != n-1 {
			t.Fatalf("incomplete graph: %v", err)
		}
		checkImport(t, p, string(p.Source), "")
	})
	for _, tc := range []struct{ name, model, old, replacement, rejection string }{
		{"missing application", "pipeline", models["pipeline"], "import SfCore\n#audit_sfcore\n", "Application"},
		{"missing source theorem", "pipeline", "theorem completeInput", "theorem ignoredCompleteInput", "completeInput"},
		{"missing drainage proof", "pipeline", "chain0DrainAll", "chain0Other", "chain0DrainAll"},
		{"unrelated valid graph", "pipeline", "ranks := [0, 0, 0]", "ranks := [0, 1, 0]", "rfl"},
		{"weaker claim", "remote", "theorem valid : model.Safe := Certificate.sound model (by decide +kernel)", "theorem valid : True := trivial", "model.Safe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if strings.Count(models[tc.model], tc.old) != 1 {
				t.Fatalf("test must mutate exactly one term: %s", tc.old)
			}
			checkImport(t, sample(t, tc.model), strings.Replace(models[tc.model], tc.old, tc.replacement, 1), tc.rejection)
		})
	}
	for _, m := range []struct{ name, old, new string }{
		{"missing endpoint", "⟨1, 0, false", "⟨1, 99, false"},
		{"empty queue", "some 32", "some 0"},
		{"wrong queue", "some 32", "some 33"},
		{"extra edge", "⟨0, 2, false, some 16⟩", "⟨0, 2, false, some 16⟩, ⟨0, 1, false, some 16⟩"},
		{"repeated edge", "⟨0, 2, false, some 16⟩", "⟨0, 2, false, some 16⟩, ⟨0, 2, false, some 16⟩"},
		{"reverse route", "[1, 0, 2]", "[2, 0, 1]"},
		{"zero parallelism", "0, 0, 4, 32", "0, 0, 0, 32"},
		{"mismatched message", "0, 0, 4, 32", "1, 0, 4, 32"},
		{"wrong budget", " = 119", " = 118"},
		{"cycle", "⟨2, 0, true", "⟨2, 1, true"},
		{"false rank", "[0, 2, 1, 0]", "[0, 1, 2, 0]"},
	} {
		t.Run(m.name, func(t *testing.T) {
			code := models["pipeline"]
			if !strings.Contains(code, m.old) {
				code = models["remote"]
			}
			if strings.Count(code, m.old) != 1 {
				t.Fatalf("mutation no longer targets one term: %q", m.old)
			}
			check(t, strings.Replace(code, m.old, m.new, 1), "decide")
		})
	}
	for i, decl := range []string{"private axiom bad : False", "theorem bad : False := by sorry"} {
		t.Run(fmt.Sprintf("untrusted proof %d", i), func(t *testing.T) {
			code := strings.Replace(models["pipeline"], "#audit_sfcore", decl+"\n#audit_sfcore", 1)
			check(t, code, "unexpected axiom dependencies")
		})
	}
}

func operations(s *semantics.Source) []semantics.Endpoint {
	var ops []semantics.Endpoint
	for _, m := range sourceOperations(s) {
		ops = append(ops, m.Endpoint)
	}
	return ops
}

func serviceContract() *descriptorpb.FileDescriptorSet {
	file := &descriptorpb.FileDescriptorProto{Name: proto.String("service.proto"), Package: proto.String("app"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Request")}, {Name: proto.String("Response")}}}
	for _, name := range []string{"PublicService", "HiddenService"} {
		s := &descriptorpb.ServiceDescriptorProto{Name: proto.String(name), Options: new(descriptorpb.ServiceOptions)}
		proto.SetExtension(s.Options, v2.E_Cell, &v2.CellOptions{Internal: name == "HiddenService"})
		for _, method := range []string{"Read", "Upload"} {
			o := new(descriptorpb.MethodOptions)
			proto.SetExtension(o, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{
				Roles: []string{"reader", "operator"}, Permissions: []string{"read", "\"\nend Application\naxiom bad : False\n--", "读取"}}}})
			if name == "PublicService" && method == "Read" {
				policy := proto.GetExtension(o, v2.E_Port).(*v2.PortOptions).Policy
				policy.Cache = &v2.CachePolicySpec{TtlSeconds: 10}
				policy.Transaction, policy.CompensationMethod = "tx", ".app.PublicService.Upload"
				policy.Retry = &v2.RetryBackoffSpec{MaxAttempts: 3, InitialBackoffMs: 10, MaxBackoffMs: 100}
			}
			s.Method = append(s.Method, &descriptorpb.MethodDescriptorProto{Name: proto.String(method), InputType: proto.String(".app.Request"),
				OutputType: proto.String(".app.Response"), Options: o, ClientStreaming: proto.Bool(method == "Upload")})
		}
		file.Service = append(file.Service, s)
	}
	return &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{file}}
}

func actorContract() *descriptorpb.FileDescriptorSet {
	msg := &descriptorpb.DescriptorProto{Name: proto.String("Command"), Field: []*descriptorpb.FieldDescriptorProto{{
		Name: proto.String("key"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
	}}}
	s := &descriptorpb.ServiceDescriptorProto{Name: proto.String("CountService"), Options: new(descriptorpb.ServiceOptions)}
	proto.SetExtension(s.Options, v2.E_Cell, &v2.CellOptions{Internal: true, State: &v2.StateSpec{
		AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_OWNED_EXCLUSIVE, StateMessage: "app.Counter"},
		Concurrency: &v2.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED, PartitionKeyExpr: "msg.key"},
		Ports: []*v2.PortDeclaration{{PortName: "in", Direction: v2.PortDirection_PORT_DIRECTION_IN, MessageType: "app.Command",
			Backpressure: &v2.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST, Capacity: 3}}},
	})
	file := &descriptorpb.FileDescriptorProto{Name: proto.String("count.proto"), Package: proto.String("app"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{msg, {Name: proto.String("Counter")}}, Service: []*descriptorpb.ServiceDescriptorProto{s}}
	return &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{file}}
}
