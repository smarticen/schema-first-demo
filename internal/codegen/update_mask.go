package codegen

import (
	"strings"

	"go.einride.tech/aip/fieldbehavior"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// MaskedResource identifies the flat Update<Resource>Request shape emitted by
// sf. Field masks are relative to the resource, not to the request. Restrict
// this optimization to the two-field envelope and flat fields: the AIP helper
// matches exact paths and would otherwise skip nested required constraints.
func MaskedResource(request protoreflect.MessageDescriptor) string {
	if request == nil || !strings.HasPrefix(string(request.Name()), "Update") {
		return ""
	}
	fields := request.Fields()
	mask := fields.ByName("update_mask")
	if fields.Len() != 2 || mask == nil || mask.Message() == nil ||
		mask.Message().FullName() != "google.protobuf.FieldMask" || mask.IsList() {
		return ""
	}
	resource := fields.Get(1 - mask.Index())
	obj := resource.Message()
	if obj == nil || resource.IsList() || resource.IsMap() ||
		string(request.Name()) != "Update"+string(obj.Name())+"Request" || obj.Fields().ByName("id") == nil {
		return ""
	}
	needed := false
	for i := 0; i < obj.Fields().Len(); i++ {
		f := obj.Fields().Get(i)
		// A scalar map's synthetic entry has no nested required fields.
		if child := f.Message(); child != nil && child.FullName() != "google.protobuf.Timestamp" &&
			(!f.IsMap() || f.MapValue().Message() != nil) {
			return ""
		}
		if f.Name() != "id" && fieldbehavior.Has(f, annotations.FieldBehavior_REQUIRED) {
			needed = true
		}
	}
	if !needed {
		return ""
	}
	return string(resource.Name())
}

func (p *ProjectModel) MaskedUpdateRequests() []RequestMessageModel {
	var out []RequestMessageModel
	for _, request := range p.RequestMessages() {
		if request.ResourceField != "" {
			out = append(out, request)
		}
	}
	return out
}
