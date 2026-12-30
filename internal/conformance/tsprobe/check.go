// Package tsprobe checks emitted Protobuf-ES descriptors, Connect clients and
// Node registration against the source contract without starting an app.
package tsprobe

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/semantics"
	scripts "schema-first-demo/tools/tsprobe"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Result is runtime evidence from the emitted modules. Browser omits RPCs
// requiring request streams. Registered, Access, Routes and Workers apply to Node.
type Result struct {
	Raw                      []byte                              `json:"-"`
	WireRaw                  []byte                              `json:"-"`
	Descriptors              []*descriptorpb.FileDescriptorProto `json:"-"`
	Routes                   []semantics.Route
	Workers                  []semantics.Worker
	Faults                   []semantics.Fault
	Responses                []semantics.Response
	Access                   []semantics.AccessTrial
	SDK, Browser, Registered []semantics.Endpoint
}

type observation struct {
	Files            map[string][]byte
	Wire             map[string][]byte
	WireError        string
	Builtins         []string
	Services, Hosted []string
	Result
}

// Only the opt-in CRUD starter owns src/gen/resource.ts. A hand-written
// service with methods named Create, Get, etc. need not provide this client.
type resourceContract struct{ Service, Message, Domain, Table string }

func starter(source *semantics.Source) (*resourceContract, error) {
	var found *resourceContract
	for _, c := range source.Cells {
		if !c.LocalFile || c.Internal || c.Language != source.Target {
			continue
		}
		legacy, _ := proto.GetExtension(c.Descriptor.GetOptions(), v1.E_Service).(*v1.ServiceOptions)
		kind, ok := c.Cell.GetMeta()["sf.starter"]
		if !ok {
			kind = legacy.GetMeta()["sf.starter"]
		}
		if kind != "crud" {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("ambiguous CRUD clients %s and %s", found.Service, c.Name)
		}
		found = &resourceContract{
			Service: c.Name, Message: c.Cell.GetState().GetStateMessage(),
			Domain: cmp.Or(c.Cell.GetDomain(), legacy.GetDomain()), Table: strings.TrimPrefix(c.Storage, "db:"),
		}
	}
	return found, nil
}

// Check runs against the project's own TypeScript, Protobuf-ES and Connect
// installations. The Node process compares a new in-memory emit to .build.
func Check(ctx context.Context, web string, fds *descriptorpb.FileDescriptorSet, source *semantics.Source, node bool) (*Result, error) {
	mode := "browser"
	if node {
		mode = "node"
	}
	return check(ctx, web, fds, source, mode)
}

// CheckBrowserSDK checks a standalone sdk.ts tree as shipped to an application.
// The application supplies the compiler and plugins through its node_modules.
func CheckBrowserSDK(ctx context.Context, web string, fds *descriptorpb.FileDescriptorSet, source *semantics.Source) (*Result, error) {
	return check(ctx, web, fds, source, "sdk")
}

func check(ctx context.Context, web string, fds *descriptorpb.FileDescriptorSet, source *semantics.Source, mode string) (*Result, error) {
	timeout, err := probeTimeout(os.Getenv("SF_TS_PROBE_TIMEOUT"))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	node := mode == "node"
	refs, err := source.ReferencedTypes()
	if err != nil {
		return nil, fmt.Errorf("TypeScript wire types: %w", err)
	}
	crud, err := starter(source)
	if err != nil {
		return nil, err
	}
	wire, err := samples(source, refs)
	if err != nil {
		return nil, fmt.Errorf("TypeScript wire samples: %w", err)
	}
	challenge, err := json.Marshal(wire.input)
	if err != nil {
		return nil, fmt.Errorf("encode TypeScript wire challenge: %w", err)
	}
	input, err := json.Marshal(struct {
		Refs    map[string]bool
		Grants  []semantics.Grant
		Starter *resourceContract
		Wire    json.RawMessage
	}{refs, source.Grants, crud, challenge})
	if err != nil {
		return nil, err
	}
	out, err := runNode(ctx, web, input, "--experimental-vm-modules", "--no-warnings", "--input-type=module", "-e", scripts.Probe+"\n"+scripts.Cache, mode)
	if err != nil {
		return nil, fmt.Errorf("TypeScript probe: %w", err)
	}
	var got observation
	// Preserve the process output before decoding, projection and sorting.
	got.Raw = out
	got.WireRaw = challenge
	dec := json.NewDecoder(bytes.NewReader(out))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&got); err != nil {
		return nil, fmt.Errorf("decode TypeScript probe: %w", err)
	}
	if err := got.checkFiles(fds, source); err != nil {
		return nil, fmt.Errorf("Protobuf-ES: %w", err)
	}
	if got.WireError != "" {
		return nil, fmt.Errorf("Protobuf-ES wire: %s", got.WireError)
	}
	if err := wire.check(got.Wire); err != nil {
		return nil, fmt.Errorf("Protobuf-ES wire: %w", err)
	}
	if err := got.checkEndpoints(source, node); err != nil {
		return nil, fmt.Errorf("compiled Connect clients: %w", err)
	}
	if node {
		// Match Registered while keeping each method's challenge order intact.
		slices.SortStableFunc(got.Access, func(a, b semantics.AccessTrial) int {
			return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Method, b.Method))
		})
		slices.SortFunc(got.Routes, func(a, b semantics.Route) int { return cmp.Compare(a.Entry, b.Entry) })
		slices.SortFunc(got.Workers, func(a, b semantics.Worker) int { return cmp.Compare(a.Service, b.Service) })
		if err := semantics.CompareRoutes(source.Routes, got.Routes); err != nil {
			return nil, fmt.Errorf("compiled Node registration: %w", err)
		}
	}
	// Check erased types last. Runtime wire/binding drift has more specific
	// diagnostics and should be reported before comparing declarations.
	if err := checkDeclarations(ctx, web, fds, got.Descriptors, got.Builtins, mode); err != nil {
		return nil, fmt.Errorf("Protobuf-ES declarations: %w", err)
	}
	return &got.Result, nil
}

