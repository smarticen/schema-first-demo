package goprobe

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

type Result struct {
	// Raw is the observer's original JSON, before projection or comparison.
	Raw, Runtime []byte
	Descriptors  []*descriptorpb.FileDescriptorProto
	Registered   []semantics.Endpoint
	Faults       []semantics.Fault
	Responses    []semantics.Response
	Access       []semantics.AccessTrial
}

type observation struct {
	raw, runtime []byte
	descriptors  []*descriptorpb.FileDescriptorProto
	Files        map[string][]byte
	Imports      map[string][]byte
	GRPC         map[string]registeredService
	Dispatch     map[string]dispatchMethod
	HTTP         []observedRoute
	Middleware   []string
	Policies     map[string]map[string]compiledPolicy
	Errors       []compiledError
	Access       []accessResult
	bindings
}

type registeredService struct {
	Metadata string
	Methods  []registeredMethod
}

type registeredMethod struct {
	Name                           string
	IsClientStream, IsServerStream bool
}

type dispatchMethod struct {
	Handler, Input, Output string
}

// Check compares the compiled API and the in-memory Kratos registrations to
// the Protobuf source. Returned endpoints always come from the observation.
func Check(ctx context.Context, dir, module string, fds *descriptorpb.FileDescriptorSet, source *semantics.Source, connect bool) (*Result, error) {
	helpers := errorHelpers(module, source.Descriptors, source.Files)
	cases := challenges(source)
	bridge := connect && source.HasBrowserRoute()
	refs, err := source.ReferencedTypes()
	if err != nil {
		return nil, err
	}
	observed, err := observe(ctx, dir, build{
		Module: module, Errors: helpers, Access: cases, Imports: slices.Sorted(maps.Keys(refs)),
		Connect: bridge,
	})
	if err != nil {
		return nil, fmt.Errorf("observe generated Go project: %w", err)
	}
	registered, err := observed.compare(fds, source, connect)
	if err != nil {
		return nil, err
	}
	if err := observed.checkImports(source, refs); err != nil {
		return nil, err
	}
	trials, err := checkAccess(cases, observed.Access, bridge)
	if err != nil {
		return nil, err
	}
	faults, err := checkErrors(helpers, observed.Errors)
	if err != nil {
		return nil, err
	}
	result := &Result{Raw: observed.raw, Runtime: observed.runtime, Descriptors: observed.descriptors, Registered: registered, Faults: faults, Access: trials}
	for _, h := range observed.Errors {
		if h.Response != nil && !sentinel(h.Number, h.Name) {
			result.Responses = append(result.Responses, *h.Response)
		}
	}
	return result, nil
}

func (o *observation) compare(fds *descriptorpb.FileDescriptorSet, source *semantics.Source, connect bool) ([]semantics.Endpoint, error) {
	files := map[string]*descriptorpb.FileDescriptorProto{}
	packages := map[string]string{}
	for symbol, data := range o.Files {
		fd := new(descriptorpb.FileDescriptorProto)
		if err := proto.Unmarshal(data, fd); err != nil {
			return nil, fmt.Errorf("%s: %w", symbol, err)
		}
		path := fd.GetName()
		if files[path] != nil {
			return nil, fmt.Errorf("duplicate compiled descriptor %s", path)
		}
		o.descriptors = append(o.descriptors, fd)
		files[path] = fd
		packages[path] = symbol[:strings.LastIndexByte(symbol, '.')]
	}
	for _, fd := range fds.GetFile() {
		if source.Files[fd.GetName()] || files[fd.GetName()] != nil {
			if err := source.CompareFile(fd, files[fd.GetName()]); err != nil {
				return nil, fmt.Errorf("compiled Go: %w", err)
			}
		}
		// Some layouts vendor import-only DTOs under api. Compare them when
		// present, but never demand CRUD handlers or RPCs for their services.
		if !source.Files[fd.GetName()] {
			delete(files, fd.GetName())
		}
	}
	var endpoints []semantics.Endpoint
	var routes []route
	for _, path := range slices.Sorted(maps.Keys(files)) {
		if !source.Files[path] {
			if path == "sf/v1/options.proto" || path == "sf/arch/v2/arch.proto" {
				continue
			}
			return nil, fmt.Errorf("unexpected compiled Go API descriptor %q", path)
		}
		file := files[path]
		for _, svc := range file.Service {
			name := strings.TrimPrefix(file.GetPackage()+"."+svc.GetName(), ".")
			c := source.ByName[name]
			if c == nil || !c.LocalFile || c.Internal || c.Language != v2.TargetLanguage_TARGET_LANGUAGE_GO {
				continue
			}
			info, ok := o.GRPC[name]
			if !ok || info.Metadata != path {
				return nil, fmt.Errorf("gRPC service %s not registered from %s", name, path)
			}
			delete(o.GRPC, name)
			pkg := packages[path]
			policies, err := o.checkPolicies(pkg, c)
			if err != nil {
				return nil, err
			}
			methods := map[string]*descriptorpb.MethodDescriptorProto{}
			for _, md := range svc.Method {
				methods[md.GetName()] = md
			}
			for _, rpc := range info.Methods {
				op := "/" + name + "/" + rpc.Name
				md := methods[rpc.Name]
				if md == nil || md.GetClientStreaming() != rpc.IsClientStream || md.GetServerStreaming() != rpc.IsServerStream {
					return nil, fmt.Errorf("unexpected gRPC method or streaming mode %s", op)
				}
				delete(methods, rpc.Name)
				if err := o.checkBindings(pkg, svc.GetName(), md, op, connect, &routes); err != nil {
					return nil, err
				}
				// GetServiceInfo omits function identities. Check what the compiled
				// registrar actually received against the static handler and schema.
				dispatch := o.Dispatch[op]
				delete(o.Dispatch, op)
				symbol := o.grpcSymbols[pkg+"."+svc.GetName()+"."+rpc.Name]
				if symbol == "" || dispatch.Handler != symbol {
					return nil, fmt.Errorf("gRPC dispatch %s: expected handler %q, observed %q", op, symbol, dispatch.Handler)
				}
				if dispatch.Input != strings.TrimPrefix(md.GetInputType(), ".") || dispatch.Output != strings.TrimPrefix(md.GetOutputType(), ".") {
					return nil, fmt.Errorf("gRPC dispatch %s: observed message types %s -> %s", op, dispatch.Input, dispatch.Output)
				}
				endpoints = append(endpoints, semantics.Endpoint{Service: name, Method: rpc.Name, Input: dispatch.Input, Output: dispatch.Output,
					ClientStream: rpc.IsClientStream, ServerStream: rpc.IsServerStream, Policy: policies[op]})
			}
			if len(methods) != 0 {
				return nil, fmt.Errorf("gRPC service %s missing methods %v", name, slices.Sorted(maps.Keys(methods)))
			}
		}
	}
	if len(o.GRPC) != 0 {
		return nil, fmt.Errorf("unexpected gRPC registrations %v", slices.Sorted(maps.Keys(o.GRPC)))
	}
	if len(o.Dispatch) != 0 {
		return nil, fmt.Errorf("unexpected gRPC dispatch entries %v", slices.Sorted(maps.Keys(o.Dispatch)))
	}
	if len(o.Middleware) != 0 {
		return nil, fmt.Errorf("unexpected policy middleware %v", o.Middleware)
	}
	if err := compareRoutes(routes, o.HTTP); err != nil {
		return nil, err
	}
	return endpoints, nil
}

