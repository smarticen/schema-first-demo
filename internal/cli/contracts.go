package cli

import (
	"fmt"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/pluginpb"

	"schema-first-demo/internal/meta"
)

const privateRoot = "internal/modules"

// Wire values of meta.v1.MethodMeta.Transaction.
const (
	txDefault uint64 = iota
	txRequired
	txMandatory
	txNone
)

type contract struct {
	Name, Key, Service, Dir string
	Private                 bool
	Methods                 []*protogen.Method
	deps                    []string
	Ports                   []*contract
	Tx                      map[string]string
}

// Use protoc's Go name mapping, including nested messages. Only the names are
// consumed here. Buf managed mode assigns real import paths during generation.
func contracts(fds *descriptorpb.FileDescriptorSet) ([]*contract, error) {
	req := &pluginpb.CodeGeneratorRequest{ProtoFile: fds.File}
	var mappings []string
	for _, f := range fds.File {
		if f.GetOptions().GetGoPackage() != "" {
			continue
		}
		mappings = append(mappings, "M"+f.GetName()+"=example.org/"+path.Dir(f.GetName()))
	}
	req.Parameter = proto.String(strings.Join(mappings, ","))
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		return nil, err
	}
	var nodes []*contract
	for _, f := range gen.Files {
		private := strings.HasPrefix(f.Desc.Path(), privateRoot+"/")
		for _, imp := range f.Proto.Dependency {
			if !private && strings.HasPrefix(imp, privateRoot+"/") {
				return nil, fmt.Errorf("%s imports private type from %s", f.Desc.Path(), imp)
			}
		}
		for _, s := range f.Services {
			sm, ok := meta.GetServiceMeta(s.Desc)
			if !ok || sm.Internal != private {
				return nil, fmt.Errorf("%s: require meta.v1.service and internal=true exclusively under %s/", s.Desc.FullName(), privateRoot)
			}
			key := strings.ToLower(strings.TrimSuffix(s.GoName, "Service"))
			if !token.IsIdentifier(key) || key == "_" || key == "mapper" {
				return nil, fmt.Errorf("invalid business package %q", key)
			}
			n := &contract{
				Name: string(s.Desc.FullName()), Key: key, Service: s.GoName,
				Dir: path.Dir(f.Desc.Path()), Private: private,
				Methods: s.Methods, deps: sm.DependsOn,
			}
			if len(s.Methods) == 0 {
				return nil, fmt.Errorf("%s must declare a unary method", n.Name)
			}
			for _, m := range s.Methods {
				if m.Desc.IsStreamingClient() || m.Desc.IsStreamingServer() || m.Input.GoIdent.GoImportPath != f.GoImportPath || m.Output.GoIdent.GoImportPath != f.GoImportPath {
					return nil, fmt.Errorf("%s: only unary methods with local request/response types supported", m.Desc.FullName())
				}
				if policy, ok := meta.GetMethodMeta(m.Desc); ok && policy.Transaction != txDefault && policy.Transaction != txNone {
					if policy.Transaction > txMandatory || (!private && policy.Transaction == txMandatory) || len(policy.EmitsEvents) > 0 {
						return nil, fmt.Errorf("%s: unsupported transaction policy (MANDATORY requires private port, publish events after commit)", m.Desc.FullName())
					}
					if n.Tx == nil {
						n.Tx = map[string]string{}
					}
					n.Tx[m.GoName] = "Required"
					if policy.Transaction == txMandatory {
						n.Tx[m.GoName] = "Mandatory"
					}
				}
				if _, http := meta.GetHTTPRule(m.Desc); private && http {
					return nil, fmt.Errorf("private method %s cannot have HTTP binding", m.Desc.FullName())
				}
			}
			if n.Tx != nil {
				for _, m := range n.Methods {
					base, suffix := strings.CutSuffix(m.GoName, "WithTx")
					if (suffix && n.Tx[base] != "") || m.GoName == "Scope" || m.GoName == "Queries" {
						return nil, fmt.Errorf("%s: transaction name collision", m.Desc.FullName())
					}
				}
			}
			nodes = append(nodes, n)
		}
	}
	return orderContracts(nodes)
}

