package codegen

import (
	"bytes"
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type Bindings struct {
	SQLCAlternative string `yaml:"sqlc_alternative"`
	SQLC            bool   `yaml:"sqlc"`
	Application     string
	Hooks           []string
	Scopes          map[string]string
	Middleware      string
	ResponseGuard   string `yaml:"response_guard"`
	Principal       string
	Cookie          string
	Schedule        string
	Routes          []string
	HTTPHandlers    map[string]string `yaml:"http_handlers"`
	Downloads       string
	DownloadAuth    string `yaml:"download_auth"`
	DownloadGuard   string `yaml:"download_guard"`
	Local           string
	Header          string

	TransactionEffect string `yaml:"transaction_effect"`
	port              []byte
	transactions      transactionEffects
}

func (config *Bindings) HasHook(name string) bool {
	if config == nil {
		return false
	}
	return slices.Contains(config.Hooks, name)
}

// ReadBindings reads application settings without requiring a descriptor model.
func ReadBindings(root string) (*Bindings, error) {
	path := filepath.Join(root, "schema", "bindings", "app.yaml")
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	binding := new(Bindings)
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err = dec.Decode(binding); err != nil {
		return nil, err
	}
	if !token.IsIdentifier(binding.Application) || !token.IsExported(binding.Application) {
		return nil, fmt.Errorf("invalid application type %q", binding.Application)
	}
	if binding.Cookie != "" && binding.Middleware == "" {
		return nil, fmt.Errorf("bindings.cookie requires bindings.middleware")
	}
	if binding.ResponseGuard != "" && binding.Middleware == "" {
		return nil, fmt.Errorf("bindings.response_guard requires bindings.middleware")
	}
	if strings.TrimSpace(binding.TransactionEffect) != binding.TransactionEffect {
		return nil, fmt.Errorf("invalid transaction_effect %q", binding.TransactionEffect)
	}
	if binding.DownloadAuth != "" && binding.Downloads == "" {
		return nil, fmt.Errorf("bindings.download_auth requires bindings.downloads")
	}
	if binding.DownloadGuard != "" && binding.DownloadAuth == "" {
		return nil, fmt.Errorf("bindings.download_guard requires bindings.download_auth")
	}
	if err = validateHTTPHandlers(binding); err != nil {
		return nil, err
	}

	if binding.SQLCAlternative != "" && (!binding.SQLC || binding.SQLCAlternative != "postgres") {
		return nil, fmt.Errorf("sqlc_alternative requires sqlc: true and supports postgres only")
	}
	if len(binding.Scopes) != 0 && !binding.SQLC {
		return nil, fmt.Errorf("bindings.scopes requires sqlc: true")
	}
	for resource, name := range binding.Scopes {
		if !token.IsIdentifier(name) || !token.IsExported(name) {
			return nil, fmt.Errorf("invalid sqlc scope for %s: %q", resource, name)
		}
	}
	return binding, nil
}

func (model *ProjectModel) readBindings(root string) error {
	// Lint and generation can reuse a model after its bindings change.
	if model.Bindings != nil && model.Bindings.TransactionEffect != "" {
		model.transactionProviders("")
	}
	model.Bindings = nil
	binding, err := ReadBindings(root)
	if err != nil || binding == nil {
		return err
	}
	path := filepath.Join(root, "schema", "bindings", "app.yaml")
	binding.port, err = model.applicationPort(binding)
	if err == nil {
		err = model.bindTransactions(binding)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	model.Bindings = binding
	return nil
}

func (model *ProjectModel) bind(root, dir string) error {
	binding := model.Bindings
	if binding == nil {
		return nil
	}
	if err := writeOwnedGo(filepath.Join(root, "internal/biz/application_gen.go"), binding.port); err != nil {
		return err
	}
	const transactionFile = "internal/biz/transaction_effects_gen.go"
	if binding.TransactionEffect != "" {
		if err := (GoOutput{Root: root}).boundFile(dir, transactionFile, "transaction_effects", binding.transactions); err != nil {
			return err
		}
	} else if err := removeOwnedAdapter(filepath.Join(root, transactionFile)); err != nil {
		return err
	}
	files := map[string]string{"cmd/server/wire.go": "app_wire", "internal/server/hooks.go": "app_hooks", "internal/server/http.go": "app_http", "internal/server/grpc.go": "app_grpc"}
	if binding.Schedule != "" {
		files["internal/server/worker_gen.go"] = "worker"
	} else if err := removeOwnedAdapter(filepath.Join(root, "internal/server/worker_gen.go")); err != nil {
		return err
	}
	const statementPort = "internal/biz/statements_gen.go"
	if binding.SQLC {
		files[statementPort] = "statement_port"
	} else if err := removeOwnedAdapter(filepath.Join(root, statementPort)); err != nil {
		return err
	}
	for dest, name := range files {
		if err := (GoOutput{Root: root}).boundFile(dir, dest, name, model); err != nil {
			return err
		}
	}
	return model.contracts(root)
}

const generatedHeader = "// Code generated by sf. DO NOT EDIT.\n\n"

func (out GoOutput) boundFile(dir, dest, name string, ctx any) error {
	raw, err := RenderTemplate(dir, "go/"+name+".go.tmpl", ctx)
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(raw, []byte("// Code generated")) {
		raw = append([]byte(generatedHeader), raw...)
	}
	if out.Emit != nil {
		return out.writeGo(dest, raw)
	}
	return writeOwnedGo(out.path(dest), raw)
}
func (model *ProjectModel) adapters(root, dir string, svc *ServiceModel) error {
	ctx := serviceRenderCtx{Project: model, Service: svc, Dialect: model.DB}
	files := map[string]string{}
	if svc.IsCRUD {
		files["data/"+svc.Slug] = "data"
		files["data/"+svc.Slug+"_test"] = "data_test"
	}
	if !svc.Internal {
		if svc.IsCRUD {
			files["service/"+svc.Slug] = "service"
			files["service/"+svc.Slug+"_test"] = "service_test"
		} else {
			files["service/"+svc.Slug] = "service_noncrud"
		}
	}
	for dest, name := range files {
		if err := (GoOutput{Root: root}).boundFile(dir, "internal/"+dest+".go", name, ctx); err != nil {
			return err
		}
	}
	return nil
}
func scalarGoType(kind protoreflect.Kind) string {
	switch kind {
	case protoreflect.StringKind:
		return "string"
	case protoreflect.BoolKind:
		return "bool"
	case protoreflect.FloatKind:
		return "float32"
	case protoreflect.DoubleKind:
		return "float64"
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind, protoreflect.EnumKind:
		return "int32"
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return "int64"
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return "uint32"
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return "uint64"
	case protoreflect.BytesKind:
		return "[]byte"
	default:
		return "any"
	}
}
func writeOwnedGo(path string, raw []byte) error {
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && !bytes.HasPrefix(existing, []byte("// Code generated by sf. DO NOT EDIT.")) {
		return fmt.Errorf("refusing to replace hand-written file %s", path)
	}
	return writeFormattedGo(path, raw)
}

// HTTPHandlers mount existing protocol handlers (for example an event feed).
// Only static, disjoint subtrees are legal. The handler owns its authorization.
var handlerPrefix = regexp.MustCompile(`^/(?:[A-Za-z0-9_-]+/)+$`)

func validateHTTPHandlers(b *Bindings) error {
	used := []string{"/rpc/", "/v1/"}
	for _, path := range []string{b.Downloads, b.Local} {
		if path != "" {
			used = append(used, strings.TrimRight(path, "/")+"/")
		}
	}
	for name, prefix := range b.HTTPHandlers {
		if !handlerPrefix.MatchString(prefix) {
			return fmt.Errorf("invalid HTTP handler prefix %q for %s", prefix, name)
		}
		for _, prior := range used {
			if strings.HasPrefix(prefix, prior) || strings.HasPrefix(prior, prefix) {
				return fmt.Errorf("overlapping HTTP handlers %q and %q", prior, prefix)
			}
		}
		used = append(used, prefix)
	}
	return nil
}
