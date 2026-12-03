import { describe, expect, it } from 'vitest';
import type { CityRow, CountryRow, Route } from './api/client';
import { arc, crowKm, densify, formatKm, greatCircle, journey, kmPerDegree, listTowns, nearestTown, onFoot, passing, RADIUS_KM, routeLegs, routeRows, splitKm, wayKm, worldRadiusKm } from './measure';

const countries = [
  { id: 1, name: 'Monora', capital: 'Vel Tarin', lon: 10, lat: 0 },
  { id: 2, name: 'Tarsis', capital: 'Monar', lon: 100, lat: 45 },
] as CountryRow[];
const cities = [
  { name: 'Tarn', lon: 12, lat: 0, country: 1, population: 1 },
  { name: 'Drift', lon: -179, lat: 10, country: 0, population: 1 },
] as CityRow[];

describe('the towns to measure between', () => {
  const towns = listTowns(countries, cities);

  it('are numbered as the server numbers them: capitals, then cities', () => {
    expect(towns.map((t) => [t.site, t.name, t.capital, t.country])).toEqual([
      [0, 'Vel Tarin', true, 'Monora'],
      [1, 'Monar', true, 'Tarsis'],
      [2, 'Tarn', false, 'Monora'],
      [3, 'Drift', false, ''],
    ]);
  });

  it('are picked by the nearest one within reach', () => {
    expect(nearestTown(towns, 10.4, 0.2, 2)?.name).toBe('Vel Tarin');
    expect(nearestTown(towns, 11.4, 0, 2)?.name).toBe('Tarn');
    expect(nearestTown(towns, 50, 20, 2)).toBeNull();
    // Across the antimeridian is still near.
    expect(nearestTown(towns, 179.5, 10, 2)?.name).toBe('Drift');
  });
});

describe('distance as the crow flies', () => {
  it('is the arc over the planet', () => {
    expect(arc(0, 0, 90, 0)).toBeCloseTo(Math.PI / 2);
    expect(arc(0, 90, 123, -90)).toBeCloseTo(Math.PI);
    expect(crowKm({ lon: 0, lat: 0 }, { lon: 1, lat: 0 })).toBeCloseTo((RADIUS_KM * Math.PI) / 180, 3);
    expect(crowKm({ lon: 170, lat: 0 }, { lon: -170, lat: 0 })).toBeCloseTo((RADIUS_KM * 20 * Math.PI) / 180, 3);
    expect(crowKm({ lon: 5, lat: 5 }, { lon: 5, lat: 5 })).toBe(0);
  });

  it('is shorter on a smaller planet', () => {
    const a = { lon: 0, lat: 0 };
    const b = { lon: 90, lat: 0 };
    expect(crowKm(a, b, 2000)).toBeCloseTo(1000 * Math.PI, 6);
    expect(crowKm(a, b, 2000) / crowKm(a, b)).toBeCloseTo(2000 / RADIUS_KM, 9);
  });

  it('draws as the shortest line, which bends toward the pole', () => {
    const a = { lon: 0, lat: 45 };
    const b = { lon: 90, lat: 45 };
    const line = greatCircle(a, b);
    expect(line[0]).toEqual([0, 45]);
    expect(line[line.length - 1]).toEqual([90, 45]);
    const middle = line[Math.floor(line.length / 2)];
    expect(middle[0]).toBeCloseTo(45, 0);
    expect(middle[1]).toBeGreaterThan(50);
    // The pieces add up to the distance, and none is longer than asked.
    let sum = 0;
    for (let i = 1; i < line.length; i++) {
      const step = arc(line[i - 1][0], line[i - 1][1], line[i][0], line[i][1]);
      expect(step).toBeLessThan((1.6 * Math.PI) / 180);
      sum += step;
    }
    expect(sum).toBeCloseTo(arc(0, 45, 90, 45), 5);
    expect(greatCircle(a, a)).toEqual([
      [0, 45],
      [0, 45],
    ]);
  });
});

describe('a line with long stretches', () => {
  it('is filled in along the shortest way, and left alone where its points are close', () => {
    const line: [number, number][] = [
      [0, 0],
      [1, 0],
      [31, 0],
      [31, 1],
    ];
    const dense = densify(line, 1.5);
    expect(dense[0]).toEqual([0, 0]);
    expect(dense[1]).toEqual([1, 0]);
    expect(dense).toContainEqual([31, 0]);
    expect(dense[dense.length - 1]).toEqual([31, 1]);
    expect(dense).toHaveLength(4 + 19); // 30° in steps of 1.5°
    for (let i = 1; i < dense.length; i++) expect(arc(dense[i - 1][0], dense[i - 1][1], dense[i][0], dense[i][1])).toBeLessThan((1.6 * Math.PI) / 180);
    expect(densify([])).toEqual([]);
    expect(densify([[5, 5]])).toEqual([[5, 5]]);
  });

  it('takes the short way across the antimeridian', () => {
    const dense = densify([
      [170, 0],
      [-170, 0],
    ]);
    expect(dense.length).toBeGreaterThan(10);
    for (const [lon] of dense) expect(Math.abs(lon)).toBeGreaterThanOrEqual(170 - 1e-9);
  });
});