// Only in-process port edges participate in construction. Existing service
// communication, DB metadata and emitted events do not import Go packages.
func orderContracts(nodes []*contract) ([]*contract, error) {
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Name < nodes[j].Name })
	byName := map[string]*contract{}
	keys := map[string]string{}
	for _, n := range nodes {
		if other := keys[n.Key]; other != "" {
			return nil, fmt.Errorf("business package collision %s and %s", other, n.Name)
		}
		keys[n.Key] = n.Name
		byName[n.Name] = n
	}
	var ordered []*contract
	visiting, done := map[string]bool{}, map[string]bool{}
	var visit func(*contract, []string) error
	visit = func(n *contract, trail []string) error {
		if done[n.Name] {
			return nil
		}
		trail = append(trail, n.Name)
		if visiting[n.Name] {
			return fmt.Errorf("internal dependency cycle: %s", strings.Join(trail, " -> "))
		}
		visiting[n.Name] = true
		seen := map[string]bool{}
		for _, dep := range n.deps {
			if seen[dep] {
				return fmt.Errorf("%s: duplicate dependency %s", n.Name, dep)
			}
			seen[dep] = true
			if strings.HasPrefix(dep, "db:") {
				continue
			}
			target := byName[dep]
			if target == nil {
				return fmt.Errorf("%s: unknown dependency %s", n.Name, dep)
			}
			if !target.Private {
				if n.Private {
					return fmt.Errorf("%s: internal port cannot depend on public service %s", n.Name, dep)
				}
				continue
			}
			for _, m := range n.Methods {
				if m.GoName == target.Service {
					return fmt.Errorf("%s: method and port share name %s", n.Name, m.GoName)
				}
			}
			if err := visit(target, trail); err != nil {
				return err
			}
			n.Ports = append(n.Ports, target)
		}
		done[n.Name] = true
		ordered = append(ordered, n)
		return nil
	}
	for _, n := range nodes {
		if err := visit(n, nil); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

func discover(root string, cfg *ProjectConfig) ([]*contract, error) {
	dir := filepath.Join(root, cfg.Schema.BufDir)
	desc := filepath.Join(root, ".sf", "schema.binpb")
	if !fileExists(filepath.Join(dir, "buf.lock")) {
		if err := runCmd(dir, buildToolEnv(), "buf", "dep", "update"); err != nil {
			return nil, err
		}
	}
	if err := runCmd(dir, buildToolEnv(), "buf", "build", "-o", desc); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(desc)
	if err != nil {
		return nil, err
	}
	var fds descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(raw, &fds); err != nil {
		return nil, err
	}
	return contracts(&fds)
}

// publicImage keeps Buf's image metadata (including import markers) intact.
// Filtering only --path is insufficient: protoc-gen-es embeds service options
// in fileDesc, exposing the names of private dependencies via reflection.
func publicImage(dir string, nodes []*contract) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "schema.binpb"))
	if err != nil {
		return "", err
	}
	var image descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(raw, &image); err != nil {
		return "", err
	}
	files, err := protodesc.NewFiles(&image)
	if err != nil {
		return "", err
	}
	resolver := dynamicpb.NewTypes(files)
	ext, err := resolver.FindExtensionByName("meta.v1.service")
	if err != nil {
		return "", err
	}
	private := map[string]bool{}
	for _, n := range nodes {
		private[n.Name] = n.Private
	}
	public := image.File[:0]
	for _, f := range image.File {
		if strings.HasPrefix(f.GetName(), privateRoot+"/") {
			continue
		}
		public = append(public, f)
		for _, svc := range f.Service {
			if svc.Options == nil {
				continue
			}
			b, err := proto.Marshal(svc.Options)
			if err != nil {
				return "", err
			}
			if err := (proto.UnmarshalOptions{Resolver: resolver}).Unmarshal(b, svc.Options); err != nil {
				return "", err
			}
			if !svc.Options.ProtoReflect().Has(ext.TypeDescriptor()) {
				return "", fmt.Errorf("cannot filter metadata for %s", svc.GetName())
			}
			sm := svc.Options.ProtoReflect().Mutable(ext.TypeDescriptor()).Message()
			deps := sm.Mutable(sm.Descriptor().Fields().ByName("depends_on")).List()
			keep := 0
			for i := 0; i < deps.Len(); i++ {
				if v := deps.Get(i); !private[v.String()] {
					deps.Set(keep, v)
					keep++
				}
			}
			deps.Truncate(keep)
		}
	}
	image.File = public
	raw, err = proto.MarshalOptions{Deterministic: true}.Marshal(&image)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dir, "public.binpb")
	return dst, os.WriteFile(dst, raw, 0644)
}
