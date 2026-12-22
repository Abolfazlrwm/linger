package composio

import (
	"context"
	"net/http"
	"slices"
	"strings"
)

// notionTableMarkdown reads the rows of a Notion table block and writes them
// as a Markdown table. Notion keeps a table's cells only in its table_row
// children, so the generic block walk would import nothing of it. The first
// row is the header, as in Notion's own Markdown export; rows are read on the
// same page budget as other block children.
func (c *Client) notionTableMarkdown(ctx context.Context, connectedAccountID, tableID string) (string, error) {
	var rows [][]string
	width := 0
	cursor := ""
	for page := 0; page < 5; page++ {
		parameters := []proxyParameter{{Name: "page_size", Value: "50", Type: "query"}}
		if cursor != "" {
			parameters = append(parameters, proxyParameter{Name: "start_cursor", Value: cursor, Type: "query"})
		}
		var wire struct {
			Results []struct {
				Type     string `json:"type"`
				TableRow struct {
					Cells [][]struct {
						PlainText string `json:"plain_text"`
					} `json:"cells"`
				} `json:"table_row"`
			} `json:"results"`
			NextCursor string `json:"next_cursor"`
			HasMore    bool   `json:"has_more"`
		}
		if err := c.notionProxy(ctx, connectedAccountID, "/v1/blocks/"+tableID+"/children", http.MethodGet, parameters, nil, &wire, "read Notion table"); err != nil {
			return "", err
		}
		for _, result := range wire.Results {
			if result.Type != "table_row" {
				continue
			}
			row := make([]string, 0, len(result.TableRow.Cells))
			for _, cell := range result.TableRow.Cells {
				row = append(row, notionTableCell(joinPlainText(cell)))
			}
			rows = append(rows, row)
			width = max(width, len(row))
		}
		if !wire.HasMore || strings.TrimSpace(wire.NextCursor) == "" || wire.NextCursor == cursor {
			break
		}
		cursor = wire.NextCursor
	}
	if len(rows) == 0 || width == 0 {
		return "", nil
	}
	var table strings.Builder
	writeRow := func(cells []string) {
		table.WriteString("|")
		for column := range width {
			cell := ""
			if column < len(cells) {
				cell = cells[column]
			}
			table.WriteString(" " + cell + " |")
		}
		table.WriteString("\n")
	}
	writeRow(rows[0])
	writeRow(slices.Repeat([]string{"---"}, width))
	for _, row := range rows[1:] {
		writeRow(row)
	}
	return table.String(), nil
}

// notionTableCell keeps a cell on one Markdown table line: a pipe would end
// the cell and a line break would end the row.
func notionTableCell(text string) string {
	text = strings.ReplaceAll(text, "\\", "\\\\")
	text = strings.ReplaceAll(text, "|", "\\|")
	return strings.Join(strings.Fields(text), " ")
}
