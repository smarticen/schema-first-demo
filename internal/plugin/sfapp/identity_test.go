package sfapp

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sfgo"
	"schema-first-demo/internal/plugin/sftypescript"
	"schema-first-demo/internal/sfopts"
)

func TestRenamedResourceIdentity(t *testing.T) {
	const file = "models.proto"
	const source = `syntax = "proto3";
package model.v1;
import "google/api/resource.proto";
import "sf/arch/v2/arch.proto";
message Comment {
  option (google.api.resource).type = "api.example.com/Comment";
  string subject = 1 [(google.api.resource_reference).type = "api.example.com/WorkItem"];
}
message WorkItem {
  option (google.api.resource).type = "api.example.com/WorkItem";
  option (sf.arch.v2.type_contract).crud.identity = "api.example.com/Task";
  string title = 1;
}`
	fds, err := compileProtos(map[string]string{file: source}, []string{file})
	if err != nil {
		t.Fatal(err)
	}
	opts := codegen.Options{GoModule: "example.com/app", DB: "sqlite"}
	gen, err := opts.NewPlugin(fds)
	if err != nil {
		t.Fatal(err)
	}
	api, err := prepareAPI(gen, Config{GoModule: opts.GoModule, Models: []string{file}})
	if err != nil {
		t.Fatal(err)
	}
	goPlan, err := sfgo.Prepare(opts, api.set)
	if err != nil {
		t.Fatal(err)
	}
	request, err := opts.NewPlugin(api.set)
	if err != nil {
		t.Fatal(err)
	}
	service := request.FilesByPath["work_item/v1/work_item.proto"].Desc.Services().ByName("WorkItemService")
	rule, ok := sfopts.GetHTTPRule(service.Methods().ByName("ListWorkItems"))
	if !ok || rule.Path != "/v1/work_items/list" {
		t.Fatalf("unexpected WorkItem list endpoint: %+v", rule)
	}
	node, err := sftypescript.Prepare(request, v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, "sqlite")
	if err != nil {
		t.Fatal(err)
	}
	for target, list := range map[string][]*codegen.ResourceSpec{"go": goPlan.Storage, "typescript": node.Resources} {
		resources := map[string]*codegen.ResourceSpec{}
		for _, r := range list {
			resources[r.Name] = r
		}
		item, comment := resources["work_item"], resources["comment"]
		if item == nil || item.Identity != "api.example.com/Task" || item.ResourceType != "api.example.com/WorkItem" || item.Table != "work_items" {
			t.Fatalf("%s: wrong identity or current type: %+v", target, item)
		}
		if comment == nil || comment.Identity != "api.example.com/Comment" {
			t.Fatalf("%s: missing default identity: %+v", target, comment)
		}
		ref := comment.Fields[0].Reference
		if ref == nil || ref.Type != item.ResourceType || ref.Name != item.Name || ref.Table != item.Table {
			t.Fatalf("%s: incorrect target after rename: %+v", target, ref)
		}
	}
	if err := node.Render(""); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range request.Response().File {
		files[f.GetName()] = f.GetContent()
	}
	for _, fragment := range []string{"api.listWorkItems(", "response.workItems", "api.createWorkItem({ workItem:"} {
		if !strings.Contains(files["resource.ts"], fragment) {
			t.Errorf("missing SDK binding %s", fragment)
		}
	}
	if !strings.Contains(files["__sf_node/gen/resource_sql.ts"], `databaseName: "task"`) {
		t.Fatal("the Node database lost its original filename after the API rename")
	}
}
