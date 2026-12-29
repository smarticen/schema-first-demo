package modelproof

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/types/descriptorpb"
)

// Evidence is read back from compiled APIs and emitted routing code, never
// from the generator's plan. Fullstack apps have a Go server and a TS SDK.
type Evidence struct {
	GoRaw, GoRuntime, TSRaw, WireRaw  []byte
	Backend, Client                   []*descriptorpb.FileDescriptorProto
	BackendFaults, ClientFaults       []semantics.Fault
	BackendResponses, ClientResponses []semantics.Response
	Routes                            []semantics.Route
	Workers                           []semantics.Worker
	Server, SDK, Browser              []semantics.Endpoint
	Access                            []semantics.AccessTrial
	Web                               bool
}

type runtimeObservation struct {
	project, runtime, node, wire []byte
	web, connect, sdk            bool
	typescript                   bool
}

// Only a small ASCII alphabet is emitted literally. In particular, quotes,
// control characters and non-ASCII policy values are inert code points.
func literal(s string) string {
	for _, r := range s {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			var codes []int
			for _, ch := range s {
				codes = append(codes, int(ch))
			}
			return "(String.ofList (List.map Char.ofNat [" + numbers(codes) + "]))"
		}
	}
	return strconv.Quote(s)
}

func list[T any](values []T, render func(T) string) string {
	rows := make([]string, len(values))
	for i, v := range values {
		rows[i] = render(v)
	}
	return "[" + strings.Join(rows, ",\n    ") + "]"
}

type symbols struct {
	services, types map[string]int
}

func (d *projection) symbols() symbols {
	ids := symbols{map[string]int{}, map[string]int{}}
	for i, name := range d.Cells {
		ids.services[name] = i
	}
	for i, name := range d.Messages {
		ids.types[name] = i
	}
	return ids
}

func (ids symbols) endpoint(e semantics.Endpoint) string {
	return fmt.Sprintf("⟨%d,%s,%s,%s,%t,%t,%s⟩",
		ids.services[e.Service], literal(e.Method), literal(e.Input), literal(e.Output), e.ClientStream, e.ServerStream, policyRow(e.Policy))
}

func policyRow(p semantics.Policy) string {
	return fmt.Sprintf("⟨%t,%s,%s,%s,%d,%t,%d,%s,%t,%d,%s,%t,⟨%s,%d,%d,%d,%s⟩⟩",
		p.Public, list(p.Permissions, literal), list(p.Roles, literal), literal(p.ScopeField), p.TimeoutMS, p.Idempotent, p.RateLimit,
		literal(p.RateScope), p.AuditLog, p.CacheTtlSeconds, list(p.CacheKeyFields, literal), p.InvalidatesCache,
		literal(p.Transaction), p.RetryMaxAttempts, p.RetryInitialBackoffMS, p.RetryMaxBackoffMS, literal(p.CompensationMethod))
}

func sorted(ops []semantics.Endpoint) []semantics.Endpoint {
	out := slices.Clone(ops)
	slices.SortFunc(out, func(a, b semantics.Endpoint) int {
		return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Method, b.Method))
	})
	return out
}

type sourceMethod struct {
	semantics.Endpoint
	verb string
}

func sourceOperations(s *semantics.Source) []sourceMethod {
	var result []sourceMethod
	for _, c := range s.Cells {
		policies := c.Policies()
		for _, rpc := range c.Descriptor.Method {
			result = append(result, sourceMethod{semantics.Endpoint{
				Service: c.Name, Method: rpc.GetName(), Input: strings.TrimPrefix(rpc.GetInputType(), "."),
				Output: strings.TrimPrefix(rpc.GetOutputType(), "."), ClientStream: rpc.GetClientStreaming(),
				ServerStream: rpc.GetServerStreaming(), Policy: policies[rpc.GetName()],
			}, semantics.PrimaryVerb(rpc)})
		}
	}
	slices.SortFunc(result, func(a, b sourceMethod) int {
		return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Method, b.Method))
	})
	return result
}

func portRow(p *v2.PortDeclaration) string {
	bp := p.GetBackpressure()
	return fmt.Sprintf("⟨%s,%s,%d,%d,%d,%d,%d,%d,%d⟩", literal(p.GetPortName()), literal(p.GetMessageType()),
		p.GetDirection(), p.GetInteraction(), p.GetDelivery(), p.GetLocality(), p.GetTimerIntervalMs(), bp.GetKind(), bp.GetCapacity())
}

