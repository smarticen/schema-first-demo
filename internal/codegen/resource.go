package codegen

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// ResourceSpec is shared by the initial schema writer and descriptor-driven
// generators. No CLI flags are consulted after the initial project is created.
type ResourceSpec struct {
	Name, Type, Collection, Table    string
	OptionImports                    []string
	ModelDeclaration                 string // Message through its last user field, only for model expansion.
	FullName, Title, ResourceType    string
	Identity, DisplayField           string
	UniqueTogether                   []string // Resolved physical column names in index order.
	Target, GoPackage                string
	Fields                           []ResourceField
	SoftDelete, Starter, IfNotExists bool
}

// ProtoImports merges the template's imports with extension definitions used
// by this declaration. An option shared with a built-in must be imported once.
func (r ResourceSpec) ProtoImports(required ...string) []string {
	imports := append(required, r.OptionImports...)
	slices.Sort(imports)
	return slices.Compact(imports)
}

// ResourceReference resolves one singular local resource ID. Name and Table
// come from the target declaration, never from the spelling of the field.
type ResourceReference struct {
	Name, Table, Type string
}

type ResourceField struct {
	Number                                                int32
	Backfill                                              *v2.FieldBackfill
	Reference                                             *ResourceReference
	Name, ProtoType, Kind, Label                          string
	Column                                                *FieldModel
	Required, Immutable, OutputOnly, Filterable, Sortable bool
}

var resourceKinds = map[string]protoreflect.Kind{
	"string": protoreflect.StringKind, "bool": protoreflect.BoolKind,
	"int32": protoreflect.Int32Kind, "int64": protoreflect.Int64Kind,
	"uint32": protoreflect.Uint32Kind, "uint64": protoreflect.Uint64Kind,
	"float": protoreflect.FloatKind, "double": protoreflect.DoubleKind,
	"timestamp": protoreflect.MessageKind,
}

func NewResourceField(name, typ string) (ResourceField, bool) {
	kind, ok := resourceKinds[typ]
	if !ok {
		return ResourceField{}, false
	}
	protoType := typ
	if typ == "timestamp" {
		protoType = "google.protobuf.Timestamp"
	}
	return ResourceField{
		Name: name, Kind: typ, ProtoType: protoType,
		Column: &FieldModel{ProtoName: name, ColumnName: name, Kind: kind, IsTimestamp: typ == "timestamp", IsBool: kind == protoreflect.BoolKind},
	}, true
}

var modelName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func ValidIdentifier(name string) bool { return modelName.MatchString(name) }

func ValidModelName(name string) bool {
	return ValidIdentifier(name) && !strings.Contains(name, "__") && !strings.HasSuffix(name, "_")
}

// SelectStarters returns the application-owned local CRUD services in the
// stable order established by archir. Imported and remote services never
// install credentials, storage or UI.
func SelectStarters(arch *archir.Architecture, language v2.TargetLanguage) ([]*archir.Cell, error) {
	var selected []*archir.Cell
	for _, cell := range arch.Cells {
		if !cell.IsInput() || cell.Meta["sf.starter"] != "crud" || cell.Deployment.Language != language {
			continue
		}
		if cell.Internal || !ValidModelName(cell.Domain) || cell.FullName != cell.Domain+".v1."+PascalName(cell.Domain)+"Service" {
			return nil, fmt.Errorf("%s sf.starter=crud requires a public <domain>.v1.<Resource>Service", cell.FullName)
		}
		selected = append(selected, cell)
	}
	return selected, nil
}
