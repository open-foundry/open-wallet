package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestStdio(t *testing.T) {
	if origin := os.Getenv("TEST_WALLET_ORIGIN"); origin != "" {
		b := bridge{http.DefaultClient, origin, "shared", "synthetic"}
		if err := b.server(false).Run(context.Background(), &mcp.StdioTransport{}); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/report" || r.URL.Query().Get("space") != "shared" || r.Header.Get("Authorization") != "Bearer synthetic" {
			t.Error("invalid request")
		}
		w.Write([]byte(`{"worth":"11000.00","income":"2700.00","warnings":[]}`))
	}))
	defer api.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStdio$")
	cmd.Env = append(os.Environ(), "TEST_WALLET_ORIGIN="+api.URL)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "transactions" {
			t.Error("details exposed by default")
		}
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "worth", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	out, ok := result.StructuredContent.(map[string]any)
	if !ok || out["worth"] != "11000.00" || out["income"] != nil {
		t.Fatalf("invalid result: %+v", result)
	}
}
