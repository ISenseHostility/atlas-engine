import { describe, expect, it } from 'vitest';
import type { Peoples, Race } from './api/client';
import { manyRaces, mixOf, mixText, raceFact, raceLine, raceOf, racesText, raceTitle, withRace } from './races';

const human: Race = { key: 'human', name: 'human', plural: 'humans', adjective: 'human', years: 70, stature: 'of middling height', homes: 'towns and farms', known: 'the most numerous of the peoples' };
const dwarf: Race = { key: 'dwarf', name: 'dwarf', plural: 'dwarves', adjective: 'dwarven', years: 250, stature: 'short and broad', homes: 'holds cut into the rock', known: 'miners and smiths' };
const elf: Race = { key: 'elf', name: 'elf', plural: 'elves', adjective: 'elven', years: 700, stature: 'tall and slight', homes: 'halls in old woods', known: 'singers and archers' };
const world: Peoples = {
  races: [human, elf, dwarf],
  peoples: [
    { culture: 1, name: 'Kelmari', race: 'human' },
    { culture: 2, name: 'Veshari', race: 'dwarf' },
    { culture: 3, name: 'Osoadar', race: 'dwarf' },
    { culture: 4, name: 'Ilune', race: 'elf' },
  ],
};
const humansOnly: Peoples = { races: [human], peoples: [{ culture: 1, name: 'Kelmari', race: 'human' }] };

describe('the races of the peoples', () => {
  it('are told of a culture where the world has more than humans', () => {
    expect(manyRaces(world)).toBe(true);
    expect(raceOf(world, 2)).toBe(dwarf);
    expect(raceOf(world, 1)).toBe(human);
    expect(raceOf(world, 9)).toBeUndefined();
    expect(withRace('Veshari', raceOf(world, 2))).toBe('Veshari (dwarves)');
  });
  it('are left unsaid in a world of humans, and before the server has answered', () => {
    expect(manyRaces(humansOnly)).toBe(false);
    expect(raceOf(humansOnly, 1)).toBeUndefined();
    expect(raceOf(null, 1)).toBeUndefined();
    expect(withRace('Kelmari', raceOf(humansOnly, 1))).toBe('Kelmari');
    expect(raceFact(humansOnly, 1)).toBeNull();
    expect(raceFact(undefined, 1)).toBeNull();
    expect(racesText(null)).toBe('');
  });
  it('are said in a line and on a card', () => {
    expect(raceTitle(dwarf)).toBe('Dwarves');
    expect(raceLine(dwarf)).toBe('Short and broad · a long life is 250 years · they live in holds cut into the rock · miners and smiths');
    expect(raceFact(world, 4)).toEqual(['Race', 'Elves', raceLine(elf)]);
    expect(racesText(world)).toBe('dwarves (2), humans (1), elves (1)');
  });
});

describe('a country of several peoples', () => {
  const mixed: Peoples = {
    ...world,
    countries: [
      { country: 1, races: [{ race: 'human', pct: 61.6 }, { race: 'dwarf', pct: 30.2 }, { race: 'elf', pct: 4.1 }] },
      { country: 2, races: [{ race: 'dwarf', pct: 96 }, { race: 'human', pct: 4 }] },
    ],
  };

  it('is told with the share of each', () => {
    expect(mixOf(mixed, 1)).toHaveLength(3);
    expect(mixOf(mixed, 7)).toEqual([]);
    expect(mixOf(world, 1)).toEqual([]);
    expect(mixText(mixed, mixOf(mixed, 1))).toBe('Humans 62%, dwarves 30%');
    const fact = raceFact(mixed, 1, 1);
    expect(fact?.[0]).toBe('Races');
    expect(fact?.[1]).toBe('Humans 62%, dwarves 30%');
    expect(fact?.[2]).toContain('Its own people are humans');
  });

  it('is told as one people where the others are few, or not counted', () => {
    expect(raceFact(mixed, 2, 2)).toEqual(['Race', 'Dwarves', raceLine(dwarf)]);
    expect(raceFact(mixed, 2)).toEqual(['Race', 'Dwarves', raceLine(dwarf)]);
    expect(raceFact(world, 2, 1)).toEqual(['Race', 'Dwarves', raceLine(dwarf)]);
  });
});

describe('a race made for its world', () => {
  it('is told with the country it arose in and what that made of it', () => {
    const made: Race = {
      key: 'kin7-1',
      name: 'vasur',
      plural: 'vasur',
      adjective: 'vasuri',
      years: 90,
      stature: 'a head taller than a human and wiry',
      homes: 'stilt towns',
      known: 'boatmen and fishers',
      made: true,
      cradle: 'the marshes',
      senses: 'They taste the air.',
      diet: 'They eat no flesh at all.',
      breeding: 'They spawn in still water.',
      adaptations: ['They have webbed hands and feet.'],
    };
    expect(raceLine(made)).toBe(
      'A head taller than a human and wiry · a long life is 90 years · they live in stilt towns · boatmen and fishers · a people of this world alone, who arose in the marshes. They have webbed hands and feet. They taste the air. They eat no flesh at all. They spawn in still water.',
    );
    expect(raceTitle(made)).toBe('Vasur');
  });
});
