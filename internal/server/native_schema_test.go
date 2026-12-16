package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Check the public contract actually sent over MCP, without starting DIALux.
func TestNativeSchemaDiscovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	server := New(Config{Root: t.TempDir()})
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name != "dialux_prepare_native" {
			continue
		}
		encoded, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]json.RawMessage `json:"properties"`
			Required   []string                   `json:"required"`
		}
		if err := json.Unmarshal(encoded, &schema); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"photometry", "observers", "downlight_ies_path", "spotlight_ies_path", "layout_path"} {
			if _, ok := schema.Properties[key]; !ok {
				t.Errorf("missing %s", key)
			}
			for _, required := range schema.Required {
				if required == key {
					t.Errorf("%s must remain optional", key)
				}
			}
		}
		for _, field := range []string{`"lamp_data_ldt"`, `"lamp_data_sha256"`, `"sha256"`, `"position_m"`, `"azimuth_step_deg"`} {
			if !strings.Contains(string(encoded), field) {
				t.Errorf("missing nested field %s", field)
			}
		}
		return
	}
	t.Fatal("missing dialux_prepare_native")
}
