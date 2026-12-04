package pipeline

import (
	"encoding/json"
	"strings"
	"unicode"
)

// Notes are pins the user sticks on the planet, each with a title and a few
// lines of text. They travel as one text setting, "notes": a line of JSON,
// [{"lon":12.5,"lat":-3.25,"title":"Dragon's lair","text":"Do not go.","icon":"skull"}].
// No stage reads them, so writing one draws nothing again; they are saved
// with the recipe, carried in a link, and printed in the gazetteer.

const (
	MaxNotes = 100
	// MaxNoteTextRunes is how long a note's text may be; its title is as
	// long as a name, MaxEditNameRunes.
	MaxNoteTextRunes = 400
	// MaxNotesText is the most the setting may hold, in bytes.
	MaxNotesText = 48 << 10
)

// NoteIcons are the marks a note may have; the first is the plain pin, which
// the text leaves out.
var NoteIcons = []string{"pin", "star", "flag", "skull", "question"}

// Note is one pin. Lon and Lat are degrees, three decimals.
type Note struct {
	Lon   float64 `json:"lon"`
	Lat   float64 `json:"lat"`
	Title string  `json:"title"`
	Text  string  `json:"text,omitempty"`
	Icon  string  `json:"icon,omitempty"`
}

// cleanNoteText is a note's text as it is kept: no control characters but
// the line break, lines trimmed, at most two breaks in a row, and no longer
// than MaxNoteTextRunes.
func cleanNoteText(s string) string {
	var lines []string
	blank := 0
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(strings.Map(func(c rune) rune {
			if unicode.IsControl(c) || c == 0xFEFF {
				return ' '
			}
			return c
		}, line))
		if line == "" {
			if blank++; blank > 1 || len(lines) == 0 {
				continue
			}
		} else {
			blank = 0
		}
		lines = append(lines, line)
	}
	r := []rune(strings.TrimSpace(strings.Join(lines, "\n")))
	if len(r) > MaxNoteTextRunes {
		r = r[:MaxNoteTextRunes]
	}
	return strings.TrimSpace(string(r))
}

// ParseNotes reads the notes setting. What is not a note is left out; text
// that cannot be read gives none.
func ParseNotes(text string) []Note {
	out := []Note{}
	var raw []json.RawMessage
	if strings.TrimSpace(text) == "" || len(text) > 4*MaxNotesText || json.Unmarshal([]byte(text), &raw) != nil {
		return out
	}
	for _, item := range raw {
		if len(out) == MaxNotes {
			break
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(item, &m) != nil || m == nil {
			continue
		}
		lon, okLon := number(m["lon"])
		lat, okLat := number(m["lat"])
		if !okLon || !okLat {
			continue
		}
		var title, body, icon string
		_ = json.Unmarshal(m["title"], &title)
		_ = json.Unmarshal(m["text"], &body)
		_ = json.Unmarshal(m["icon"], &icon)
		n := Note{Title: CleanName(title), Text: cleanNoteText(body)}
		if n.Title == "" {
			if n.Text == "" {
				continue
			}
			n.Title = "Note"
		}
		n.Lon, n.Lat = spot(lon, lat)
		for _, known := range NoteIcons[1:] {
			if icon == known {
				n.Icon = icon
			}
		}
		out = append(out, n)
	}
	return out
}

// NotesText writes notes in the canonical form; none is "". When that comes
// out longer than MaxNotesText the last notes are left out.
func NotesText(notes []Note) string {
	var parts []string
	size := 2
	for _, n := range notes {
		s := `{"lon":` + degrees(n.Lon) + `,"lat":` + degrees(n.Lat) + `,"title":` + jsonText(n.Title)
		if n.Text != "" {
			s += `,"text":` + jsonText(n.Text)
		}
		if n.Icon != "" {
			s += `,"icon":` + jsonText(n.Icon)
		}
		s += "}"
		if size+len(s)+1 > MaxNotesText {
			break
		}
		size += len(s) + 1
		parts = append(parts, s)
	}
	if len(parts) == 0 {
		return ""
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// CanonicalNotes puts the notes setting in its canonical form. Reading it a
// second time changes nothing.
func CanonicalNotes(text string) string { return NotesText(ParseNotes(text)) }
