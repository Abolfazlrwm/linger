package composio

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func importNotionPage(t *testing.T, blocks json.RawMessage) NotionSnapshot {
	t.Helper()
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
	return page
}

func TestNotionPagePreservesRichTextRuns(t *testing.T) {
	blocks := json.RawMessage(`{"results":[
		{"type":"paragraph","paragraph":{"rich_text":[{"plain_text":"\u67e5"},{"plain_text":"\u770b","annotations":{"bold":true}},{"plain_text":"  v1"},{"plain_text":".2!"}]}},
		{"type":"code","code":{"rich_text":[{"plain_text":"if ready:"},{"plain_text":"\n    "},{"plain_text":"run()\n"}]}}
	]}`)
	page := importNotionPage(t, blocks)
	want := "\u67e5\u770b  v1.2!\n```\nif ready:\n    run()\n```\n"
	if page.Markdown != want {
		t.Fatalf("page Markdown = %q, want %q", page.Markdown, want)
	}
}

func TestNotionPageKeepsToggleLabelsBeforeChildren(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request proxyRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		var blocks json.RawMessage
		switch request.Endpoint {
		case "/v1/blocks/page/children":
			blocks = json.RawMessage(`{"results":[
				{"id":"question","type":"toggle","has_children":true,"toggle":{"rich_text":[{"plain_text":"Ship "},{"plain_text":"v2?"}]}},
				{"id":"next","type":"toggle","toggle":{"rich_text":[{"plain_text":"Next steps"}]}}
			]}`)
		case "/v1/blocks/question/children":
			blocks = json.RawMessage(`{"results":[{"type":"paragraph","paragraph":{"rich_text":[{"plain_text":"Yes."}]}}]}`)
		default:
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
	if want := "Ship v2?\nYes.\nNext steps\n"; page.Markdown != want {
		t.Fatalf("page Markdown = %q, want %q", page.Markdown, want)
	}
}

func TestNotionResourceAndPropertyPreserveRichTextRuns(t *testing.T) {
	for _, wire := range []string{
		`{"id":"db","object":"database","title":[{"plain_text":"  v1"},{"plain_text":".2  "}]}`,
		`{"id":"page","object":"page","properties":{"Name":{"type":"title","title":[{"plain_text":"v1"},{"plain_text":".2"}]}}}`,
	} {
		if resource, ok := parseNotionResource(json.RawMessage(wire)); !ok || resource.Title != "v1.2" {
			t.Errorf("resource = %+v, ok = %v, want title v1.2", resource, ok)
		}
	}
	properties := map[string]json.RawMessage{
		"Status": json.RawMessage(`{"type":"rich_text","rich_text":[{"plain_text":"  in"},{"plain_text":"  "},{"plain_text":"progress"},{"plain_text":"! "}]}`),
		"Empty":  json.RawMessage(`{"type":"rich_text","rich_text":[{"plain_text":" "}]}`),
	}
	if row := notionPropertyValues(properties); len(row) != 1 || row[0] != "Status: in  progress!" {
		t.Errorf("row = %q, want one nonempty property with its original internal spacing", row)
	}
}

func TestNotionCodeCaptionFollowsClosingFence(t *testing.T) {
	page := importNotionPage(t, json.RawMessage(`{"results":[
		{"type":"code","code":{
			"rich_text":[{"plain_text":"\u0060\u0060\u0060go\nrun()\n\u0060\u0060\u0060"}],
			"caption":[{"plain_text":"Run "},{"plain_text":"v1"},{"plain_text":".2"}]
		}},
		{"type":"code","code":{"rich_text":[{"plain_text":"run()\n"}],"caption":[{"plain_text":" \n "}]}},
		{"type":"paragraph","paragraph":{"rich_text":[{"plain_text":"Next steps"}]}}
	]}`))
	want := "````\n```go\nrun()\n```\n````\nRun v1.2\n```\nrun()\n```\nNext steps\n"
	if page.Markdown != want {
		t.Fatalf("page Markdown = %q, want %q", page.Markdown, want)
	}
}

func TestNotionPageKeepsMediaCaptionsWithoutFileURLs(t *testing.T) {
	page := importNotionPage(t, json.RawMessage(`{"results":[
		{"type":"image","image":{
			"type":"external","external":{"url":"https://example.org/plot"},
			"caption":[{"plain_text":"Figure "},{"plain_text":" 2","href":"https://example.org/linked"},{"plain_text":".1"}]
		}},
		{"type":"video","video":{"caption":[{"plain_text":"Demo\nby month"}]}},
		{"type":"audio","audio":{"caption":[{"plain_text":"Interview"}]}},
		{"type":"file","file":{
			"type":"file","name":"results.csv","file":{"url":"https://example.org/temporary","expiry_time":"2026-01-01T00:00:00Z"},
			"caption":[{"plain_text":"Source data"}]
		}},
		{"type":"pdf","pdf":{"caption":[{"plain_text":"Report"}]}},
		{"type":"image","image":{"type":"external","external":{"url":"https://example.org/silent"},"caption":[]}}
	]}`))
	want := "Figure  2.1\nDemo\nby month\nInterview\nSource data\nReport\n"
	if page.Markdown != want {
		t.Fatalf("page Markdown = %q, want %q", page.Markdown, want)
	}
}

func TestNotionLinkCaptionsStayInPageOrder(t *testing.T) {
	page := importNotionPage(t, json.RawMessage(`{"results":[
		{"type":"bookmark","bookmark":{"url":"https://example.org/start","caption":[{"plain_text":"Reading list"}]}},
		{"type":"embed","embed":{"url":"https://example.org/silent"}},
		{"type":"paragraph","paragraph":{"rich_text":[{"plain_text":"Examples"}]}},
		{"type":"embed","embed":{"url":"https://example.org/plot","caption":[{"plain_text":"Sample "},{"plain_text":"data"}]}},
		{"type":"bookmark","bookmark":{"url":"https://example.org/end","caption":[]}}
	]}`))
	if want := "Reading list\nExamples\nSample data\n"; page.Markdown != want {
		t.Fatalf("page Markdown = %q, want %q", page.Markdown, want)
	}
}

func TestNotionCaptionCountsTowardDocumentLimit(t *testing.T) {
	page := importNotionPage(t, json.RawMessage(`{"results":[
		{"type":"image","image":{"caption":[{"plain_text":"Café sales"}]}}
	]}`))
	identity := NotionIdentity{BotID: "bot", WorkspaceName: "Lab"}
	snapshots := []NotionSnapshot{page}
	limits := DefaultAppImportLimits()
	docs, err := RenderNotionDocumentsWithLimits(identity, snapshots, limits)
	if err != nil || len(docs) != 1 || !strings.HasSuffix(string(docs[0].Markdown), "\n\nCafé sales\n") {
		t.Fatalf("documents = %+v, err = %v", docs, err)
	}
	limits.MaxDocumentBytes = len(docs[0].Markdown) - 1
	if _, err := RenderNotionDocumentsWithLimits(identity, snapshots, limits); !errors.Is(err, ErrAppImportTooLarge) {
		t.Fatalf("render with one byte too little: got %v, want ErrAppImportTooLarge", err)
	}
}
