package reports

import "testing"

func TestMarkdownFieldsKeepTablesAndBlockImages(t *testing.T) {
	value := "Risco | validação\r\n![link](https://example.test)"
	want := "Risco \\| validação !\\[link\\](https://example.test)"
	for _, input := range []any{value, &value} {
		if got := markdownText(input); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
