package codegen

import (
	"fmt"
	pathpkg "path"
	"slices"
)

// Message names belong to their defining package, which may differ from the
// package of the service (including well-known types and shared DTOs).
func resolveMessageImports(services []*ServiceModel) {
	packages := make(map[string]string)
	for _, s := range services {
		if alias := packages[s.PkgImportPath]; alias != "" {
			s.PkgAlias = alias
		} else {
			packages[s.PkgImportPath] = s.PkgAlias
		}
	}
	alias := func(path string) string {
		if name := packages[path]; name != "" {
			return name
		}
		if path == "google.golang.org/protobuf/types/known/emptypb" || path == "google.golang.org/protobuf/types/known/timestamppb" {
			packages[path] = pathpkg.Base(path)
		} else {
			packages[path] = fmt.Sprintf("messagepkg%d", len(packages))
		}
		return packages[path]
	}
	for _, s := range services {
		for _, m := range s.Methods {
			m.InputAlias, m.OutputAlias = alias(m.InputImport), alias(m.OutputImport)
		}
	}
}

func (s *ServiceModel) HasStreams() bool {
	return slices.ContainsFunc(s.Methods, func(m *MethodModel) bool { return m.ClientStream || m.ServerStream })
}

func (p *ProjectModel) HasStreams() bool {
	return slices.ContainsFunc(p.PublicServices(), (*ServiceModel).HasStreams)
}

func (p *ProjectModel) PublicPackages() []RequestPackageModel {
	var out []RequestPackageModel
	for _, s := range p.PublicServices() {
		out = append(out, RequestPackageModel{s.PkgAlias, s.PkgImportPath})
	}
	return uniquePackages(out)
}

func (p *ProjectModel) StreamPackages() []RequestPackageModel {
	var out []RequestPackageModel
	for _, s := range p.PublicServices() {
		if !s.HasStreams() {
			continue
		}
		out = append(out, RequestPackageModel{s.PkgAlias, s.PkgImportPath})
		for _, m := range s.Methods {
			if m.ClientStream || m.ServerStream {
				out = append(out, RequestPackageModel{m.InputAlias, m.InputImport})
			}
		}
	}
	return uniquePackages(out)
}

func uniquePackages(all []RequestPackageModel) []RequestPackageModel {
	var out []RequestPackageModel
	seen := make(map[string]bool)
	for _, p := range all {
		if !seen[p.PkgImportPath] {
			seen[p.PkgImportPath] = true
			out = append(out, p)
		}
	}
	return out
}

// MethodPackages selects the packages used in non-CRUD RPC signatures.
// The stream interface belongs to the service's package even for shared DTOs.
func (s *ServiceModel) MethodPackages() []RequestPackageModel {
	var packages []RequestPackageModel
	for _, m := range s.Methods {
		if s.IsCRUD && m.CRUDRole != "" {
			continue
		}
		for _, pkg := range (methodRenderCtx{Service: s, Method: m}).Packages() {
			if pkg.PkgImportPath == s.PkgImportPath || (s.IsCRUD && (pkg.PkgAlias == "emptypb" || pkg.PkgAlias == "timestamppb")) {
				continue
			}
			packages = append(packages, pkg)
		}
	}
	return uniquePackages(packages)
}

func (m methodRenderCtx) Packages() []RequestPackageModel {
	svc := RequestPackageModel{m.Service.PkgAlias, m.Service.PkgImportPath}
	var packages []RequestPackageModel
	if m.Method.ClientStream || m.Method.ServerStream {
		packages = append(packages, svc)
	}
	message := func(alias, path string) RequestPackageModel {
		if alias == "" {
			return svc
		}
		return RequestPackageModel{alias, path}
	}
	if !m.Method.ClientStream {
		packages = append(packages, message(m.Method.InputAlias, m.Method.InputImport))
		if !m.Method.ServerStream {
			packages = append(packages, message(m.Method.OutputAlias, m.Method.OutputImport))
		}
	}
	return uniquePackages(packages)
}

func (p *ProjectModel) ClientStreamInputPackages() []RequestPackageModel {
	var packages []RequestPackageModel
	for _, s := range p.PublicServices() {
		for _, m := range s.Methods {
			if m.ClientStream {
				packages = append(packages, RequestPackageModel{m.InputAlias, m.InputImport})
			}
		}
	}
	return uniquePackages(packages)
}