func (d *projection) sourceRows(s *semantics.Source, actors []semantics.ActorDecl, operators []semantics.Operator) {
	ids := d.symbols()
	var links []string
	var boundary []string
	endpoint := func(name string) int {
		if name == "external" {
			return len(d.Cells)
		}
		return ids.services[name]
	}
	for _, ch := range s.Links {
		u, v := ch.GetSrc().GetCell(), ch.GetDst().GetCell()
		bp := ch.GetBackpressure()
		link := fmt.Sprintf("⟨%d,%d,%d,%d,%d,%d,%d,%d,%d,%s,%s,%s,%s⟩", endpoint(u), endpoint(v),
			ch.Interaction, bp.GetKind(), bp.GetCapacity(), ch.Delivery, ch.Transport, ch.Combinator, ch.Locality,
			literal(ch.Src.GetPort()), literal(ch.Dst.GetPort()), literal(ch.MessageType), literal(ch.PartitionKeyExpr))
		if semantics.Boundary(ch) {
			boundary = append(boundary, link)
		} else {
			links = append(links, link)
		}
	}
	d.Descriptor = fmt.Sprintf("⟨%s,%s,[%s],[%s]⟩", list(s.Cells, func(c *semantics.Service) string { return literal(c.Name) }), list(d.Messages, literal), strings.Join(links, ",\n    "), strings.Join(boundary, ",\n    "))
	d.Actors = list(actors, func(a semantics.ActorDecl) string {
		return fmt.Sprintf("⟨%d,%s,%s,%s,%t,%d,%d,%d⟩", ids.services[a.Service], literal(a.Input), literal(a.State), literal(a.KeyField), a.Sharded, a.ShardCount, a.Pressure, a.Capacity)
	})
	d.Operators = list(operators, func(o semantics.Operator) string {
		return fmt.Sprintf("⟨%d,%s,%d⟩", ids.services[o.Service], portRow(o.Input), o.Parallelism)
	})
	d.Grants = list(s.Grants, func(g semantics.Grant) string {
		return fmt.Sprintf("⟨⟨%s,%s,%s⟩,%s,%s⟩", literal(g.Name), list(g.Direct, literal),
			list(g.Parents, literal), list(g.Roles, literal), list(g.Permissions, literal))
	})
	d.Methods = list(sourceOperations(s), func(e sourceMethod) string {
		c := s.ByName[e.Service]
		return fmt.Sprintf("⟨%t,%t,%t,%s,%s⟩", c.LocalFile, c.Internal, c.Language == s.Target, literal(e.verb), ids.endpoint(e.Endpoint))
	})
	for i, r := range s.Routes {
		d.Pipelines[i].Declarations = list(r.Stages, func(p semantics.Stage) string {
			c := s.ByName[p.Service]
			in, out := c.PipelinePorts()
			return fmt.Sprintf("⟨%d,%d,%d,%d,%d,%d,%s,%s,%s,%t,%t,%t,%d,%d,%d⟩", ids.services[c.Name], ids.types[p.Input], ids.types[p.Output],
				c.Cell.GetConcurrency().GetParallelism(), c.PipelineInput.GetKind(), c.PipelineInput.GetCapacity(),
				portRow(in), portRow(out), literal(c.Unit), c.LocalFile, c.Language == s.Target, c.Internal,
				len(c.Descriptor.Method), c.Cell.GetConcurrency().GetModel(), c.Cell.GetState().GetAccessMode())
		})
	}
}

