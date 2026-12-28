package codegen

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"google.golang.org/protobuf/compiler/protogen"
)

// Contracts contain plain Go values. Each RPC adapter owns the conversion at
// the transport boundary, including presence and oneof selection.
type contractWriter struct {
	*protogen.GeneratedFile
	svc    *ServiceModel
	types  strings.Builder
	seen   map[string]protogen.GoIdent
	domain protogen.GoImportPath
}

func (model *ProjectModel) contractPackage(svc *ServiceModel) protogen.GoImportPath {
	return protogen.GoImportPath(model.GoModule + "/internal/biz/contracts/" + svc.Slug)
}

func (model *ProjectModel) contracts(root string) error {
	for _, svc := range model.Services {
		if svc.Internal {
			continue
		}
		plugin := new(protogen.Plugin)
		file := svc.Slug + "_rpc_gen.go"
		c := &contractWriter{GeneratedFile: plugin.NewGeneratedFile(file, protogen.GoImportPath(model.GoModule+"/internal/service")), svc: svc, seen: map[string]protogen.GoIdent{}, domain: model.contractPackage(svc)}
		c.P(generatedHeader, "package service")
		fmt.Fprintf(&c.types, "%spackage %s\n", generatedHeader, svc.Slug)
		for _, m := range svc.Methods {
			if svc.IsCRUD && m.CRUDRole != "" {
				continue
			}
			for _, msg := range []*protogen.Message{m.Input, m.Output} {
				if err := c.message(msg); err != nil {
					return err
				}
			}
			c.method(m)
		}
		if len(c.seen) == 0 {
			if err := removeOwnedAdapter(filepath.Join(root, "internal/service", file)); err != nil {
				return err
			}
			if err := removeOwnedAdapter(filepath.Join(root, "internal/biz/contracts", svc.Slug, "types_gen.go")); err != nil {
				return err
			}
			continue
		}
		raw, err := c.Content()
		if err != nil {
			return err
		}
		if err = writeOwnedGo(filepath.Join(root, "internal/biz/contracts", svc.Slug, "types_gen.go"), []byte(c.types.String())); err != nil {
			return err
		}
		if err = writeOwnedGo(filepath.Join(root, "internal/service", file), raw); err != nil {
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
	return c.QualifiedGoIdent(c.domain.Ident(m.GoIdent.GoName))
}
func (c *contractWriter) fieldType(f *protogen.Field, wire, local bool) string {
	e := element(f)
	t := scalarGoType(e.Desc.Kind())
	if e.Message != nil {
		if local {
			t = "*" + e.Message.GoIdent.GoName
		} else {
			t = "*" + c.name(e.Message, wire)
		}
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
func (c *contractWriter) message(m *protogen.Message) error {
	n := m.GoIdent.GoName
	if prev, ok := c.seen[n]; ok {
		if prev != m.GoIdent {
			return fmt.Errorf("conflicting contract types %v and %v", prev, m.GoIdent)
		}
		return nil
	}
	c.seen[n] = m.GoIdent
	fmt.Fprintf(&c.types, "type %s struct{\n", n)
	for _, f := range m.Fields {
		fmt.Fprintf(&c.types, "%s %s %q\n", f.GoName, c.fieldType(f, false, true), fmt.Sprintf("json:%q", string(f.Desc.Name())+",omitempty"))
	}
	c.types.WriteString("}\n")
	for _, f := range m.Fields {
		if sub := element(f).Message; sub != nil {
			if err := c.message(sub); err != nil {
				return err
			}
		}
	}
	for _, wire := range []bool{false, true} {
		dest := c.name(m, wire)
		c.P("func ", c.converter(m, wire), "(src *", c.name(m, !wire), ")(*", dest, ",error){")
		c.P("if src==nil{return nil,nil};dst:=new(", dest, ")")
		for _, f := range m.Fields {
			c.field(f, wire)
		}
		c.P("return dst,nil}")
	}
	return nil
}
func (c *contractWriter) converter(m *protogen.Message, wire bool) string {
	prefix := "decode"
	if wire {
		prefix = "encode"
	}
	return prefix + c.svc.GoName + "_" + m.GoIdent.GoName
}
func (c *contractWriter) field(f *protogen.Field, wire bool) {
	src, dst := "src."+f.GoName, "dst."+f.GoName
	choice := realChoice(f)
	collection := f.Desc.IsMap() || f.Desc.IsList()
	c.P("{")
	switch {
	case collection:
		c.P("if ", src, "!=nil{", dst, "=make(", c.fieldType(f, wire, false), ",len(", src, "));for k,value:=range ", src, "{")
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
