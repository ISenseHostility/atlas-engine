import { describe, expect, it } from 'vitest';
import { addCapital, addTown, capitalEdit, cleanName, describeEdits, isEmpty, moveCapital, NAME_LIMIT, noEdits, parseEdits, removeCapital, removeTown, rename, serialiseEdits, type Edits } from './edits';

describe('the edits setting', () => {
  it('is the empty text when there are no edits', () => {
    expect(serialiseEdits(noEdits())).toBe('');
    expect(isEmpty(parseEdits(''))).toBe(true);
    expect(isEmpty(parseEdits('  '))).toBe(true);
  });

  it('writes names by key in order, then the capitals as they were made', () => {
    const edits: Edits = {
      names: { 't9': 'Minas Tirith', 'c12': 'Gondor' },
      capitals: [{ lon: 12.5, lat: -3.25, from: [10.1, -2] }, { lon: -170, lat: 60 }],
      towns: [],
    };
    expect(serialiseEdits(edits)).toBe('{"names":{"c12":"Gondor","t9":"Minas Tirith"},"capitals":[{"lon":12.5,"lat":-3.25,"from":[10.1,-2]},{"lon":-170,"lat":60}]}');
    expect(serialiseEdits({ names: { c1: 'Rohan' }, capitals: [], towns: [] })).toBe('{"names":{"c1":"Rohan"}}');
    expect(serialiseEdits({ names: {}, capitals: [{ lon: 1, lat: 2 }], towns: [] })).toBe('{"capitals":[{"lon":1,"lat":2}]}');
  });

  it('reads back what it wrote', () => {
    const edits: Edits = { names: { c12: 'Gondor', 'p-river-88': 'Anduin' }, capitals: [{ lon: 12.5, lat: -3.25, from: [10.1, -2] }, { lon: -170, lat: 60 }], towns: [{ lon: 3, lat: 4.5 }] };
    expect(parseEdits(serialiseEdits(edits))).toEqual(edits);
    expect(serialiseEdits(parseEdits(serialiseEdits(edits)))).toBe(serialiseEdits(edits));
  });

  it('takes text that cannot be read as no edits', () => {
    for (const text of ['{', 'null', '[]', '"names"', '42', 'not json at all', '{"names":', undefined, 7, null]) {
      expect(parseEdits(text)).toEqual(noEdits());
    }
  });

  it('keeps the parts it can read and leaves the rest out', () => {
    const text = JSON.stringify({
      names: { c1: '  Rohan  ', c2: 7, c3: '', '': 'Nobody', c4: 'x'.repeat(60) },
      capitals: [{ lon: 10.12345, lat: 20.98765 }, { lon: 'east', lat: 1 }, null, { lon: 5, lat: 6, from: [1] }, { lon: 190, lat: 95, from: [7.00049, -8] }],
      other: true,
    });
    expect(parseEdits(text)).toEqual({
      names: { c1: 'Rohan', c4: 'x'.repeat(NAME_LIMIT) },
      capitals: [
        { lon: 10.123, lat: 20.988 },
        { lon: 5, lat: 6 },
        { lon: -170, lat: 90, from: [7, -8] },
      ],
      towns: [],
    });
    expect(parseEdits('{"names":[1,2],"capitals":{"lon":1}}')).toEqual(noEdits());
  });
});

describe('renaming', () => {
  it('trims a name and cuts it at 40 characters', () => {
    expect(cleanName('  Minas   Tirith ')).toBe('Minas Tirith');
    expect(cleanName('é'.repeat(50))).toBe('é'.repeat(40));
    expect(cleanName(`${'a'.repeat(39)} b`)).toBe('a'.repeat(39));
    expect(cleanName('   ')).toBe('');
  });

  it('adds a name, replaces it, and takes it away again with an empty one', () => {
    let edits = rename(noEdits(), 'c12', ' Gondor ');
    expect(edits.names).toEqual({ c12: 'Gondor' });
    edits = rename(edits, 't9', 'Osgiliath');
    edits = rename(edits, 'c12', 'Arnor');
    expect(edits.names).toEqual({ c12: 'Arnor', t9: 'Osgiliath' });
    edits = rename(edits, 'c12', '  ');
    expect(edits.names).toEqual({ t9: 'Osgiliath' });
    expect(serialiseEdits(rename(edits, 't9', ''))).toBe('');
  });

  it('leaves the edits it was given as they were', () => {
    const edits = rename(noEdits(), 'c12', 'Gondor');
    rename(edits, 'c12', 'Arnor');
    addCapital(edits, 1, 2);
    expect(edits).toEqual({ names: { c12: 'Gondor' }, capitals: [], towns: [] });
  });
});