// Durations arrive as nanoseconds. Check them exactly before projecting into
// source units so a sub-millisecond drift cannot be rounded away.
type compiledPolicy struct {
	Public, Idempotent, AuditLog, InvalidatesCache, ClientStream bool
	Permissions, Roles, CacheKeyFields                           []string
	ScopeField, RateLimitScope, Transaction, CompensationMethod  string
	RetryMaxAttempts, RetryInitialBackoffMS, RetryMaxBackoffMS   uint32
	RateLimitPerMinute                                           uint32
	Timeout, CacheTTL                                            time.Duration
}

func (p compiledPolicy) project() semantics.Policy {
	return semantics.Policy{Public: p.Public, Permissions: p.Permissions, Roles: p.Roles, ScopeField: p.ScopeField, TimeoutMS: uint32(p.Timeout / time.Millisecond),
		Idempotent: p.Idempotent, RateLimit: p.RateLimitPerMinute, RateScope: p.RateLimitScope, AuditLog: p.AuditLog, CacheTtlSeconds: uint32(p.CacheTTL / time.Second),
		CacheKeyFields: p.CacheKeyFields, InvalidatesCache: p.InvalidatesCache, Transaction: p.Transaction, CompensationMethod: p.CompensationMethod,
		RetryMaxAttempts: p.RetryMaxAttempts, RetryInitialBackoffMS: p.RetryInitialBackoffMS, RetryMaxBackoffMS: p.RetryMaxBackoffMS}
}

func (o *observation) checkPolicies(pkg string, svc *semantics.Service) (map[string]semantics.Policy, error) {
	service := svc.Descriptor.GetName()
	table := o.Policies[pkg+"."+service+"Policies"]
	observed := map[string]semantics.Policy{}
	expected := svc.Policies()
	cached := slices.ContainsFunc(svc.Descriptor.Method, func(m *descriptorpb.MethodDescriptorProto) bool { return expected[m.GetName()].CacheTtlSeconds > 0 })
	registered := false
	for _, m := range svc.Descriptor.Method {
		op := "/" + svc.Name + "/" + m.GetName()
		// A cache-bearing service also models unannotated methods so that
		// successful writes invalidate the cached reads.
		port, _ := proto.GetExtension(m.GetOptions(), v2.E_Port).(*v2.PortOptions)
		declared := cached || proto.HasExtension(m.GetOptions(), v1.E_Method) || port.GetPolicy() != nil || len(port.GetEmitsEvents()) > 0 || len(port.GetMeta()) > 0
		p, ok := table[op]
		if ok != declared {
			return nil, fmt.Errorf("policy for %s: expected declared=%t, found=%t", op, declared, ok)
		}
		if !ok {
			observed[op] = semantics.Policy{Public: true}
			continue
		}
		registered = true
		delete(table, op)
		want, got := expected[m.GetName()], p.project()
		if !want.Equal(got) || p.Timeout != time.Duration(want.TimeoutMS)*time.Millisecond || p.CacheTTL != time.Duration(want.CacheTtlSeconds)*time.Second ||
			p.ClientStream != (want.InvalidatesCache && m.GetClientStreaming()) {
			return nil, fmt.Errorf("compiled Go policy differs for %s: expected %+v, observed %+v", op, want, p)
		}
		observed[op] = got
	}
	if len(table) != 0 {
		return nil, fmt.Errorf("unexpected %s policies %v", svc.Name, slices.Sorted(maps.Keys(table)))
	}
	if registered {
		prefix := pkg + ".New" + service + "Middleware."
		i := slices.IndexFunc(o.Middleware, func(fn string) bool { return strings.HasPrefix(fn, prefix) })
		if i < 0 {
			return nil, fmt.Errorf("missing policy middleware for %s", svc.Name)
		}
		o.Middleware = slices.Delete(o.Middleware, i, i+1)
	}
	return observed, nil
}
