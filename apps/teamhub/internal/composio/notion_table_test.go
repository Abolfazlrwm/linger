package composio

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func notionTableRow(cells ...string) string {
	encoded := make([]string, 0, len(cells))
	for _, cell := range cells {
		text, _ := json.Marshal(cell)
		encoded = append(encoded, fmt.Sprintf(`[{"plain_text":%s}]`, text))
	}
	return fmt.Sprintf(`{"object":"block","id":"r","type":"table_row","table_row":{"cells":[%s]}}`, strings.Join(encoded, ","))
}

func notionTableServer(t *testing.T, pages map[string][]string) (*Client, map[string]int) {
	t.Helper()
	requests := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		var proxy proxyRequest
		if err := json.NewDecoder(request.Body).Decode(&proxy); err != nil {
			t.Error(err)
			return
		}
		answers := pages[proxy.Endpoint]
		index := requests[proxy.Endpoint]
		requests[proxy.Endpoint]++
		if index >= len(answers) {
			t.Errorf("unexpected request %d to %s", index+1, proxy.Endpoint)
			return
		}
		_ = json.NewEncoder(response).Encode(proxyResponse{Status: http.StatusOK, Data: json.RawMessage(answers[index])})
	}))
	t.Cleanup(server.Close)
	client, err := newTestClient(Config{BaseURL: server.URL, APIKey: "key", HTTPClient: server.Client(), RetryLimit: -1})
	if err != nil {
		t.Fatal(err)
	}
	return client, requests
}

func TestNotionPageImportsTablesAsMarkdown(t *testing.T) {
	client, requests := notionTableServer(t, map[string][]string{
		"/v1/blocks/page/children": {`{"results":[
			{"id":"p1","type":"paragraph","paragraph":{"rich_text":[{"plain_text":"Budget:"}]}},
			{"id":"t1","type":"table","has_children":true,"table":{"table_width":3,"has_column_header":true}},
			{"id":"p2","type":"paragraph","paragraph":{"rich_text":[{"plain_text":"After."}]}}
		],"has_more":false}`},
		"/v1/blocks/t1/children": {
			`{"results":[` + notionTableRow("Item", "Owner", "Cost") + `,` + notionTableRow("Laptop", "Ada", "1,200") + `],"has_more":true,"next_cursor":"c1"}`,
			`{"results":[` + notionTableRow("Desk | chair", "Grace\nHopper", "300") + `,` + notionTableRow("Lamp") + `],"has_more":false}`,
		},
	})
	page, err := client.GetNotionPage(t.Context(), "account", NotionResource{ID: "page", Kind: "notion_page"})
	if err != nil {
		t.Fatal(err)
	}
	want := "Budget:\n" +
		"| Item | Owner | Cost |\n" +
		"| --- | --- | --- |\n" +
		"| Laptop | Ada | 1,200 |\n" +
		"| Desk \\| chair | Grace Hopper | 300 |\n" +
		"| Lamp |  |  |\n" +
		"After.\n"
	if page.Markdown != want {
		t.Fatalf("page Markdown = %q, want %q", page.Markdown, want)
	}
	if requests["/v1/blocks/t1/children"] != 2 {
		t.Fatalf("read %d pages of table rows, want 2", requests["/v1/blocks/t1/children"])
	}
}

func TestNotionPageSkipsAnEmptyTable(t *testing.T) {
	client, _ := notionTableServer(t, map[string][]string{
		"/v1/blocks/page/children": {`{"results":[
			{"id":"t1","type":"table","has_children":true,"table":{"table_width":2}},
			{"id":"p1","type":"paragraph","paragraph":{"rich_text":[{"plain_text":"Only text."}]}}
		],"has_more":false}`},
		"/v1/blocks/t1/children": {`{"results":[],"has_more":false}`},
	})
	page, err := client.GetNotionPage(t.Context(), "account", NotionResource{ID: "page", Kind: "notion_page"})
	if err != nil {
		t.Fatal(err)
	}
	if page.Markdown != "Only text.\n" {
		t.Fatalf("page Markdown = %q", page.Markdown)
	}
}

func TestNotionTableCellStaysOnOneLine(t *testing.T) {
	for input, want := range map[string]string{
		"plain":              "plain",
		"a | b":              `a \| b`,
		"C:\\path":           `C:\\path`,
		"line one\nline two": "line one line two",
		"  spaced  ":         "spaced",
	} {
		if got := notionTableCell(input); got != want {
			t.Errorf("notionTableCell(%q) = %q, want %q", input, got, want)
		}
	}
}
