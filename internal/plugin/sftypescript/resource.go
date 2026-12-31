package sftypescript

import (
	"fmt"
	"strings"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

type resourceModel struct {
	codegen.ResourceSpec
	Module, MessageModule   string
	Property, Items, Schema string
	Methods                 []method // Additional RPCs on an explicit CRUD service.
	Split                   bool
}

func (r *resourceModel) customMethods(methods []method) []method {
	var extra []method
	for _, m := range methods {
		switch m.Name {
		case "create" + r.Type, "get" + r.Type, "update" + r.Type, "delete" + r.Type, "list" + r.Collection:
			continue
		}
		extra = append(extra, m)
	}
	return extra
}

type resourceSet struct {
	Resources []*resourceModel
	Dialect   string
}

// The catalog and column checks are shared by every table.
func (resourceSet) StorageCatalog() string     { return codegen.ResourceSpec{}.StorageCatalog() }
func (resourceSet) StorageColumnCheck() string { return codegen.ResourceSpec{}.StorageColumnCheck() }

// Shared descriptor and reference checks live in codegen.StarterResources.
// A service and its state may be emitted from separate files in one package.
func resourceBinding(svc protoreflect.ServiceDescriptor, spec *codegen.ResourceSpec, symbols exports, node bool) (*resourceModel, error) {
	typ := spec.Type
	create := svc.Methods().ByName(protoreflect.Name("Create" + typ))
	if create == nil {
		return nil, fmt.Errorf("missing Create%s", typ)
	}
	message := create.Output()
	if symbols.name(message) != typ+"Schema" || symbols.name(svc) != typ+"Service" {
		return nil, fmt.Errorf("starter descriptor exports %sSchema and %sService must be unambiguous", typ, typ)
	}
	for i := 0; i < message.Fields().Len(); i++ {
		f := message.Fields().Get(i)
		if (f.Kind() == protoreflect.Int64Kind || f.Kind() == protoreflect.Uint64Kind) && f.Options().(*descriptorpb.FieldOptions).GetJstype() == descriptorpb.FieldOptions_JS_STRING {
			return nil, fmt.Errorf("%s uses jstype=JS_STRING but the starter requires bigint", f.FullName())
		}
		opts, _ := sfopts.GetFieldContractOptions(f)
		if node && (opts.GetSqlType() != "" || opts.GetJson()) {
			return nil, fmt.Errorf("custom storage for %s requires a custom Node handler", f.FullName())
		}
	}
	if node {
		if err := spec.ValidateCRUDColumns(); err != nil {
			return nil, err
		}
	}
	model := &resourceModel{
		ResourceSpec:  *spec,
		Module:        sdkModule(svc.ParentFile()),
		MessageModule: sdkModule(message.ParentFile()),
		Property:      esProperty(spec.Name),
		Items:         esProperty(spec.Table),
	}
	model.IfNotExists = true
	return model, nil
}

func sdkModule(file protoreflect.FileDescriptor) string {
	return "./" + strings.TrimSuffix(file.Path(), ".proto") + "_pb.js"
}

func esProperty(name string) string {
	return safeProperty(protoCamelCase(name))
}

// Protobuf-ES local names use the proto spelling even with custom json_name.
func protoCamelCase(name string) string {
	var result strings.Builder
	upper := false
	for _, c := range name {
		if c == '_' {
			upper = true
			continue
		}
		if upper && c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		result.WriteRune(c)
		upper = false
	}
	return result.String()
}

func safeProperty(prop string) string {
	switch prop {
	case "constructor", "toString", "toJSON", "valueOf":
		return prop + "$"
	}
	return prop
}
