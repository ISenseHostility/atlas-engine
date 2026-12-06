import { afterEach, describe, expect, it } from 'vitest';
import { areaText, densityText, distanceIn, distanceText, distanceUnit, flowText, heightText, lengthText, metresText, rainText, roundScale, setUnits, speedText, tempSpanText, tempText, unitSystem } from './units';

afterEach(() => setUnits('metric'));

describe('the units the page writes in', () => {
  it('is metric until told otherwise', () => {
    expect(unitSystem()).toBe('metric');
    expect(heightText(1234.4)).toBe('1,234 m');
    expect(metresText(2.44)).toBe('2.4 m');
    expect(metresText(12.3, true)).toBe('12 m');
    expect(distanceText(8.5)).toBe('8.5 km');
    expect(distanceText(8)).toBe('8 km');
    expect(distanceText(1240.3)).toBe('1,240 km');
    expect(lengthText(0.35)).toBe('350 m');
    expect(lengthText(2)).toBe('2 km');
    expect(areaText(123456)).toBe('123,456 km²');
    expect(densityText(123.4)).toBe('123 per km²');
    expect(densityText(3.21)).toBe('3.2 per km²');
    expect(densityText(0.257)).toBe('0.26 per km²');
    expect(tempText(-3.4)).toBe('−3 °C');
    expect(tempText(-0.2)).toBe('0 °C');
    expect(tempText(12.34, 1)).toBe('12.3 °C');
    expect(tempSpanText(9)).toBe('9 °C');
    expect(rainText(1000)).toBe('1,000 mm');
    expect(flowText(12.3)).toBe('12 m³/s');
    expect(flowText(2.34)).toBe('2.3 m³/s');
    expect(speedText(20)).toBe('20 m/s');
    expect(distanceUnit()).toBe('km');
    expect(distanceIn(10)).toBe(10);
  });

  it('writes feet, miles, °F and inches when asked', () => {
    setUnits('imperial');
    expect(heightText(1000)).toBe('3,281 ft');
    expect(heightText(-0.1)).toBe('0 ft');
    expect(metresText(2.44)).toBe('8.0 ft');
    expect(metresText(4, true)).toBe('13 ft');
    expect(distanceText(8.5)).toBe('5.3 mi');
    expect(distanceText(1000)).toBe('621 mi');
    expect(lengthText(0.1)).toBe('328 ft');
    expect(lengthText(2)).toBe('1.2 mi');
    expect(areaText(1000)).toBe('386 sq mi');
    expect(densityText(100)).toBe('259 per sq mi');
    expect(densityText(1)).toBe('2.6 per sq mi');
    expect(tempText(0)).toBe('32 °F');
    expect(tempText(-40)).toBe('−40 °F');
    expect(tempText(100)).toBe('212 °F');
    expect(tempText(-17.8)).toBe('0 °F');
    // A difference of degrees has no 32 in it.
    expect(tempSpanText(10)).toBe('18 °F');
    expect(rainText(1000)).toBe('39 in');
    expect(rainText(100)).toBe('3.9 in');
    expect(rainText(0)).toBe('0 in');
    expect(flowText(10)).toBe('353 cu ft/s');
    expect(speedText(20)).toBe('45 mph');
    expect(distanceUnit()).toBe('mi');
    expect(distanceIn(100)).toBeCloseTo(62.1371, 4);
  });

  it('draws a scale bar of a round length in the units picked', () => {
    expect(roundScale(1.3)).toEqual({ km: 100, px: 100 / 1.3, text: '100 km' });
    expect(roundScale(0.004).text).toBe('200 m');
    expect(roundScale(0)).toEqual({ km: 0, px: 0, text: '' });
    setUnits('imperial');
    const far = roundScale(1.3);
    expect(far.text).toBe('50 mi');
    expect(far.km).toBeCloseTo(80.467, 2);
    expect(far.px).toBeCloseTo(80.467 / 1.3, 2);
    const near = roundScale(0.004);
    expect(near.text).toBe('1,000 ft');
    expect(near.km).toBeCloseTo(0.3048, 4);
    for (const kmPerPixel of [0.0007, 0.03, 0.9, 14, 260]) {
      const bar = roundScale(kmPerPixel, 110);
      expect(bar.px).toBeGreaterThan(40);
      expect(bar.px).toBeLessThanOrEqual(112);
    }
  });
});
