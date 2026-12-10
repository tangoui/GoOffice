package docview

import (
	"context"
	"slices"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/speech"
	"onepage-office/internal/ui/layout"
)

func TestReadAloudHighlightsSentence(t *testing.T) {
	d := docx.New()
	d.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "你好。Second sentence! 末尾"}}})
	e := New(d, fixedWidth{}, layout.Options{})
	got := e.SpeechSentences()
	if len(got) != 3 || got[1].Range.Anchor.Offset != 3 || got[1].Range.Focus.Offset != 19 {
		t.Fatalf("sentence ranges = %+v", got)
	}
	var spoken, highlights []string
	requests := make([]speech.Sentence, len(got))
	for i, sentence := range got {
		requests[i] = speech.Sentence{Text: sentence.Text}
	}
	err := speech.Read(context.Background(), requests, func(_ context.Context, text string, _ func() speech.Controls) error {
		spoken = append(spoken, text)
		return nil
	}, func() speech.Controls { return speech.Controls{Rate: 1} }, func(i int) {
		highlights = append(highlights, got[i].Text)
	})
	if err != nil || !slices.Equal(highlights, spoken) || !slices.Equal(spoken, []string{"你好。", "Second sentence!", "末尾"}) {
		t.Fatalf("spoken = %v; highlighted = %v; error = %v", spoken, highlights, err)
	}
}
