import { describe, expect, it } from 'vitest';
import { extent, project, unproject, type Projection } from './projections';

const all: Projection[] = ['equirect', 'mollweide', 'robinson'];

describe('projections', () => {
  it.each(all)('%s round-trips lon/lat', (p) => {
    for (let lat = -85; lat <= 85; lat += 17) {
      for (let lon = -175; lon <= 175; lon += 35) {
        const [x, y] = project(p, (lon * Math.PI) / 180, (lat * Math.PI) / 180);
        const back = unproject(p, x, y);
        expect(back).not.toBeNull();
        expect((back![0] * 180) / Math.PI).toBeCloseTo(lon, 3);
        expect((back![1] * 180) / Math.PI).toBeCloseTo(lat, 3);
      }
    }
  });

  it.each(all)('%s keeps the whole world inside its extent', (p) => {
    const [hw, hh] = extent(p);
    for (let lat = -90; lat <= 90; lat += 10) {
      for (let lon = -180; lon <= 180; lon += 20) {
        const [x, y] = project(p, (lon * Math.PI) / 180, (lat * Math.PI) / 180);
        expect(Math.abs(x)).toBeLessThanOrEqual(hw + 1e-9);
        expect(Math.abs(y)).toBeLessThanOrEqual(hh + 1e-9);
      }
    }
  });

  it('reports points off the map as null', () => {
    expect(unproject('equirect', 4, 0)).toBeNull();
    expect(unproject('mollweide', 2.7, 1.2)).toBeNull(); // a corner outside the ellipse
    expect(unproject('robinson', 0, 2)).toBeNull();
  });

  it('puts east to the right and north up', () => {
    for (const p of all) {
      expect(project(p, 0.5, 0)[0]).toBeGreaterThan(0);
      expect(project(p, 0, 0.5)[1]).toBeGreaterThan(0);
    }
  });
});
