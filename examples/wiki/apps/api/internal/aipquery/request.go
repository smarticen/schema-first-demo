package aipquery

import (
	"slices"
	"strings"

	"go.einride.tech/aip/fieldmask"
	"go.einride.tech/aip/filtering"
	"go.einride.tech/aip/ordering"
	"go.einride.tech/aip/pagination"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type listRequest interface {
	filtering.Request
	ordering.Request
	pagination.Request
}

type Query struct {
	decls    *filtering.Declarations
	err      error
	sortable []string
}

func NewQuery(sortable []string, fields ...filtering.DeclarationOption) Query {
	decls, err := filtering.NewDeclarations(append([]filtering.DeclarationOption{filtering.DeclareStandardFunctions()}, fields...)...)
	return Query{decls: decls, err: err, sortable: sortable}
}

func (q Query) Options(req listRequest, invalid error) ([]ListOption, pagination.PageToken, error) {
	var empty pagination.PageToken
	if q.err != nil {
		return nil, empty, q.err
	}
	filter, err := filtering.ParseFilter(req, q.decls)
	if err != nil {
		return nil, empty, invalid
	}
	token, err := pagination.ParsePageToken(req)
	if err != nil {
		return nil, empty, err
	}
	orderBy, err := ordering.ParseOrderBy(req)
	if err != nil || orderBy.ValidateForPaths(q.sortable...) != nil {
		return nil, empty, invalid
	}
	return []ListOption{
		ListFilter(filter), ListOrderBy(orderBy),
		ListLimit(int(req.GetPageSize()) + 1), ListOffset(int(token.Offset)),
	}, token, nil
}

func Page[T, R any](req pagination.Request, token pagination.PageToken, items []T, convert func(T) R) ([]R, string) {
	next := ""
	if size := int(req.GetPageSize()); len(items) > size {
		items = items[:size]
		next = token.Next(req).String()
	}
	rows := make([]R, len(items))
	for i, item := range items {
		rows[i] = convert(item)
	}
	return rows, next
}

type Fields struct {
	Mutable, Output, Immutable []string
}

func (f Fields) writable(field protoreflect.FieldDescriptor) bool {
	if field == nil {
		return false
	}
	name := field.Name()
	if group := field.ContainingOneof(); group != nil && !group.IsSynthetic() {
		name = group.Name()
	}
	return slices.Contains(f.Mutable, string(name))
}

type updateResource interface {
	proto.Message
	GetId() string
}

// Expand wildcards over writable fields. The calling service compares
// explicitly supplied Immutable fields with their stored values.
func (f Fields) UpdateMask(in updateResource, mask *fieldmaskpb.FieldMask, invalid error) (*fieldmaskpb.FieldMask, error) {
	if in.GetId() == "" || len(mask.GetPaths()) == 0 {
		return nil, invalid
	}
	fields := in.ProtoReflect().Descriptor().Fields()
	result := &fieldmaskpb.FieldMask{}
	if fieldmask.IsFullReplacement(mask) {
		for i := 0; i < fields.Len(); i++ {
			field := fields.Get(i)
			if f.writable(field) {
				result.Paths = append(result.Paths, string(field.Name()))
			}
		}
		return result, nil
	}
	if !mask.IsValid(in) {
		return nil, invalid
	}
	for _, path := range mask.Paths {
		root, _, _ := strings.Cut(path, ".")
		if slices.Contains(f.Output, root) || slices.Contains(f.Immutable, path) {
			continue
		}
		if !f.writable(fields.ByName(protoreflect.Name(root))) {
			return nil, invalid
		}
		result.Paths = append(result.Paths, path)
	}
	return result, nil
}
