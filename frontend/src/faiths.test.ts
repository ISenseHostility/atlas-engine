import { describe, expect, it } from 'vitest';
import type { FaithRow, FaithsData } from './api/client';
import { countryFaithText, faithColor, faithLayer, faithLegend, faithStep, withFaithEvents } from './faiths';

const row = (id: number, parent: number, root: number, step: number, provinces = 3): FaithRow => ({
  id,
  name: `Faith ${id}`,
  parent,
  root,
  step,
  yearsAgo: (2 - step) * 500,
  hearth: 0,
  lon: 0,
  lat: 0,
  provinces,
  people: provinces * 1000,
});

const data: FaithsData = {
  faiths: [row(1, 0, 1, 0), row(2, 0, 2, 0, 0), row(3, 1, 1, 1)],
  steps: [
    { yearsAgo: 1000, events: [{ kind: 'faith', text: 'Faith 1 is first preached.', lon: 1, lat: 2, polities: [] }] },
    { yearsAgo: 500, events: null },
    { yearsAgo: 0, events: [] },
  ],
  countries: [{ id: 1, faith: 1, pct: 82.4, others: [3] }],
};

describe('the faiths', () => {
  it('gives each founded faith its own hue, and a branch its root’s', () => {
    expect(faithColor(1, data.faiths)).not.toEqual(faithColor(2, data.faiths));
    expect(faithColor(3, data.faiths)).not.toEqual(faithColor(1, data.faiths));
    expect(faithColor(9, data.faiths)).toEqual([128, 128, 128]);
  });

  it('shows the present unless an era is picked', () => {
    expect(faithStep(data, null)).toBe(2);
    expect(faithStep(data, 0)).toBe(0);
    expect(faithStep(data, 9)).toBe(2);
    expect(faithLayer(3)).toBe('faith03');
  });

  it('keys the faiths begun by a step, and today only the living', () => {
    expect(faithLegend(data, 0).map((f) => f.id)).toEqual([1, 2]);
    expect(faithLegend(data, 2).map((f) => f.id)).toEqual([1, 3]);
    expect(faithLegend(data, 1)[2].note).toMatch(/^broke away/);
  });

  it('says what a country believes', () => {
    expect(countryFaithText(data.countries[0], data.faiths)).toEqual(['Faith 1', '82% of its people · also Faith 3']);
    expect(countryFaithText(undefined, data.faiths)).toBeNull();
  });

  it('adds its events to the history’s', () => {
    const merged = withFaithEvents([[{ kind: 'rise', text: 'A', lon: 0, lat: 0 }], [], []], data);
    expect(merged[0].map((e) => e.kind)).toEqual(['rise', 'faith']);
    expect(merged[1]).toEqual([]);
  });
});