describe('capitals put by hand', () => {
  it('adds a capital at three decimals', () => {
    const edits = addCapital(noEdits(), 12.49996, -3.25049);
    expect(edits.capitals).toEqual([{ lon: 12.5, lat: -3.25 }]);
    expect(serialiseEdits(addCapital(noEdits(), -0.0001, 0))).toBe('{"capitals":[{"lon":0,"lat":0}]}');
  });

  it('moves a generated capital from where the manifest has it', () => {
    const edits = moveCapital(noEdits(), { lon: 10.1, lat: -2 }, 12.5, -3.25);
    expect(edits.capitals).toEqual([{ lon: 12.5, lat: -3.25, from: [10.1, -2] }]);
  });

  it('keeps one edit per capital: a second move keeps the place it first came from', () => {
    let edits = moveCapital(noEdits(), { lon: 10.1, lat: -2 }, 12.5, -3.25);
    // After the run the capital stands on the land nearest where it was put.
    edits = moveCapital(edits, { lon: 12.7, lat: -3.1, pinned: true }, 30, 5);
    expect(edits.capitals).toEqual([{ lon: 30, lat: 5, from: [10.1, -2] }]);
    // Before the run, or when the server left the move out, it still stands where it was.
    edits = moveCapital(edits, { lon: 10.1, lat: -2 }, 31, 6);
    expect(edits.capitals).toEqual([{ lon: 31, lat: 6, from: [10.1, -2] }]);
  });

  it('puts a hand-made capital somewhere else without giving it a place to come from', () => {
    let edits = addCapital(noEdits(), 50, 50);
    edits = moveCapital(edits, { lon: 50.4, lat: 49.8, pinned: true }, 60, 40);
    expect(edits.capitals).toEqual([{ lon: 60, lat: 40 }]);
  });

  it('does not take another capital’s edit for its own', () => {
    const edits = addCapital(noEdits(), 50, 50);
    // A generated capital three degrees from a pin is not that pin.
    expect(capitalEdit(edits, { lon: 53, lat: 50 })).toBe(-1);
    expect(capitalEdit(edits, { lon: 53, lat: 50, pinned: true })).toBe(0);
    expect(capitalEdit(edits, { lon: 80, lat: 50, pinned: true })).toBe(-1);
    expect(moveCapital(edits, { lon: 53, lat: 50 }, 0, 0).capitals).toEqual([
      { lon: 50, lat: 50 },
      { lon: 0, lat: 0, from: [53, 50] },
    ]);
  });

  it('finds a capital across the antimeridian', () => {
    const edits = addCapital(noEdits(), 179.9, 10);
    expect(capitalEdit(edits, { lon: -179.9, lat: 10, pinned: true })).toBe(0);
  });

  it('takes one away by its place in the list', () => {
    const edits = addCapital(addCapital(noEdits(), 1, 1), 2, 2);
    expect(removeCapital(edits, 0).capitals).toEqual([{ lon: 2, lat: 2 }]);
    expect(removeCapital(edits, 5).capitals).toHaveLength(2);
  });
});

