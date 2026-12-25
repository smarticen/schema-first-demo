package cli

import (
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var validNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

type resourceField struct {
	Name      string
	ProtoType string
	Number    int
}

// AddResource creates api/<name>/v1/<name>.proto and api/<name>/v1/error_reason.proto
// with sf.v1 declarative extensions following kratos-layout v3 AIP CRUD conventions.
func AddResource(projectDir, rawName, fieldsCSV string, softDelete bool) error {
	name := strings.ToLower(strings.TrimSpace(rawName))
	if !validNameRe.MatchString(name) || token.Lookup(name).IsKeyword() {
		return fmt.Errorf("invalid resource name %q (expected lowercase identifier matching [a-z][a-z0-9_]*)", rawName)
	}
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
	if err != nil {
		return err
	}

	fields, _, err := parseResourceFields(fieldsCSV)
	if err != nil {
		return err
	}

	pascal := toPascal(name)
	pluralPascal := pluralize(pascal)
	pluralSnake := pluralize(name)
	upper := strings.ToUpper(name)

	protoDir := filepath.Join(absDir, "api", name, "v1")
	resourcePath := filepath.Join(protoDir, name+".proto")
	errPath := filepath.Join(protoDir, "error_reason.proto")
	if fileExists(resourcePath) {
		return fmt.Errorf("resource proto already exists: %s", resourcePath)
	}
	if err := os.MkdirAll(protoDir, 0o755); err != nil {
		return err
	}

	var b strings.Builder
	fmt.Fprintf(&b, `syntax = "proto3";

package %s.v1;

import "buf/validate/validate.proto";
import "google/api/annotations.proto";
import "google/api/field_behavior.proto";
import "google/protobuf/empty.proto";
import "google/protobuf/field_mask.proto";
import "google/protobuf/timestamp.proto";
import "sf/v1/options.proto";

option go_package = "%s/api/%s/v1;v1";

// %sService provides AIP-style CRUD endpoints for %s resources.
service %sService {
  option (sf.v1.service) = {
    domain: "%s"
    owner: "core"
    summary: "%s management service"
    resource: {
      name: "%s"
      table: "%s"
      soft_delete: %t
      generate_crud: true
    }
  };

  rpc Create%s (Create%sRequest) returns (%s) {
    option (google.api.http) = {
      post: "/v1/%s/create"
      body: "%s"
    };
    option (sf.v1.method) = {
      auth: { permissions: ["%s:write"] }
      idempotent: true
      audit_log: true
    };
  }

  rpc List%s (List%sRequest) returns (%sSet) {
    option (google.api.http) = {
      get: "/v1/%s/list"
    };
    option (sf.v1.method) = {
      auth: { permissions: ["%s:read"] }
      cache: { ttl_seconds: 15, key_fields: ["page_size", "page_token", "filter", "order_by"] }
    };
  }

  rpc Get%s (Get%sRequest) returns (%s) {
    option (google.api.http) = {
      get: "/v1/%s/{id}"
    };
    option (sf.v1.method) = {
      auth: { permissions: ["%s:read"] }
      cache: { ttl_seconds: 30, key_fields: ["id"] }
    };
  }

  rpc Update%s (Update%sRequest) returns (%s) {
    option (google.api.http) = {
      put: "/v1/%s/update"
      body: "%s"
    };
    option (sf.v1.method) = {
      auth: { permissions: ["%s:write"] }
      audit_log: true
    };
  }

  rpc Delete%s (Delete%sRequest) returns (google.protobuf.Empty) {
    option (google.api.http) = {
      delete: "/v1/%s/{id}"
    };
    option (sf.v1.method) = {
      auth: { permissions: ["%s:write"] }
      audit_log: true
    };
  }
}
`,
		name, cfg.GoModule, name,
		pascal, name, pascal,
		name, pascal, pascal, pluralSnake, softDelete,
		pascal, pascal, pascal, pluralSnake, name, name,
		pluralPascal, pluralPascal, pascal, pluralSnake, name,
		pascal, pascal, pascal, pluralSnake, name,
		pascal, pascal, pascal, pluralSnake, name, name,
		pascal, pascal, pluralSnake, name,
	)

	if softDelete {
		fmt.Fprintf(&b, `
enum %sStatus {
  %s_STATUS_UNSPECIFIED = 0;
  %s_STATUS_ACTIVE = 1;
  %s_STATUS_DELETED = 2;
}
`, pascal, upper, upper, upper)
	}

	fmt.Fprintf(&b, "\nmessage %s {\n  string id = 1 [(buf.validate.field) = { string: { uuid: true }, ignore: IGNORE_IF_ZERO_VALUE }];\n", pascal)
	next := 2
	for _, f := range fields {
		fmt.Fprintf(&b, "  %s %s = %d [(sf.v1.field) = { filterable: true, sortable: true }];\n", f.ProtoType, f.Name, next)
		next++
	}
	fmt.Fprintf(&b, "  google.protobuf.Timestamp created_at = %d;\n", next)
	next++
	fmt.Fprintf(&b, "  google.protobuf.Timestamp updated_at = %d;\n", next)
	next++
	if softDelete {
		fmt.Fprintf(&b, "  %sStatus status = %d;\n", pascal, next)
	}
	b.WriteString("}\n")

	fmt.Fprintf(&b, `
message %sSet {
  repeated %s %s = 1;
  string next_page_token = 2;
}

message Create%sRequest {
  %s %s = 1 [(google.api.field_behavior) = REQUIRED];
}

message Get%sRequest {
  string id = 1 [
    (google.api.field_behavior) = REQUIRED,
    (buf.validate.field).string.uuid = true
  ];
}

message List%sRequest {
  int32 page_size = 1 [(buf.validate.field).int32 = { gte: 0, lte: 100 }];
  string page_token = 2;
  string filter = 3;
  string order_by = 4;
}

message Update%sRequest {
  %s %s = 1 [(google.api.field_behavior) = REQUIRED];
  google.protobuf.FieldMask update_mask = 2 [(google.api.field_behavior) = REQUIRED];
  option (buf.validate.message).cel = {
    id: "%s.update.identity"
    message: "%s.id and at least one update_mask path are required"
    expression: "has(this.%s) && this.%s.id != '' && this.update_mask.paths.size() > 0"
  };
}

message Delete%sRequest {
  string id = 1 [
    (google.api.field_behavior) = REQUIRED,
    (buf.validate.field).string.uuid = true
  ];
}
`,
		pascal, pascal, pluralSnake,
		pascal, pascal, name,
		pascal,
		pluralPascal,
		pascal, pascal, name,
		name, name, name, name,
		pascal,
	)

	if err := os.WriteFile(resourcePath, []byte(b.String()), 0o644); err != nil {
		return err
	}
	fmt.Printf("[ADD] created %s\n", resourcePath)
	if _, err := EnsureBufProtovalidateDep(absDir); err != nil {
		return err
	}

	if !fileExists(errPath) {
		errProto := fmt.Sprintf(`syntax = "proto3";

package %s.v1;

import "errors/errors.proto";
import "sf/v1/options.proto";

option go_package = "%s/api/%s/v1;v1";

enum ErrorReason {
  %s_UNSPECIFIED = 0;
  %s_NOT_FOUND = 1 [(errors.code) = 404, (sf.v1.error) = {
    message: "%s not found"
    i18n_key: "err.%s.not_found"
  }];
  %s_INVALID_ARGUMENT = 2 [(errors.code) = 400, (sf.v1.error) = {
    message: "invalid %s argument"
    i18n_key: "err.%s.invalid_argument"
  }];
}
`, name, cfg.GoModule, name, upper, upper, name, name, upper, name, name)
		if err := os.WriteFile(errPath, []byte(errProto), 0o644); err != nil {
			return err
		}
		fmt.Printf("[ADD] created %s\n", errPath)
	}
	fmt.Printf("Run `sf generate` to generate Go/HTTP/gRPC stubs, errors, policy middleware, SQL, biz, data, service, server wiring, tests & Wire.\n")
	return nil
}

func parseResourceFields(csv string) ([]resourceField, bool, error) {
	csv = strings.TrimSpace(csv)
	if csv == "" {
		return nil, false, nil
	}
	seen := map[string]bool{
		"id": true, "created_at": true, "updated_at": true, "status": true,
	}
	var fields []resourceField
	needsTS := false
	for _, part := range strings.Split(csv, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, typ, ok := strings.Cut(part, ":")
		if !ok {
			return nil, false, fmt.Errorf("invalid field spec %q (expected name:type)", part)
		}
		name = strings.ToLower(strings.TrimSpace(name))
		typ = strings.ToLower(strings.TrimSpace(typ))
		if !validNameRe.MatchString(name) {
			return nil, false, fmt.Errorf("invalid field name %q", name)
		}
		if seen[name] {
			return nil, false, fmt.Errorf("duplicate or reserved field name %q", name)
		}
		seen[name] = true
		var protoType string
		switch typ {
		case "string", "bool", "int32", "int64", "uint32", "uint64", "float", "double":
			protoType = typ
		case "timestamp":
			protoType = "google.protobuf.Timestamp"
			needsTS = true
		default:
			return nil, false, fmt.Errorf("unsupported field type %q for %q (supported: string, bool, int32, int64, uint32, uint64, float, double, timestamp)", typ, name)
		}
		fields = append(fields, resourceField{Name: name, ProtoType: protoType})
	}
	return fields, needsTS, nil
}

func toPascal(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' })
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]))
		if len(p) > 1 {
			b.WriteString(strings.ToLower(p[1:]))
		}
	}
	return b.String()
}

func pluralize(s string) string {
	if s == "" {
		return s
	}
	lower := strings.ToLower(s)
	if strings.HasSuffix(lower, "y") && len(s) > 1 {
		prev := lower[len(lower)-2]
		if prev != 'a' && prev != 'e' && prev != 'i' && prev != 'o' && prev != 'u' {
			return s[:len(s)-1] + "ies"
		}
	}
	if strings.HasSuffix(lower, "s") || strings.HasSuffix(lower, "x") || strings.HasSuffix(lower, "z") || strings.HasSuffix(lower, "ch") || strings.HasSuffix(lower, "sh") {
		return s + "es"
	}
	return s + "s"
}