describe('the radius of the world on screen', () => {
  it('is what a loaded stage says', () => {
    expect(worldRadiusKm([{}, { radiusKm: 3000 }], 9000)).toBe(3000);
  });

  it('is the setting while no stage says', () => {
    expect(worldRadiusKm([], 9000)).toBe(9000);
    expect(worldRadiusKm([{}, {}], 2000)).toBe(2000);
  });

  it('is the size of Earth from a server that knows no other', () => {
    expect(worldRadiusKm([{}], undefined)).toBe(RADIUS_KM);
    expect(worldRadiusKm([], 'big')).toBe(RADIUS_KM);
    expect(worldRadiusKm([{ radiusKm: 0 }], Number.NaN)).toBe(RADIUS_KM);
  });

  it('sets how many km a degree of arc is', () => {
    expect(kmPerDegree()).toBe(111.2);
    expect(kmPerDegree(2 * RADIUS_KM)).toBeCloseTo(222.4, 9);
  });
});

describe('what the panel says', () => {
  it('writes distances', () => {
    expect(formatKm(1240.4)).toBe('1,240 km');
    expect(formatKm(4)).toBe('4 km');
    expect(formatKm(4.26)).toBe('4.3 km');
  });

  it('says how long the road is on foot', () => {
    expect(onFoot(12)).toBe('under a day');
    expect(onFoot(30)).toBe('about 1 day');
    expect(onFoot(200)).toBe('about 7 days');
    expect(onFoot(900)).toBe('about 4 weeks');
    expect(onFoot(6000)).toBe('about 7 months');
    expect(onFoot(22000)).toBe('about 2 years');
  });

  it('names the towns on the way', () => {
    expect(passing([])).toBe('');
    expect(passing(['Vel'])).toBe('through Vel');
    expect(passing(['Vel', 'Orsa'])).toBe('through Vel and Orsa');
    expect(passing(['Vel', 'Orsa', 'Tam'])).toBe('through Vel, Orsa and Tam');
    expect(passing(['Vel', 'Orsa', 'Tam', 'Rin', 'Ost'])).toBe('through Vel, Orsa and 3 more towns');
  });
});

describe('a way by road and by sea', () => {
  const line: [number, number][] = [
    [0, 0],
    [1, 0],
    [2, 0],
  ];
  // What an older server answers: the whole line and its length, no legs.
  const old: Route = { found: true, km: 1240, points: line, via: [] };
  const mixed: Route = {
    found: true,
    km: 1240,
    roadKm: 800,
    seaKm: 440,
    points: line,
    legs: [
      { mode: 'road', km: 500, points: [line[0], line[1]] },
      { mode: 'sea', km: 440, points: [line[1], line[2]] },
      { mode: 'road', km: 300, points: [line[2], line[2]] },
    ],
    via: [],
  };
  const none: Route = { found: false, km: 0, points: [], via: [] };

  it('is one stretch of road when the server names no legs', () => {
    expect(routeLegs(old)).toEqual([{ mode: 'road', km: 1240, points: line }]);
    expect(routeLegs(mixed).map((l) => l.mode)).toEqual(['road', 'sea', 'road']);
    expect(routeLegs(none)).toEqual([]);
    expect(routeLegs({ ...old, legs: [] })).toHaveLength(1);
  });

  it('splits into road and sea', () => {
    expect(splitKm(old)).toEqual({ road: 1240, sea: 0 });
    expect(splitKm(mixed)).toEqual({ road: 800, sea: 440 });
    // From the legs, when the totals are left out.
    expect(splitKm({ ...mixed, roadKm: undefined, seaKm: undefined })).toEqual({ road: 800, sea: 440 });
  });

  it('writes both distances once the way puts to sea', () => {
    expect(wayKm(1240, 0)).toBe('1,240 km');
    expect(wayKm(800, 440)).toBe('1,240 km: 800 km by road, 440 km by sea');
    expect(wayKm(0, 440)).toBe('440 km, all by sea');
  });

  it('walks the road at 30 km a day and sails the sea at 150', () => {
    expect(journey(300, 0)).toBe(onFoot(300));
    expect(journey(0, 150)).toBe('about 1 day');
    expect(journey(0, 100)).toBe('under a day');
    expect(journey(300, 750)).toBe('about 2 weeks'); // 10 days on foot, 5 under sail
    // The same km take five times as long on foot.
    expect(journey(1500, 0)).toBe('about 7 weeks');
    expect(journey(0, 1500)).toBe('about 10 days');
  });

  it('says what the panel shows for a way by road', () => {
    expect(routeRows(old, 1000, ['Vel', 'Orsa'])).toEqual([
      ['By road', '1,240 km', '1.24 times the straight line · through Vel and Orsa'],
      ['On foot', 'about 6 weeks', 'at 30 km a day'],
    ]);
    expect(routeRows({ ...old, km: 1010 }, 1000)[0]).toEqual(['By road', '1,010 km', 'nearly a straight line']);
    // A new server that found no sea leg says the same.
    expect(routeRows({ ...old, roadKm: 1240, seaKm: 0, legs: [{ mode: 'road', km: 1240, points: line }] }, 1000)[0][0]).toBe('By road');
  });

  it('says what the panel shows for a way with a sea leg', () => {
    expect(routeRows(mixed, 400, ['Vel'])).toEqual([
      ['By road and sea', '1,240 km: 800 km by road, 440 km by sea', '3.1 times the straight line · through Vel'],
      ['Journey', 'about 4 weeks', 'on foot at 30 km a day, under sail at 150'],
    ]);
    expect(routeRows({ ...mixed, km: 440, roadKm: 0, legs: [mixed.legs![1]] }, 430)).toEqual([
      ['By sea', '440 km', 'nearly a straight line'],
      ['Under sail', 'about 3 days', 'at 150 km a day'],
    ]);
  });

  it('says when nothing links the towns', () => {
    expect(routeRows(none, 500)).toEqual([['By road', 'no way', 'No road or sea route links these two towns.']]);
  });
});
