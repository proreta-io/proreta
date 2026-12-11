package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/proreta-io/proreta/backend/internal/api/gen"
)

func TestBuildMCPTools(t *testing.T) {
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	tools, err := buildMCPTools(spec)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range tools {
		names = append(names, tl.name)
	}
	var want []string
	for _, id := range tokenOperations {
		want = append(want, strings.ToLower(id[:1])+id[1:])
	}
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Fatalf("tools = %v, want exactly the operations that accept a token: %v", names, want)
	}
	for _, tl := range tools {
		b, err := json.Marshal(tl.schema)
		if err != nil {
			t.Fatalf("%s: %v", tl.name, err)
		}
		if tl.schema["type"] != "object" || tl.description == "" {
			t.Errorf("%s: schema type %v, description %q", tl.name, tl.schema["type"], tl.description)
		}
		if strings.Contains(string(b), "#/components/") {
			t.Errorf("%s: a reference still points into components: %s", tl.name, b)
		}
		// Every reference resolves inside the tool schema.
		defs, _ := tl.schema["$defs"].(map[string]any)
		for _, m := range schemaRefRE.FindAllStringSubmatch(strings.ReplaceAll(string(b), "#/$defs/", "#/components/schemas/"), -1) {
			if _, ok := defs[m[1]]; !ok {
				t.Errorf("%s: $defs lacks %s", tl.name, m[1])
			}
		}
		if tl.method == http.MethodGet && tl.hasBody {
			t.Errorf("%s: a GET with a body", tl.name)
		}
	}
	// The path parameter of a per-monitor tool is an argument and is required; create takes a body.
	for _, tl := range tools {
		switch tl.name {
		case "getMonitor":
			if !slices.Contains(tl.schema["required"].([]any), any("monitorId")) {
				t.Errorf("getMonitor requires %v", tl.schema["required"])
			}
		case "createMonitor":
			if !tl.hasBody || !tl.bodyRequired || tl.schema["$defs"] == nil {
				t.Errorf("createMonitor: body %v/%v, defs %v", tl.hasBody, tl.bodyRequired, tl.schema["$defs"] != nil)
			}
		}
	}
}
