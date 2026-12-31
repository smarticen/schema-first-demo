package sfcrud

import (
	"fmt"
	"go/token"
	"slices"
	"strings"

	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// DefaultFields is used only when explicitly scaffolding a resource.
const DefaultFields = "title:string,content:string"

// ValidDomain keeps application services out of dependency namespaces.
func ValidDomain(name string) bool {
	switch name {
	case "sf", "google", "buf":
		return false
	}
	return codegen.ValidModelName(name) && !token.Lookup(name).IsKeyword()
}

// NewResource establishes the same names for a model message and an editable
// contract created by sf add. Only the latter supplies target-specific options.
func NewResource(name string) (*codegen.ResourceSpec, error) {
	if !ValidDomain(name) || name == "error_reason" || name == "update_mask" {
		return nil, fmt.Errorf("invalid resource name %q (expected a non-reserved lowercase identifier)", name)
	}
	if strings.HasPrefix(name, "sqlite_") {
		return nil, fmt.Errorf("SQLite reserves table names beginning with sqlite_")
	}
	typ := codegen.PascalName(name)
	return &codegen.ResourceSpec{
		Name: name, Type: typ, Table: codegen.PluralName(name), Collection: codegen.PluralName(typ),
	}, nil
}

// Order determines the stable 10001..10004 tags in expanded models.
var systemFields = []protoreflect.Name{"id", "created_at", "updated_at", "status"}

func IsSystemField(name string) bool {
	return slices.Contains(systemFields, protoreflect.Name(name))
}

type Contract struct {
	Path string // relative to the API module
	Body []byte
}

// RenderContracts is shared by the protoc plugin and the editable source
// writer. Only the latter may have an existing application-owned error enum.
func RenderContracts(r *codegen.ResourceSpec, override string, exists func(string) bool) ([]Contract, error) {
	if err := r.ValidateCRUDColumns(); err != nil {
		return nil, err
	}
	dir := r.Name + "/v1/"
	service, reasons := dir+r.Name+".proto", dir+"error_reason.proto"
	if exists != nil && exists(service) {
		return nil, fmt.Errorf("resource proto already exists: %s", service)
	}
	body, err := codegen.RenderTemplate(override, "proto/resource.proto.tmpl", r)
	if err != nil {
		return nil, err
	}
	files := []Contract{{service, body}}
	if exists == nil || !exists(reasons) {
		body, err = codegen.RenderTemplate(override, "proto/resource_error.proto.tmpl", r)
		if err != nil {
			return nil, err
		}
		files = append(files, Contract{reasons, body})
	}
	return files, nil
}
