import { api } from '../api/client';
import { chartCaption, climateChartSVG } from '../climatechart';
import { chronicleFound, lineageLines, lineageOf, monthsOf, monthsRow, originText, townPastOf, agoText } from '../chronicle';
import { cardExtras, countryFacts } from '../countries';
import { diplomacyOf } from '../diplomacy';
import { countryFaithText } from '../faiths';
import { byHouse, reignLine, rulerRow } from '../history';
import { tideText } from '../calendar';
import { listTowns, type Town } from '../measure';
import { tideCurveSVG, tideKind, tideNow, tideNowText, tideRange, tideTable, tideTableText } from '../moons';
import { notesFound } from '../notes';
import { buildIndex, scaleFor, search, type Found } from '../search';
import { dialectRow, languagesRow } from '../tongues';
import { tradeRows, wealthRow } from '../trade';
import { Card } from '../ui/card';
import { Finder } from '../ui/finder';
import type { App } from './app';
import { RAD } from './constants';
import { el } from './dom';

export interface Places {
  card: Card;
  finder: Finder;
  /** Turns the view to a place and, unless told not to, rings it and writes its name beside it. Degrees. */
  showPlace(lonDeg: number, latDeg: number, name: string, span: number, mark?: boolean): void;
  /** Opens a country's card and outlines the country. fly also turns the view to it. */
  openCountry(id: number, fly?: boolean): void;
  closeCard(): void;
  /** The capitals and cities of the world on screen. */
  towns(): Town[];
  /** Writes the tides at the harbours of the country on the card anew, for the clock's day and hour. */
  refreshTides(): void;
  /** A new world has other countries and other towns: what was picked on the old one is let go. */
  forgetPlaces(): void;
}