describe('the list of edits in words', () => {
  const things = new Map([
    ['c12', { kind: 'Country', name: 'Monora' }],
    ['t9', { kind: 'Capital of Monora', name: 'Vel Tarin' }],
  ]);
  const capitals = [
    { name: 'Monora', lon: 10.1, lat: -2 },
    { name: 'Tarsis', lon: 100, lat: 45 },
  ];

  it('says what was renamed to what', () => {
    const edits = rename(noEdits(), 'c12', 'Gondor');
    // Before the run the table still has the generated name.
    expect(describeEdits(edits, { things }).map((l) => l.text)).toEqual(['Monora → Gondor']);
    // After it the table has the new one: the old name is known only if it was renamed here.
    const after = new Map([['c12', { kind: 'Country', name: 'Gondor' }]]);
    expect(describeEdits(edits, { things: after, before: { c12: 'Monora' } })[0].text).toBe('Monora → Gondor');
    expect(describeEdits(edits, { things: after })[0].text).toBe('Country renamed to Gondor');
    // A key from another world names nothing here.
    expect(describeEdits(edits)[0].text).toBe('Gondor · not on this world');
  });

  it('says where a capital was put and whose was moved', () => {
    let edits = addCapital(noEdits(), 12.5, -3.25);
    edits = moveCapital(edits, capitals[0], 20, 5);
    const pending = describeEdits(edits, { capitals }).map((l) => l.text);
    expect(pending).toEqual(['New capital at 3.3° S · 12.5° E', 'Capital of Monora moved']);
    // After the run the capital stands near where it was put, and the server marks it.
    const moved = [{ name: 'Monora', lon: 20.3, lat: 5.2, pinned: true }, capitals[1]];
    expect(describeEdits(edits, { capitals: moved })[1].text).toBe('Capital of Monora moved');
    // With no table to look in, the place has to do.
    expect(describeEdits(edits)[1].text).toBe('Capital moved to 5.0° N · 20.0° E');
  });

  it('lists the renames by key, then the capitals, each with what undoing it leaves', () => {
    let edits = rename(rename(noEdits(), 't9', 'Minas Tirith'), 'c12', 'Gondor');
    edits = addCapital(edits, 1, 2);
    const lines = describeEdits(edits, { things });
    expect(lines.map((l) => l.text)).toEqual(['Monora → Gondor', 'Vel Tarin → Minas Tirith', 'New capital at 2.0° N · 1.0° E']);
    expect(lines[0].without).toEqual({ names: { t9: 'Minas Tirith' }, capitals: [{ lon: 1, lat: 2 }], towns: [] });
    expect(lines[2].without).toEqual({ names: { c12: 'Gondor', t9: 'Minas Tirith' }, capitals: [], towns: [] });
    expect(serialiseEdits(lines[1].without)).toBe('{"names":{"c12":"Gondor"},"capitals":[{"lon":1,"lat":2}]}');
    expect(describeEdits(noEdits())).toEqual([]);
  });

  it('adds towns by hand: after the capitals, the same spot once, each with its undo', () => {
    let edits = addTown(addCapital(noEdits(), 1, 2), 30.12345, -200);
    edits = addTown(edits, 30.12345, -90);
    expect(edits.towns).toEqual([{ lon: 30.123, lat: -90 }]);
    edits = addTown(edits, -181, 10);
    expect(serialiseEdits(edits)).toBe('{"capitals":[{"lon":1,"lat":2}],"towns":[{"lon":30.123,"lat":-90},{"lon":179,"lat":10}]}');
    expect(parseEdits(serialiseEdits(edits))).toEqual(edits);
    // An older link has no towns; one alone is still an edit.
    expect(parseEdits('{"names":{"c1":"Rohan"}}').towns).toEqual([]);
    expect(isEmpty(addTown(noEdits(), 1, 1))).toBe(false);
    expect(parseEdits('{"towns":[{"lon":"x","lat":1},7,{"lon":2,"lat":3}]}').towns).toEqual([{ lon: 2, lat: 3 }]);
    const lines = describeEdits(edits, { placed: [{ lon: 179.4, lat: 10.2, name: 'Nonost' }] });
    expect(lines.map((l) => l.text)).toEqual(['New capital at 2.0° N · 1.0° E', 'New town at 90.0° S · 30.1° E', 'New town: Nonost']);
    expect(lines[2].undo).toBe('Take this town away');
    expect(lines[2].without.towns).toEqual([{ lon: 30.123, lat: -90 }]);
    expect(removeTown(edits, 0).towns).toEqual([{ lon: 179, lat: 10 }]);
    // Renaming and moving a capital leave the towns alone.
    expect(rename(edits, 'c1', 'Rohan').towns).toEqual(edits.towns);
    expect(removeCapital(edits, 0).towns).toEqual(edits.towns);
  });
});
