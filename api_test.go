package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vultr/govultr/v3"
)

func TestCallAPISendsBodyVerbatim(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"block":{"tier":"performance"}}`))
	}))
	defer srv.Close()

	client := govultr.NewClient(srv.Client())
	if err := client.SetBaseURL(srv.URL); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := callAPI(context.Background(), client, "post", "/v2/blocks", `{"region":"nrt","size_gb":80,"tier":"performance"}`, &out)
	if err != nil {
		t.Fatal(err)
	}
	if gotMethod != "POST" || gotPath != "/v2/blocks" {
		t.Fatalf("sent %s %s", gotMethod, gotPath)
	}
	if !strings.Contains(gotBody, `"tier":"performance"`) {
		t.Fatalf("tier was not sent: %s", gotBody)
	}
	if !strings.Contains(out.String(), `"tier": "performance"`) {
		t.Fatalf("unexpected output: %s", out.String())
	}
}

func TestCallAPIEmptyResponsePrintsNothing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	client := govultr.NewClient(srv.Client())
	_ = client.SetBaseURL(srv.URL)
	var out bytes.Buffer
	if err := callAPI(context.Background(), client, "DELETE", "/v2/blocks/x", "", &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no output, got %q", out.String())
	}
}

func TestCallAPIRejectsBadInput(t *testing.T) {
	client := govultr.NewClient(nil)
	for _, c := range []struct{ method, path, body string }{
		{"FETCH", "/v2/blocks", ""},
		{"GET", "blocks", ""},
		{"POST", "/v2/blocks", "{not json"},
	} {
		if err := callAPI(context.Background(), client, c.method, c.path, c.body, io.Discard); err == nil {
			t.Errorf("%s %s %q: expected an error", c.method, c.path, c.body)
		}
	}
}