/** The places of the world on screen: flying to one, a country's card, the towns and the search. */
export function createPlaces(app: App): Places {
  const { view, world, shown, measure, edit, canEdit, state, manifest, atPresent, dropPin } = app;
  const { canvas, uniforms, globe, map } = app.scene;

  /** Turns the view to a place and, unless told not to, rings it and writes its name beside it. Degrees. */
  function showPlace(lonDeg: number, latDeg: number, name: string, span: number, mark = true): void {
    const w = canvas.clientWidth;
    const hgt = canvas.clientHeight;
    // An area is fitted into the view; a town is looked at from close by, or from where the view is if that is closer still.
    const scale = span > 0 ? scaleFor(span, w, hgt) : Math.max(app.scene.scaleNow(), scaleFor(0, w, hgt));
    if (view.view === 'globe') globe.flyTo(lonDeg * RAD, latDeg * RAD, scale);
    else map.flyTo(lonDeg * RAD, latDeg * RAD, scale);
    if (mark) {
      state.pin = [lonDeg * RAD, latDeg * RAD];
      state.pinLabel = name;
    }
    app.probe.queueProbe();
  }

  let names: { key: string; index: Found[] } | null = null;
  /** Every name on this world, or null before the countries stage has run. The ruins and the holy places join once the chronicle is written. */
  function placeIndex(): Found[] | null {
    const political = manifest('countries');
    if (!political?.countries) return null;
    const chronicle = manifest('chronicle');
    const pins = app.tools.notesNow();
    const key = `${political.key}/${chronicle?.chronicle ? chronicle.key : ''}/${pins.length ? String(app.params.notes) : ''}`;
    if (names?.key !== key) names = { key, index: [...notesFound(pins), ...buildIndex(political), ...chronicleFound(chronicle?.chronicle, manifest('faiths')?.faiths?.faiths)] };
    return names.index;
  }

  const card = new Card(el('card'), {
    goTo: (spot) => showPlace(spot.lon, spot.lat, spot.name, 0),
    openCountry: (id) => openCountry(id, true),
    close: () => closeCard(),
    rename: (what, id) => {
      const thing = app.tools.namedNow()?.list.find((n) => (what === 'country' ? n.country === id : n.capitalOf === id));
      if (!thing) return;
      app.tools.setEditing(true);
      if (edit.on) app.tools.pickThing(thing, what === 'capital' ? [thing.lon, thing.lat] : null);
    },
  });

  /** Opens a country's card and outlines the country. fly also turns the view to it. */
  function openCountry(id: number, fly = false): void {
    // A card tells of a country of today; in an era of the past the map shows other states.
    if (!atPresent()) return closeCard();
    const political = manifest('countries');
    const facts = political?.countries ? countryFacts(id, political.countries, political.cities, political.cultures, 5, cardExtras(political)) : null;
    if (!facts) return closeCard();
    const row = political!.countries!.find((r) => r.id === id);
    card.show(facts, { country: canEdit && !!row?.key, capital: canEdit && !!row?.capitalKey }, api.flagURL(world.keys.countries, id, 72));
    // The faith most of its people hold.
    const faiths = manifest('faiths')?.faiths;
    const faith = faiths ? countryFaithText(faiths.countries[id - 1], faiths.faiths) : null;
    if (faith) card.addFacts([['Faith', faith[0], faith[1]]]);
    // What it sells and buys, where the trade is worked out.
    const trade = manifest('trade');
    if (trade?.trade && trade.goods) {
      const names = new Map(political!.countries!.map((r) => [r.id, r.name]));
      card.addFacts([...wealthRow(trade.trade.countries[id - 1], trade.trade.countries), ...tradeRows(trade.trade.countries[id - 1], trade.goods, (c) => names.get(c) ?? '')]);
    }
    // Where it comes from, what its towns have been through and how its people name the months.
    const chronicle = manifest('chronicle')?.chronicle;
    const lineage = lineageOf(chronicle, id);
    if (lineage) {
      card.addFacts([['Founded', lineage.origin === 'dawn' ? 'Before the chronicle' : agoText(lineage.foundedYearsAgo), originText(lineage)]]);
      card.setHistory(lineage.text, lineageLines(lineage), lineage.rulers);
    }
    if (chronicle && row) {
      card.addFacts(monthsRow(monthsOf(chronicle, row.culture ?? 0), manifest('nature')?.calendar?.months ?? 12));
      card.describeTowns((name, lon, lat) => townPastOf(chronicle, name, lon, lat)?.text);
    }
    // The other languages spoken in it, and its own way of speaking its own.
    card.addFacts([...dialectRow(chronicle?.tongues, id, row?.culture ?? 0), ...languagesRow(chronicle?.tongues, id, political!.cultures ?? [])]);
    // Who rules it, with the list of all who did folded away.
    const history = app.historyNow();
    const ruler = rulerRow(history, id);
    if (ruler) {
      const key = world.keys.history;
      card.setRuler(ruler[0], ruler[1], () => api.reigns(key, id).then((got) => byHouse(got.reigns).map((g) => ({ house: g.house, lines: g.reigns.map(reignLine) }))));
    }
    // Its allies, its rivals and the land it quarrels over.
    const diplomacy = diplomacyOf(chronicle?.diplomacy, id, political!.countries!);
    if (diplomacy) card.setDiplomacy(diplomacy);
    // The Diplomacy layer is coloured as seen from the country on the card.
    if (view.layer === 'diplomacy') app.display.queueDisplay();
    refreshTides();
    // The climate of its capital, once the server has read it.
    if (row) {
      void app.probe.loadChart(row.lon, row.lat).then((chart) => {
        if (chart && card.country === id) card.setClimate(climateChartSVG(chart, 240, 104, `Climate at ${row.capital}`), chartCaption(chart), row.capital);
      });
    }
    // The outline is drawn from the country layer; when the shader does not hold it yet, the next redraw loads it.
    if (shown.countryLayer) uniforms.uSelected.value = id;
    else app.display.queueDisplay();
    if (fly) {
      const found = placeIndex()?.find((f) => f.country === id);
      if (found) showPlace(found.lon, found.lat, found.name, found.span, false);
    }
  }

  /** The tides at up to three harbours of the country on the card: the capital's first, then where the water moves most. */
  function refreshTides(): void {
    const id = card.country;
    if (id === null) return;
    const political = manifest('countries');
    const tides = manifest('chronicle')?.chronicle?.tides;
    const calendar = manifest('nature')?.calendar;
    if (!atPresent() || !political?.countries || !tides?.length || !calendar) return card.setTides('', []);
    const table = political.countries;
    const ownerOf = (site: number) => (site < table.length ? table[site]?.id : political.cities?.[site - table.length]?.country);
    const ports = tides
      .filter((t) => t.rangeM >= 0.15 && ownerOf(t.site) === id)
      .sort((a, b) => Number(b.site < table.length) - Number(a.site < table.length))
      .slice(0, 3);
    const hours = Number(app.params.dayLength) || 24;
    const time = app.scene.timeNow();
    card.setTides(
      `Tides · day ${Math.round(view.clockDay) + 1}`,
      ports.map((port) => {
        // The harbour's own day and hour: east of longitude 0 its clock runs ahead.
        const own = time + port.lon / 360;
        const day = Math.floor(own);
        const turns = tideTable(calendar, port, day);
        const kind = tideKind(turns, port.rangeM);
        return {
          name: port.name,
          lon: port.lon,
          lat: port.lat,
          range: `${tideText(tideRange(turns))} today${kind ? `, ${kind}` : ''} · ${tideText(port.rangeM)} at springs`,
          table: tideTableText(turns, hours),
          now: view.night ? tideNowText(tideNow(calendar, port, time)) : '',
          curve: tideCurveSVG(calendar, port, day, 236, 40, view.night ? own - day : null),
        };
      }),
    );
  }

  function closeCard(): void {
    if (card.country === null) return;
    card.hide();
    uniforms.uSelected.value = -1;
    if (view.layer === 'diplomacy') app.display.queueDisplay();
  }

  let townList: { key: string; list: Town[] } | null = null;
  function towns(): Town[] {
    const political = manifest('countries');
    if (!political?.countries) return [];
    if (townList?.key !== political.key) townList = { key: political.key, list: listTowns(political.countries, political.cities ?? []) };
    return townList.list;
  }

  /** A new world has other countries and other towns: what was picked on the old one is let go. */
  function forgetPlaces(): void {
    closeCard();
    if (state.pinLabel) dropPin();
    shown.countryLayer = false;
    uniforms.uSelected.value = -1;
    measure.ends = [];
    measure.road = null;
    measure.journey = null;
    if (measure.on) app.tools.paintRuler();
    if (edit.target) app.tools.pickNothing();
  }

  const finder = new Finder(el('finder'), {
    search: (typed) => {
      const index = placeIndex();
      return index && search(index, typed);
    },
    go: (found) => {
      if (found.country !== undefined && !measure.on) {
        // A country is marked by its outline and its card, not by a ring.
        dropPin();
        openCountry(found.country);
        showPlace(found.lon, found.lat, found.name, found.span, false);
      } else {
        showPlace(found.lon, found.lat, found.name, found.span);
      }
    },
  });
  el('find').addEventListener('click', () => (finder.isOpen ? finder.close() : finder.open()));

  return { card, finder, showPlace, openCountry, closeCard, towns, refreshTides, forgetPlaces };
}
