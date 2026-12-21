package composio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNotionPageKeepsNestedListItemsUnderTheirParent(t *testing.T) {
	children := map[string]string{
		"page": `{"results":[
			{"id":"plan","type":"bulleted_list_item","has_children":true,"bulleted_list_item":{"rich_text":[{"plain_text":"Launch plan"}]}},
			{"id":"steps","type":"numbered_list_item","has_children":true,"numbered_list_item":{"rich_text":[{"plain_text":"Ship"}]}},
			{"id":"review","type":"to_do","has_children":true,"to_do":{"checked":true,"rich_text":[{"plain_text":"Review"}]}},
			{"id":"faq","type":"toggle","has_children":true,"toggle":{"rich_text":[{"plain_text":"FAQ"}]}},
			{"id":"end","type":"paragraph","paragraph":{"rich_text":[{"plain_text":"Done"}]}}
		]}`,
		"plan": `{"results":[
			{"id":"beta","type":"bulleted_list_item","has_children":true,"bulleted_list_item":{"rich_text":[{"plain_text":"Beta"}]}},
			{"id":"ga","type":"bulleted_list_item","bulleted_list_item":{"rich_text":[{"plain_text":"GA"}]}}
		]}`,
		"beta": `{"results":[{"id":"note","type":"paragraph","paragraph":{"rich_text":[{"plain_text":"Invite 20 teams"}]}}]}`,
		"steps": `{"results":[
			{"id":"cmd","type":"code","code":{"rich_text":[{"plain_text":"make release\n\nmake publish"}]}},
			{"id":"tag","type":"bulleted_list_item","bulleted_list_item":{"rich_text":[{"plain_text":"Tag the build"}]}}
		]}`,
		"review": `{"results":[{"id":"legal","type":"to_do","to_do":{"checked":false,"rich_text":[{"plain_text":"Legal"}]}}]}`,
		"faq":    `{"results":[{"id":"answer","type":"bulleted_list_item","bulleted_list_item":{"rich_text":[{"plain_text":"Yes"}]}}]}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request proxyRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		id := strings.TrimSuffix(strings.TrimPrefix(request.Endpoint, "/v1/blocks/"), "/children")
		blocks, ok := children[id]
		if !ok {
			t.Errorf("unexpected endpoint %s", request.Endpoint)
			return
		}
		_ = json.NewEncoder(w).Encode(proxyResponse{Status: http.StatusOK, Data: json.RawMessage(blocks)})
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
	want := strings.Join([]string{
		"- Launch plan",
		"  - Beta",
		"    Invite 20 teams",
		"  - GA",
		"1. Ship",
		"   ```",
		"   make release",
		"",
		"   make publish",
		"   ```",
		"   - Tag the build",
		"- [x] Review",
		"  - [ ] Legal",
		"FAQ",
		"- Yes",
		"Done",
		"",
	}, "\n")
	if page.Markdown != want {
		t.Fatalf("page Markdown =\n%s\nwant\n%s", page.Markdown, want)
	}
}