// Bind appends the independently observed rows as additional obligations.
// Neither the source declarations nor the proposed IR certificate is changed.
func (p *Proof) Bind(e Evidence) error {
	if p.refinement != nil || p.traces != nil {
		return fmt.Errorf("bind observations before attaching traces or a refinement")
	}
	if p.data.Server != "" {
		return fmt.Errorf("proof already bound to an observation")
	}
	if !e.Web && (len(e.SDK) > 0 || len(e.Browser) > 0 || len(e.Client) > 0 || len(e.ClientFaults) > 0) {
		return fmt.Errorf("unexpected client observations")
	}
	if err := semantics.CompareRoutes(p.Contract.Routes, e.Routes); err != nil {
		return fmt.Errorf("emitted code: %w", err)
	}
	ids := p.data.symbols()
	for _, ops := range [][]semantics.Endpoint{e.Server, e.SDK, e.Browser} {
		for _, op := range ops {
			if _, ok := ids.services[op.Service]; !ok {
				return fmt.Errorf("emitted unknown service %q", op.Service)
			}
		}
	}
	// Sort only across methods. Challenge order and multiplicity within
	// one method are part of the independently checked observation.
	trials := slices.Clone(e.Access)
	for _, row := range trials {
		if _, ok := ids.services[row.Service]; !ok || row.Validations < 0 || row.Code < 0 {
			return fmt.Errorf("invalid access observation for %s/%s", row.Service, row.Method)
		}
	}
	slices.SortStableFunc(trials, func(a, b semantics.AccessTrial) int {
		return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Method, b.Method))
	})
	boxes, stages, err := semantics.SplitWorkers(p.Actors, p.Operators, e.Workers)
	if err != nil {
		return err
	}
	backend, err := p.wireRows(e.Backend)
	if err != nil {
		return fmt.Errorf("backend: %w", err)
	}
	if e.Web && p.Contract.Target == v2.TargetLanguage_TARGET_LANGUAGE_GO {
		client, err := p.wireRows(e.Client)
		if err != nil {
			return fmt.Errorf("client: %w", err)
		}
		p.data.ClientSchema = client
		p.data.ClientFaults = faultRows(e.ClientFaults)
	} else if len(e.ClientFaults) != 0 {
		return fmt.Errorf("unexpected second error table for a single-runtime project")
	}
	if e.Web && p.Contract.HasBrowserRoute() {
		p.data.BackendResponses = responseRows(e.BackendResponses)
		if p.data.ClientSchema != "" {
			p.data.ClientResponses = responseRows(e.ClientResponses)
		} else if len(e.ClientResponses) > 0 {
			return fmt.Errorf("unexpected second Connect adapter for a single-runtime project")
		}
	} else if len(e.BackendResponses) > 0 || len(e.ClientResponses) > 0 {
		return fmt.Errorf("unexpected Connect responses without a browser route")
	}
	p.data.BackendFaults = faultRows(e.BackendFaults)
	p.data.BackendSchema = backend
	p.data.Web = e.Web
	p.data.Scope = "model + generated backend"
	if e.Web {
		p.data.Scope += " + SDK + browser"
	}
	worker := func(w semantics.Worker) string {
		return fmt.Sprintf("⟨%d,%s,%s,%s,%d,%d,%d,%t⟩", ids.services[w.Service], literal(w.Input), literal(w.State), literal(w.KeyField), w.Capacity, w.Parallelism, w.Shards, w.Block)
	}
	p.data.Mailboxes = list(boxes, worker)
	p.data.Workers = list(stages, worker)
	p.data.Server = list(sorted(e.Server), ids.endpoint)
	p.data.Access = list(trials, func(t semantics.AccessTrial) string {
		return fmt.Sprintf("⟨%d,%s,⟨%t,%s,%s⟩,⟨%d,%d,%s⟩⟩", ids.services[t.Service], literal(t.Method),
			t.Authenticated, list(t.Permissions, literal), list(t.Roles, literal), t.Validations, t.Code, literal(t.Reason))
	})
	if e.Web && (p.data.Methods != "[]" || len(e.SDK) > 0 || len(e.Browser) > 0) {
		p.data.SDK = list(sorted(e.SDK), ids.endpoint)
		p.data.Browser = list(sorted(e.Browser), ids.endpoint)
	}
	for i, r := range e.Routes {
		p.data.Pipelines[i].Emitted = list(r.Stages, func(x semantics.Stage) string {
			return fmt.Sprintf("⟨%d,⟨%d,%d,%d,%d⟩⟩", ids.services[x.Service], ids.types[x.Input], ids.types[x.Output], x.Parallelism, x.Capacity)
		})
	}
	p.observations = []runtimeObservation{{
		project: slices.Clone(e.GoRaw), runtime: slices.Clone(e.GoRuntime), node: slices.Clone(e.TSRaw), wire: slices.Clone(e.WireRaw),
		web: e.Web, sdk: p.data.SDK != "", connect: e.Web && p.Contract.HasBrowserRoute(),
		typescript: p.Contract.Target == v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT,
	}}
	return p.render()
}
