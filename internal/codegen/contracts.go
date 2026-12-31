package codegen

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Contracts contain plain Go values. Each RPC adapter owns the conversion at
// the transport boundary, including presence and oneof selection.
type contractWriter struct {
	*protogen.GeneratedFile
	svc   *ServiceModel
	names contractNames
}

type contractNames map[protoreflect.FullName]protogen.GoIdent
type contractSet map[protoreflect.FullName]*protogen.Message

func (set contractSet) add(m *protogen.Message) {
	full := m.Desc.FullName()
	if set[full] != nil {
		return
	}
	set[full] = m
	for _, f := range m.Fields {
		if child := element(f).Message; child != nil {
			set.add(child)
		}
	}
}

// RPC signatures already expose their original Go names in the application
// port. Reserve those first, then disambiguate nested or shared names in
// descriptor order independent of which service reached them first.
func (set contractSet) names(domain protogen.GoImportPath, reserved map[string]protoreflect.FullName) contractNames {
	names := contractNames{}
	for _, full := range slices.Sorted(maps.Keys(set)) {
		base := set[full].GoIdent.GoName
		name := base
		for i := 2; reserved[name] != "" && reserved[name] != full; i++ {
			name = fmt.Sprintf("%s_%d", base, i)
		}
		reserved[name] = full
		names[full] = domain.Ident(name)
	}
	return names
}

func (set contractSet) declare(path string, pkg string, domain protogen.GoImportPath, names, shared contractNames) error {
	if len(set) == 0 {
		return removeOwnedAdapter(path)
	}
	c := &contractWriter{GeneratedFile: new(protogen.Plugin).NewGeneratedFile(filepath.Base(path), domain), names: names}
	c.P(generatedHeader, "package ", pkg)
	for _, full := range slices.Sorted(maps.Keys(set)) {
		if alias, ok := shared[full]; ok {
			c.P("type ", names[full], " = ", alias)
			continue
		}
		c.P("type ", names[full], " struct{")
		for _, f := range set[full].Fields {
			c.P(f.GoName, " ", c.fieldType(f, false), " ", fmt.Sprintf("%q", fmt.Sprintf("json:%q", string(f.Desc.Name())+",omitempty")))
		}
		c.P("}")
	}
	raw, err := c.Content()
	if err != nil {
		return err
	}
	return writeOwnedGo(path, raw)
}

func (model *ProjectModel) contractPackage(svc *ServiceModel) protogen.GoImportPath {
	return protogen.GoImportPath(model.GoModule + "/internal/biz/contracts/" + svc.Slug)
}

type serviceContracts struct {
	svc      *ServiceModel
	methods  []*MethodModel
	messages contractSet
	names    contractNames
}

// Projections and RPC adapters must see exactly the same package-local names.
func (model *ProjectModel) contractsFor(svc *ServiceModel) (serviceContracts, error) {
	group := serviceContracts{svc: svc, messages: contractSet{}}
	reserved := map[string]protoreflect.FullName{}
	for _, m := range svc.Methods {
		if svc.IsCRUD && m.CRUDRole != "" {
			continue
		}
		group.methods = append(group.methods, m)
		if m.Composition != nil {
			continue // The entire call path speaks protobuf.
		}
		for _, msg := range []*protogen.Message{m.Input, m.Output} {
			name, full := msg.GoIdent.GoName, msg.Desc.FullName()
			if prev := reserved[name]; prev != "" && prev != full {
				return group, fmt.Errorf("conflicting contract types %s and %s in %s", prev, full, svc.Slug)
			}
			reserved[name] = full
			group.messages.add(msg)
		}
	}
	group.names = group.messages.names(model.contractPackage(svc), reserved)
	return group, nil
}

