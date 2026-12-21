package composio

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// notionFixture answers each proxied Notion endpoint from pages, in order,
// and counts the requests.
func notionFixture(t *testing.T, pages map[string][]string) (*Client, map[string]int) {
	t.Helper()
	requests := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request proxyRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		answers := pages[request.Endpoint]
		index := requests[request.Endpoint]
		requests[request.Endpoint]++
		if index >= len(answers) {
			t.Errorf("unexpected request %d to %s", index+1, request.Endpoint)
			return
		}
		_ = json.NewEncoder(w).Encode(proxyResponse{Status: http.StatusOK, Data: json.RawMessage(answers[index])})
	}))
	t.Cleanup(server.Close)
	client, err := newTestClient(Config{BaseURL: server.URL, APIKey: "key", HTTPClient: server.Client(), RetryLimit: -1})
	if err != nil {
		t.Fatal(err)
	}
	return client, requests
}

func notionRows(first, count int, next string) string {
	rows := make([]string, 0, count)
	for index := range count {
		rows = append(rows, fmt.Sprintf(`{"id":"row-%d","properties":{"Name":{"type":"title","title":[{"plain_text":"Row %d"}]}}}`, first+index, first+index))
	}
	return fmt.Sprintf(`{"results":[%s],"has_more":%t,"next_cursor":%q}`, strings.Join(rows, ","), next != "", next)
}

func notionParagraphs(first, count int, next string) string {
	blocks := make([]string, 0, count)
	for index := range count {
		blocks = append(blocks, fmt.Sprintf(`{"id":"p-%d","type":"paragraph","paragraph":{"rich_text":[{"plain_text":"Line %d"}]}}`, first+index, first+index))
	}
	return fmt.Sprintf(`{"results":[%s],"has_more":%t,"next_cursor":%q}`, strings.Join(blocks, ","), next != "", next)
}

func TestNotionDatabaseSaysWhenRowsWereLeftOut(t *testing.T) {
	const query = "/v1/databases/db/query"
	resource := NotionResource{ID: "db", Kind: "notion_database"}
	const note = "[Import limit reached: only the first 100 rows of this database were imported.]\n"

	client, requests := notionFixture(t, map[string][]string{query: {notionRows(1, 50, "c1"), notionRows(51, 50, "c2")}})
	long, err := client.GetNotionDatabase(t.Context(), "account", resource)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(long.Markdown, "\n"); len(lines) != 102 || lines[99] != "- Name: Row 100" || !strings.HasSuffix(long.Markdown, "- Name: Row 100\n"+note) {
		t.Fatalf("database with more rows ends %q", long.Markdown[max(0, len(long.Markdown)-140):])
	}
	if requests[query] != 2 {
		t.Fatalf("requested %d pages, want 2", requests[query])
	}

	for name, pages := range map[string][]string{
		"exactly at the limit": {notionRows(1, 50, "c1"), notionRows(51, 50, "")},
		"short":                {notionRows(1, 3, "")},
	} {
		client, _ := notionFixture(t, map[string][]string{query: pages})
		whole, err := client.GetNotionDatabase(t.Context(), "account", resource)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(whole.Markdown, "Import limit") {
			t.Errorf("%s: complete database carries a limit note: %q", name, whole.Markdown[max(0, len(whole.Markdown)-120):])
		}
	}
}

func TestNotionPageSaysWhenContentWasLeftOut(t *testing.T) {
	const children = "/v1/blocks/page/children"
	resource := NotionResource{ID: "page", Kind: "notion_page"}
	const note = "[Import limit reached: the rest of this section was not imported.]\n"

	client, requests := notionFixture(t, map[string][]string{children: {
		notionParagraphs(1, 50, "c1"), notionParagraphs(51, 50, "c2"), notionParagraphs(101, 50, "c3"),
		notionParagraphs(151, 50, "c4"), notionParagraphs(201, 50, "c5"),
	}})
	long, err := client.GetNotionPage(t.Context(), "account", resource)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(long.Markdown, "Line 250\n"+note) || strings.Count(long.Markdown, "\n") != 251 {
		t.Fatalf("long page ends %q", long.Markdown[max(0, len(long.Markdown)-120):])
	}
	if requests[children] != 5 {
		t.Fatalf("requested %d pages, want 5", requests[children])
	}

	for name, complete := range map[string]struct {
		pages []string
		last  string
	}{
		"exactly at the limit": {pages: []string{
			notionParagraphs(1, 50, "c1"), notionParagraphs(51, 50, "c2"), notionParagraphs(101, 50, "c3"),
			notionParagraphs(151, 50, "c4"), notionParagraphs(201, 50, ""),
		}, last: "Line 250\n"},
		"short": {pages: []string{notionParagraphs(1, 50, "c1"), notionParagraphs(51, 2, "")}, last: "Line 52\n"},
	} {
		client, _ := notionFixture(t, map[string][]string{children: complete.pages})
		whole, err := client.GetNotionPage(t.Context(), "account", resource)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(whole.Markdown, "Import limit") || !strings.HasSuffix(whole.Markdown, complete.last) {
			t.Errorf("%s: complete page ends %q", name, whole.Markdown[max(0, len(whole.Markdown)-120):])
		}
	}
}

func TestNotionPageSaysWhenNestingWasLeftOut(t *testing.T) {
	level := func(id, text string) string {
		return fmt.Sprintf(`{"results":[{"id":%q,"type":"toggle","has_children":true,"toggle":{"rich_text":[{"plain_text":%q}]}}]}`, id, text)
	}
	client, requests := notionFixture(t, map[string][]string{
		"/v1/blocks/page/children": {level("a", "Level 1")},
		"/v1/blocks/a/children":    {level("b", "Level 2")},
		"/v1/blocks/b/children":    {level("c", "Level 3")},
		"/v1/blocks/c/children":    {level("d", "Level 4")},
	})
	page, err := client.GetNotionPage(t.Context(), "account", NotionResource{ID: "page", Kind: "notion_page"})
	if err != nil {
		t.Fatal(err)
	}
	want := "Level 1\nLevel 2\nLevel 3\nLevel 4\n[Import limit reached: deeper nested content was not imported.]\n"
	if page.Markdown != want {
		t.Fatalf("page Markdown = %q, want %q", page.Markdown, want)
	}
	if requests["/v1/blocks/d/children"] != 0 {
		t.Fatal("read past the nesting limit")
	}
}
