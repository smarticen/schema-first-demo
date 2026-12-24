package codegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIncrementalRPCOwnership(t *testing.T) {
	root := t.TempDir()
	method := &MethodModel{GoName: "Search", InputGoName: "Request", OutputGoName: "Response"}
	service := &ServiceModel{Slug: "page", Resource: "Page", GoName: "PageService", PkgAlias: "pagev1", PkgImportPath: "demo/api/page/v1", Methods: []*MethodModel{method}}
	syncMethods := func() {
		t.Helper()
		if err := syncMissingMethods(root, "", &ProjectModel{}, service); err != nil {
			t.Fatal(err)
		}
	}
	syncMethods()
	servicePath := filepath.Join(root, "internal", "service", "page_search.go")
	bizPath := filepath.Join(root, "internal", "biz", "page_search.go")
	custom := "package biz\nfunc (uc *PageUsecase) Search() string {return \"custom\"}\n"
	if err := os.WriteFile(bizPath, []byte(custom), 0644); err != nil {
		t.Fatal(err)
	}
	method.InputGoName = "NewRequest"
	syncMethods()
	actual, err := os.ReadFile(servicePath)
	if err != nil || !strings.Contains(string(actual), "pagev1.NewRequest") {
		t.Fatalf("updated stub: %s %v", actual, err)
	}
	service.Methods = nil
	syncMethods()
	if _, err := os.Stat(servicePath); !os.IsNotExist(err) {
		t.Fatalf("obsolete stub: %v", err)
	}
	body, err := os.ReadFile(bizPath)
	if err != nil || string(body) != custom {
		t.Fatalf("business method changed: %s %v", body, err)
	}
}