func (model *ProjectModel) contracts(root string) error {
	// Count a message once per public service, including its entire graph.
	// Every dependency of a shared type is therefore also shared. The root
	// package never needs to import any of the service contract packages.
	var services []serviceContracts
	seen, shared := contractSet{}, contractSet{}
	for _, svc := range model.PublicServices() {
		group, err := model.contractsFor(svc)
		if err != nil {
			return err
		}
		for full, msg := range group.messages {
			if seen[full] != nil {
				shared[full] = msg
			}
			seen[full] = msg
		}
		services = append(services, group)
	}
	dir := filepath.Join(root, "internal/biz/contracts")
	domain := protogen.GoImportPath(model.GoModule + "/internal/biz/contracts")
	aliases := shared.names(domain, map[string]protoreflect.FullName{})
	if err := shared.declare(filepath.Join(dir, "shared_gen.go"), "contracts", domain, aliases, nil); err != nil {
		return err
	}
	for _, group := range services {
		svc := group.svc
		names := group.names
		if err := group.messages.declare(filepath.Join(dir, svc.Slug, "types_gen.go"), svc.Slug, model.contractPackage(svc), names, aliases); err != nil {
			return err
		}
		file := svc.Slug + "_rpc_gen.go"
		path := filepath.Join(root, "internal/service", file)
		if len(group.methods) == 0 {
			if err := removeOwnedAdapter(path); err != nil {
				return err
			}
			continue
		}
		c := &contractWriter{GeneratedFile: new(protogen.Plugin).NewGeneratedFile(file, protogen.GoImportPath(model.GoModule+"/internal/service")), svc: svc, names: names}
		c.P(generatedHeader, "package service")
		for _, full := range slices.Sorted(maps.Keys(group.messages)) {
			c.message(group.messages[full])
		}
		for _, m := range group.methods {
			c.method(m)
		}
		raw, err := c.Content()
		if err != nil {
			return err
		}
		if err = writeOwnedGo(path, raw); err != nil {
			return err
		}
	}
	return nil
}
func realChoice(f *protogen.Field) bool { return f.Oneof != nil && !f.Oneof.Desc.IsSynthetic() }
func element(f *protogen.Field) *protogen.Field {
	if f.Desc.IsMap() {
		return f.Message.Fields[1]
	}
	return f
}
func (c *contractWriter) name(m *protogen.Message, wire bool) string {
	if wire {
		return c.QualifiedGoIdent(m.GoIdent)
	}
	return c.QualifiedGoIdent(c.names[m.Desc.FullName()])
}
func (c *contractWriter) fieldType(f *protogen.Field, wire bool) string {
	e := element(f)
	t := scalarGoType(e.Desc.Kind())
	if e.Message != nil {
		t = "*" + c.name(e.Message, wire)
	} else if e.Enum != nil && wire {
		t = c.QualifiedGoIdent(e.Enum.GoIdent)
	}
	if f.Desc.IsMap() {
		return "map[" + scalarGoType(f.Desc.MapKey().Kind()) + "]" + t
	}
	if f.Desc.IsList() {
		return "[]" + t
	}
	if f.Desc.HasPresence() && e.Message == nil && (realChoice(f) || t != "[]byte") {
		return "*" + t
	}
	return t
}
func (c *contractWriter) message(m *protogen.Message) {
	for _, wire := range []bool{false, true} {
		dest := c.name(m, wire)
		c.P("func ", c.converter(m, wire), "(src *", c.name(m, !wire), ")(*", dest, ",error){")
		c.P("if src==nil{return nil,nil};dst:=new(", dest, ")")
		for _, f := range m.Fields {
			c.field(f, wire)
		}
		c.P("return dst,nil}")
	}
}
func (c *contractWriter) converter(m *protogen.Message, wire bool) string {
	prefix := "decode"
	if wire {
		prefix = "encode"
	}
	return prefix + c.svc.GoName + "_" + c.names[m.Desc.FullName()].GoName
}
func (c *contractWriter) field(f *protogen.Field, wire bool) {
	src, dst := "src."+f.GoName, "dst."+f.GoName
	choice := realChoice(f)
	collection := f.Desc.IsMap() || f.Desc.IsList()
	c.P("{")
	switch {
	case collection:
		c.P("if ", src, "!=nil{", dst, "=make(", c.fieldType(f, wire), ",len(", src, "));for k,value:=range ", src, "{")
		src = "value"
		dst += "[k]"
	case choice && !wire:
		c.P("if selected,ok:=src.", f.Oneof.GoName, ".(*", f.GoIdent, ");ok&&selected!=nil{")
		src = "selected." + f.GoName
	case choice || f.Desc.HasPresence() && f.Message == nil && scalarGoType(f.Desc.Kind()) != "[]byte":
		c.P("if ", src, "!=nil{")
		if f.Message == nil {
			src = "*" + src
		}
	}
	e := element(f)
	if e.Message != nil {
		c.P("v,err:=", c.converter(e.Message, wire), "(", src, ");if err!=nil{return nil,err}")
	} else if e.Enum != nil {
		typ := "int32"
		if wire {
			typ = c.QualifiedGoIdent(e.Enum.GoIdent)
		}
		c.P("v:=", typ, "(", src, ")")
	} else {
		c.P("v:=", src)
	}
	if choice && wire {
		group := "dst." + f.Oneof.GoName
		c.P("if ", group, "!=nil{return nil,", protogen.GoImportPath("errors").Ident("New"), "(\"multiple values for oneof ", f.Oneof.Desc.FullName(), "\")}")
		c.P(group, "=&", f.GoIdent, "{", f.GoName, ":v}")
	} else if !collection && f.Message == nil && f.Desc.HasPresence() && (choice || scalarGoType(f.Desc.Kind()) != "[]byte") {
		c.P(dst, "=&v")
	} else {
		c.P(dst, "=v")
	}
	if collection {
		c.P("}}")
	} else if choice || f.Desc.HasPresence() && f.Message == nil && scalarGoType(f.Desc.Kind()) != "[]byte" {
		c.P("}")
	}
	c.P("}")
}
func (c *contractWriter) method(m *MethodModel) {
	in, out := c.name(m.Input, true), c.name(m.Output, true)
	signature := "func(s *" + c.svc.GoName + ") " + m.GoName + "("
	if !m.ClientStream && !m.ServerStream {
		c.P(signature, "ctx ", protogen.GoImportPath("context").Ident("Context"), ",req *", in, ")(*", out, ",error){")
		if m.Composition != nil {
			c.P("return s.app.Provide", c.svc.Resource, "Effects().Compose", m.GoName, "(ctx,req)}")
			return
		}
		c.P("input,err:=", c.converter(m.Input, false), "(req);if err!=nil{return nil,err};result,err:=s.app.", m.GoName, "(ctx,input);if err!=nil{return nil,err};return ", c.converter(m.Output, true), "(result)}")
		return
	}
	if !m.ClientStream {
		signature += "req *" + in + ","
	}
	c.P(signature, "stream ", protogen.GoImportPath(c.svc.PkgImportPath).Ident(c.svc.GoName+"_"+m.GoName+"Server"), ")error{")
	if m.ClientStream {
		c.P("input:=func()(*", c.name(m.Input, false), ",error){msg,err:=stream.Recv();if err!=nil{return nil,err};return ", c.converter(m.Input, false), "(msg)}")
	} else {
		c.P("input,err:=", c.converter(m.Input, false), "(req);if err!=nil{return err}")
	}
	if m.ServerStream {
		c.P("send:=func(value *", c.name(m.Output, false), ")error{msg,err:=", c.converter(m.Output, true), "(value);if err!=nil{return err};return stream.Send(msg)}")
		c.P("return s.app.", m.GoName, "(stream.Context(),input,send)}")
	} else {
		c.P("result,err:=s.app.", m.GoName, "(stream.Context(),input);if err!=nil{return err};msg,err:=", c.converter(m.Output, true), "(result);if err!=nil{return err};return stream.SendAndClose(msg)}")
	}
}
func removeOwnedAdapter(path string) error {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if bytes.HasPrefix(raw, []byte(generatedHeader)) {
		return os.Remove(path)
	}
	return nil
}
