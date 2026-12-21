package localtools

import (
	"fmt"
	"strings"
	"testing"
)

func TestUIStateLedgerSanitizesURLsAndBoundsMemos(t *testing.T) {
	if got := SanitizeLedgerPageURL("https://user:secret@example.com:8443/app/order?token=abc123#frag"); got != "https://example.com:8443/app/order" {
		t.Fatalf("SanitizeLedgerPageURL leaked credentials or query: %q", got)
	}
	if got := SanitizeLedgerPageURL("javascript:alert(1)"); got != "" {
		t.Fatalf("javascript URL must be rejected, got %q", got)
	}

	var l uiStateLedger
	// Empty ledger emits nothing (keeps ordinary turns clean).
	if block := l.FormatBlock(nil); block != "" {
		t.Fatalf("empty ledger should emit empty string, got %q", block)
	}

	l.RecordPageURL("https://shop.example.com/cart?session=secret")
	l.RecordDesktopWindow(42, 700, "TextEdit")
	if err := l.SetMemo("total", "5192"); err != nil {
		t.Fatalf("SetMemo failed: %v", err)
	}
	if err := l.SetMemo("bad key!", "x"); err == nil {
		t.Fatal("expected invalid memo key error")
	}

	block := l.FormatBlock(&verifiedFileReceipt{Verified: true, Path: "/tmp/out.txt", SizeBytes: 42})
	if !strings.HasPrefix(block, "<ui_state_ledger>\n") || !strings.HasSuffix(block, "\n</ui_state_ledger>") {
		t.Fatalf("malformed ledger block: %q", block)
	}
	if strings.Contains(block, "session=secret") {
		t.Fatalf("ledger leaked query string: %q", block)
	}
	for _, want := range []string{
		"desktop: app=TextEdit pid=42 window_id=700",
		"page: https://shop.example.com/cart",
		"file_receipt: path=/tmp/out.txt verified=true size_bytes=42",
		"memo.total=5192",
	} {
		if !strings.Contains(block, want) {
			t.Fatalf("ledger missing %q in:\n%s", want, block)
		}
	}

	l.Reset()
	if block := l.FormatBlock(nil); block != "" {
		t.Fatalf("Reset did not clear ledger: %q", block)
	}
}

func TestUIStateLedgerCutsMemoValuesBetweenCharacters(t *testing.T) {
	var l uiStateLedger
	if err := l.SetMemo("customer", "x"+strings.Repeat("é", 100)); err != nil {
		t.Fatal(err)
	}
	want := "<ui_state_ledger>\nmemo.customer=x" + strings.Repeat("é", 79) + "\n</ui_state_ledger>"
	if block := l.FormatBlock(nil); block != want {
		t.Fatalf("ledger block = %q, want %q", block, want)
	}
}

func TestUIStateLedgerCutsTheBlockBetweenCharacters(t *testing.T) {
	var l uiStateLedger
	for index := range maxLedgerMemoKeys {
		if err := l.SetMemo(fmt.Sprintf("note%02d", index), strings.Repeat("€", 53)); err != nil {
			t.Fatal(err)
		}
	}
	line := func(index, characters int) string {
		return fmt.Sprintf("memo.note%02d=%s", index, strings.Repeat("€", characters))
	}
	want := strings.Join([]string{"<ui_state_ledger>", line(0, 53), line(1, 53), line(2, 53), line(3, 11), "</ui_state_ledger>"}, "\n")
	block := l.FormatBlock(nil)
	if block != want {
		t.Fatalf("ledger block ends %q, want %q", block[max(0, len(block)-40):], want[len(want)-40:])
	}
	if len(block) > maxLedgerTotalBytes {
		t.Fatalf("ledger block has %d bytes, limit %d", len(block), maxLedgerTotalBytes)
	}
}