// One budget covers the in-memory emit, wire observations and declaration
// comparison. An earlier caller deadline or cancellation always wins.
func probeTimeout(value string) (time.Duration, error) {
	if value == "" {
		return 2 * time.Minute, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("SF_TS_PROBE_TIMEOUT must be a positive duration (e.g. 5m)")
	}
	return d, nil
}

func runNode(ctx context.Context, web string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "node", args...)
	cmd.Dir = web
	cmd.Env = append(cmd.Environ(), "NODE_OPTIONS=")
	cmd.WaitDelay = 5 * time.Second
	cmd.Stdin = bytes.NewReader(stdin)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("%w: %s", err, bytes.TrimSpace(exit.Stderr))
	}
	return out, err
}

func (o *observation) checkEndpoints(source *semantics.Source, node bool) error {
	var services, hosted []string
	var want Result
	for _, c := range source.Cells {
		if c.Internal || !c.LocalFile {
			continue
		}
		services = append(services, c.Name)
		local := node && c.Language == v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
		if local {
			hosted = append(hosted, c.Name)
		}
		policies := c.Policies()
		for _, m := range c.Descriptor.GetMethod() {
			p := policies[m.GetName()]
			e := semantics.Endpoint{
				Service: c.Name, Method: m.GetName(), Policy: p,
				Input: strings.TrimPrefix(m.GetInputType(), "."), Output: strings.TrimPrefix(m.GetOutputType(), "."),
				ClientStream: m.GetClientStreaming(), ServerStream: m.GetServerStreaming(),
			}
			want.SDK = append(want.SDK, e)
			if !e.ClientStream {
				want.Browser = append(want.Browser, e)
			}
			if local {
				want.Registered = append(want.Registered, e)
			}
		}
	}
	slices.Sort(o.Services)
	slices.Sort(o.Hosted)
	slices.Sort(services)
	slices.Sort(hosted)
	if !slices.Equal(services, o.Services) || !slices.Equal(hosted, o.Hosted) {
		return fmt.Errorf("expected SDK %v, registered %v; got SDK %v, registered %v", services, hosted, o.Services, o.Hosted)
	}
	for _, set := range []struct {
		name      string
		want, got []semantics.Endpoint
	}{{"SDK", want.SDK, o.SDK}, {"browser", want.Browser, o.Browser}, {"Node", want.Registered, o.Registered}} {
		if len(set.want) != len(set.got) {
			return fmt.Errorf("%s: expected %d RPCs, got %d", set.name, len(set.want), len(set.got))
		}
		order := func(a, b semantics.Endpoint) int {
			return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Method, b.Method))
		}
		slices.SortFunc(set.want, order)
		slices.SortFunc(set.got, order)
		for i, w := range set.want {
			g := set.got[i]
			if order(w, g) != 0 || w.Input != g.Input || w.Output != g.Output || w.ServerStream != g.ServerStream || w.ClientStream != g.ClientStream {
				return fmt.Errorf("%s: RPC descriptor mismatch for %s/%s (observed %s/%s)", set.name, w.Service, w.Method, g.Service, g.Method)
			}
			if !w.Policy.Equal(g.Policy) {
				return fmt.Errorf("%s: policy mismatch for %s/%s", set.name, w.Service, w.Method)
			}
		}
	}
	return nil
}

func (o *observation) checkFiles(fds *descriptorpb.FileDescriptorSet, source *semantics.Source) error {
	for _, f := range fds.GetFile() {
		name := f.GetName()
		raw, ok := o.Files[name]
		if !ok {
			// Built-in descriptors come from @bufbuild/protobuf/wkt. Buf
			// also drops imported files only used by excluded services.
			if !source.Files[name] {
				continue
			}
			return fmt.Errorf("missing %s", name)
		}
		delete(o.Files, name)
		var actual descriptorpb.FileDescriptorProto
		if err := proto.Unmarshal(raw, &actual); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		want := proto.CloneOf(f)
		want.Service = slices.DeleteFunc(want.Service, func(s *descriptorpb.ServiceDescriptorProto) bool {
			cell := source.ByName[strings.TrimPrefix(f.GetPackage()+"."+s.GetName(), ".")]
			return cell == nil || cell.Internal
		})
		if len(want.Service) < len(f.GetService()) {
			// Buf exclude_types also prunes now-unused imports. Only allow
			// deletion, preserving order and public/weak import identities.
			want.Dependency = slices.DeleteFunc(want.Dependency, func(dep string) bool {
				return !slices.Contains(actual.Dependency, dep)
			})
			for _, indices := range [][]int32{want.PublicDependency, want.WeakDependency} {
				for i, index := range indices {
					indices[i] = int32(slices.Index(want.Dependency, f.Dependency[index]))
				}
			}
		}
		if err := source.CompareFile(want, &actual); err != nil {
			return err
		}
		o.Descriptors = append(o.Descriptors, &actual)
	}
	for name := range o.Files {
		return fmt.Errorf("unexpected descriptor %s", name)
	}
	return nil
}
