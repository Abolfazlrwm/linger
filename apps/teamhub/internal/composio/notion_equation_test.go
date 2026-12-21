package composio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNotionPageImportsEquationBlocks(t *testing.T) {
	blocks := json.RawMessage(`{"results":[
		{"type":"paragraph","paragraph":{"rich_text":[{"plain_text":"Energy:"}]}},
		{"type":"equation","equation":{"expression":" E = mc^2 "}},
		{"type":"equation","equation":{"expression":"\\begin{aligned}\na &= b + c \\\\\nd &= e\n\\end{aligned}"}},
		{"type":"equation","equation":{"expression":"  "}},
		{"type":"equation"},
		{"type":"paragraph","paragraph":{"rich_text":[{"plain_text":"Done"}]}}
	]}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request proxyRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		if request.Endpoint != "/v1/blocks/page/children" {
			t.Errorf("unexpected endpoint %s", request.Endpoint)
			return
		}
		_ = json.NewEncoder(w).Encode(proxyResponse{Status: http.StatusOK, Data: blocks})
	}))
	defer server.Close()
	client, err := newTestClient(Config{BaseURL: server.URL, APIKey: "key", HTTPClient: server.Client(), RetryLimit: -1})
	if err != nil {
		t.Fatal(err)
	}
	page, err := client.GetNotionPage(t.Context(), "account", NotionResource{ID: "page", Kind: "notion_page"})
	if err != nil {
		t.Fatal(err)
	}
	want := "Energy:\n" +
		"$$\nE = mc^2\n$$\n" +
		"$$\n\\begin{aligned}\na &= b + c \\\\\nd &= e\n\\end{aligned}\n$$\n" +
		"Done\n"
	if page.Markdown != want {
		t.Fatalf("page Markdown = %q, want %q", page.Markdown, want)
	}
}
