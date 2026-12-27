package codegen

import (
	"fmt"
	"strconv"
	"strings"
)

// StorageFixture is used only while generating repository tests. Each test
// database gets at most one seed per parent, shared by all its descendants.
type StorageFixture struct {
	Starter                                   bool
	UniqueRelation, UniqueScalar              bool
	Seeds                                     []string
	InvalidField, MutableField, RequiredField string
	ParentResource, ParentID                  string
	references                                map[string]string
}

func (s StorageFixture) Sample(f *FieldModel, variant int) string {
	if id, ok := s.references[f.ProtoName]; ok {
		return strconv.Quote(id)
	}
	return sampleBizValue(f, variant)
}

func (p *ProjectModel) storageTableIndex() (map[string]*ResourceSpec, error) {
	if p.renderTables != nil {
		return p.renderTables, nil
	}
	resources, err := p.StarterStorage()
	if err != nil {
		return nil, err
	}
	tables := make(map[string]*ResourceSpec, len(resources))
	for _, r := range resources {
		tables[r.Table] = r
	}
	return tables, nil
}

func (p *ProjectModel) StorageTestFixture(svc *ServiceModel) (StorageFixture, error) {
	var out StorageFixture
	tables, err := p.storageTableIndex()
	if err != nil {
		return out, err
	}
	root := tables[svc.TableName]
	if root == nil || root.FullName != svc.FullName {
		out.UniqueScalar = svc.HasUniqueField()
		return out, nil
	}
	out.Starter = true
	out.UniqueRelation = len(root.UniqueTogether) > 0
	out.references = make(map[string]string)
	ids := make(map[string]string)
	// Required edges are acyclic. An optional edge back to the resource
	// under test has to remain unset until that resource is created.
	var seed func(*ResourceSpec) string
	seed = func(r *ResourceSpec) string {
		if r == root {
			return ""
		}
		if id := ids[r.Table]; id != "" {
			return id
		}
		var columns, values []string
		for _, f := range r.Fields {
			if f.Reference == nil || !f.Required {
				continue
			}
			id := seed(tables[f.Reference.Table])
			if id == "" {
				return ""
			}
			columns = append(columns, sqlIdentifier(p.DB, f.Column.ColumnName))
			values = append(values, "'"+id+"'")
		}
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", len(ids)+1)
		ids[r.Table] = id
		columns = append(columns, "id", "created_at", "updated_at")
		const now = "'2026-01-01T00:00:00Z'"
		values = append(values, "'"+id+"'", now, now)
		out.Seeds = append(out.Seeds, fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
			sqlIdentifier(p.DB, r.Table), strings.Join(columns, ", "), strings.Join(values, ", ")))
		return id
	}
	columns := svc.DomainFields()
	for i, f := range root.Fields {
		if f.Reference == nil {
			out.UniqueScalar = out.UniqueScalar || f.Column.Unique
			continue
		}
		parent := tables[f.Reference.Table]
		id := seed(parent)
		out.references[f.Name] = id
		out.InvalidField = columns[i].GoName
		if f.Required {
			out.RequiredField = columns[i].GoName
		}
		if !columns[i].Immutable {
			out.MutableField = columns[i].GoName
		}
		if id != "" {
			out.UniqueRelation = out.UniqueRelation || f.Column.Unique
			out.ParentResource, out.ParentID = parent.Type, id
		}
	}
	return out, nil
}
