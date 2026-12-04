package pipeline

import (
	"strings"
	"testing"
)

func TestNotesAreKeptClean(t *testing.T) {
	text := `[{"lon":190.12345,"lat":-95,"title":"  Dragon's   lair ","text":" Do not go.\r\n\r\n\r\n\r\nReally. ","icon":"skull"},
		{"lon":"x","lat":1,"title":"no place"},
		{"lon":1,"lat":2,"title":"","text":""},
		{"lon":1,"lat":2,"text":"only words","icon":"rocket"},
		7, null]`
	got := ParseNotes(text)
	if len(got) != 2 {
		t.Fatalf("read %d notes: %+v", len(got), got)
	}
	want := Note{Lon: -169.877, Lat: -90, Title: "Dragon's lair", Text: "Do not go.\n\nReally.", Icon: "skull"}
	if got[0] != want {
		t.Fatalf("got %+v, want %+v", got[0], want)
	}
	if got[1].Title != "Note" || got[1].Text != "only words" || got[1].Icon != "" {
		t.Fatalf("a note without a title: %+v", got[1])
	}
	canon := CanonicalNotes(text)
	if canon != `[{"lon":-169.877,"lat":-90,"title":"Dragon's lair","text":"Do not go.\n\nReally.","icon":"skull"},{"lon":1,"lat":2,"title":"Note","text":"only words"}]` {
		t.Fatalf("canonical form: %s", canon)
	}
	if CanonicalNotes(canon) != canon {
		t.Fatal("the canonical form is not stable")
	}
	for _, bad := range []string{"", "  ", "{", "null", `{"lon":1}`, `"notes"`, "[]", "[1,2]"} {
		if CanonicalNotes(bad) != "" {
			t.Fatalf("%q gave notes: %s", bad, CanonicalNotes(bad))
		}
	}
}

func TestNotesHaveLimits(t *testing.T) {
	var parts []string
	for i := 0; i < MaxNotes+20; i++ {
		parts = append(parts, `{"lon":1,"lat":2,"title":"`+strings.Repeat("é", 60)+`","text":"`+strings.Repeat("x", 600)+`"}`)
	}
	got := ParseNotes("[" + strings.Join(parts, ",") + "]")
	if len(got) != MaxNotes || len([]rune(got[0].Title)) != MaxEditNameRunes || len(got[0].Text) != MaxNoteTextRunes {
		t.Fatalf("%d notes, title of %d, text of %d", len(got), len([]rune(got[0].Title)), len(got[0].Text))
	}
	if text := NotesText(got); len(text) > MaxNotesText || ParseNotes(text)[0] != got[0] {
		t.Fatalf("the text is %d bytes", len(text))
	}
}

func TestNotesDrawNothingAgain(t *testing.T) {
	p := Defaults()
	p.Notes = `[{"lon":1.00049,"lat":2,"title":" A   pin "}]`
	n := Normalize(p)
	if n.Notes != `[{"lon":1,"lat":2,"title":"A pin"}]` {
		t.Fatalf("normalised notes: %s", n.Notes)
	}
	for _, s := range Schema() {
		if s.Key == "notes" && (s.Stage != "notes" || s.Kind != "text" || !s.Hidden) {
			t.Fatalf("the notes setting: %+v", s)
		}
	}
}
