import { describe, expect, it } from 'vitest';
import { addNote, cleanNoteText, noteLabels, noteNear, notesFound, parseNotes, removeNote, serialiseNotes, updateNote, NOTE_LIMIT, NOTE_TEXT_LIMIT } from './notes';

describe('notes', () => {
  it('reads what it writes, in the form the server keeps', () => {
    const notes = addNote(addNote([], { lon: 190.12345, lat: -95, title: "  Dragon's   lair ", text: ' Do not go.\r\n\r\n\r\n\r\nReally. ', icon: 'skull' }), { lon: 1, lat: 2, title: '', text: 'only words', icon: 'rocket' });
    expect(notes).toEqual([
      { lon: -169.877, lat: -90, title: "Dragon's lair", text: 'Do not go.\n\nReally.', icon: 'skull' },
      { lon: 1, lat: 2, title: 'Note', text: 'only words' },
    ]);
    const text = serialiseNotes(notes);
    expect(text).toBe('[{"lon":-169.877,"lat":-90,"title":"Dragon\'s lair","text":"Do not go.\\n\\nReally.","icon":"skull"},{"lon":1,"lat":2,"title":"Note","text":"only words"}]');
    expect(parseNotes(text)).toEqual(notes);
    expect(serialiseNotes([])).toBe('');
  });
  it('takes text that is no list of notes as none', () => {
    for (const bad of ['', '  ', '{', 'null', '{"lon":1}', '"notes"', '[]', '[1,2,null]', undefined, 7]) expect(parseNotes(bad)).toEqual([]);
    expect(parseNotes('[{"lon":"x","lat":1,"title":"a"},{"lon":3,"lat":4,"title":"b"},{"lon":3,"lat":4}]')).toEqual([{ lon: 3, lat: 4, title: 'b' }]);
  });
  it('keeps to its limits', () => {
    expect(cleanNoteText('x'.repeat(600))).toHaveLength(NOTE_TEXT_LIMIT);
    let notes = parseNotes(JSON.stringify(Array.from({ length: NOTE_LIMIT + 5 }, (_, i) => ({ lon: i, lat: 0, title: `n${i}` }))));
    expect(notes).toHaveLength(NOTE_LIMIT);
    notes = addNote(notes, { lon: 0, lat: 0, title: 'one too many' });
    expect(notes).toHaveLength(NOTE_LIMIT);
    expect(addNote([], { lon: 0, lat: 0, title: '  ', text: ' ' })).toEqual([]);
  });
  it('rewrites and removes a note in place', () => {
    const notes = parseNotes('[{"lon":1,"lat":2,"title":"a"},{"lon":3,"lat":4,"title":"b","icon":"star"}]');
    expect(updateNote(notes, 1, { title: 'B!', text: 'now with words', icon: 'pin' })).toEqual([notes[0], { lon: 3, lat: 4, title: 'B!', text: 'now with words' }]);
    expect(updateNote(notes, 1, { title: '', text: '' })).toBe(notes);
    expect(updateNote(notes, 7, { title: 'x' })).toBe(notes);
    expect(removeNote(notes, 0)).toEqual([notes[1]]);
    expect(notes).toHaveLength(2);
  });
  it('finds the note under the pointer, across the antimeridian too', () => {
    const notes = parseNotes('[{"lon":179.9,"lat":10,"title":"east"},{"lon":20,"lat":10,"title":"mid"}]');
    expect(noteNear(notes, -179.9, 10, 1)).toBe(0);
    expect(noteNear(notes, 20.3, 10.2, 1)).toBe(1);
    expect(noteNear(notes, 40, 10, 1)).toBe(-1);
  });
  it('names the notes on the map and in the search', () => {
    const notes = parseNotes('[{"lon":1,"lat":2,"title":"Lair","text":"Do not go.\\nReally.","icon":"skull"},{"lon":3,"lat":4,"title":"Camp"}]');
    expect(noteLabels(notes).map((l) => l.text)).toEqual(['\u2620\uFE0E Lair', '◉ Camp']);
    expect(notesFound(notes).map((f) => [f.name, f.detail])).toEqual([
      ['Lair', 'Your note · Do not go.'],
      ['Camp', 'Your note'],
    ]);
  });
});
