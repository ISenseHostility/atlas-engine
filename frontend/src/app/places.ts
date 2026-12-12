import { api } from '../api/client';
import { chartCaption, climateChartSVG } from '../climatechart';
import { cardKinds } from '../wildlife';
import { lairsFound, pastGroups } from '../lairs';
import { raceFact } from '../races';
import { bestiaryNow, flagsLettered, loadPeoples, loadScripts, setFlagsLettered } from './folk';
import { scriptLine, scriptNote, scriptOf, scriptSVG } from '../script';
import { chronicleFound, lineageLines, lineageOf, monthsOf, monthsRow, originText, townPastOf, agoText } from '../chronicle';
import { cardExtras, countryFacts } from '../countries';
import { diplomacyOf } from '../diplomacy';
import { stateFacts, stateOf } from '../erastate';
import { countryFaithText } from '../faiths';
import { byHouse, reignLine, rulerRow } from '../history';
import { tideText } from '../calendar';
import { listTowns, type Town } from '../measure';
import { tideCurveSVG, tideKind, tideNow, tideNowText, tideRange, tideTable, tideTableText } from '../moons';
import { notesFound } from '../notes';
import { buildIndex, historyFound, scaleFor, search, type Found } from '../search';
import { dialectRow, languagesRow } from '../tongues';
import { barredRow, tradeRows, wealthRow } from '../trade';
import { Card } from '../ui/card';
import { Finder } from '../ui/finder';
import type { App } from './app';
import { RAD } from './constants';
import { el } from './dom';

export interface Places {
  card: Card;
  finder: Finder;
  /** Turns the view to a place and, unless told not to, rings it and writes its name beside it. Degrees. */
  showPlace(lonDeg: number, latDeg: number, name: string, span: number, mark?: boolean, turn?: boolean): void;
  /** Opens a country's card and outlines the country. fly also turns the view to it. */
  openCountry(id: number, fly?: boolean): void;
  /** Opens the card of a state of the era on the timeline, by its polity. False when it held no land then. */
  openState(polity: number, fly?: boolean): boolean;
  /** The timeline moved: the card follows the state or the country it tells of into the era now shown, and closes when there is none. before is the card as it was: a country of today or a polity of the past. */
  followTimeline(before: { country: number | null; polity: number | null }): void;
  closeCard(): void;
  /** The named place that lies at a spot, to within a fiftieth of a degree: a town before an area. Degrees. */
  placeAt(lonDeg: number, latDeg: number): Found | undefined;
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
  function showPlace(lonDeg: number, latDeg: number, name: string, span: number, mark = true, turn = true): void {
    const w = canvas.clientWidth;
    const hgt = canvas.clientHeight;
    // An area is fitted into the view; a town is looked at from close by, or from where the view is if that is closer still.
    const scale = span > 0 ? scaleFor(span, w, hgt) : Math.max(app.scene.scaleNow(), scaleFor(0, w, hgt));
    // With turn off the place is marked and the view left where it stands: a link that says where the view stood.
    if (turn && view.view === 'globe') globe.flyTo(lonDeg * RAD, latDeg * RAD, scale);
    else if (turn) map.flyTo(lonDeg * RAD, latDeg * RAD, scale);
    if (mark) {
      state.pin = [lonDeg * RAD, latDeg * RAD];
      state.pinLabel = name;
    }
    app.probe.queueProbe();
    app.link.note();
  }

  let names: { key: string; index: Found[] } | null = null;
  /** Every name on this world, or null before the countries stage has run. The ruins and the holy places join once the chronicle is written. */
  function placeIndex(): Found[] | null {
    const political = manifest('countries');
    if (!political?.countries) return null;
    const chronicle = manifest('chronicle');
    const pins = app.tools.notesNow();
    const history = manifest('history');
    const lairs = bestiaryNow(app)?.lairs ?? [];
    const key = `${political.key}/${chronicle?.chronicle ? chronicle.key : ''}/${history?.history ? history.key : ''}/${pins.length ? String(app.params.notes) : ''}/${lairs.length}/${lairs[0]?.name ?? ''}`;
    if (names?.key !== key) {
      names = {
        key,
        index: [
          ...notesFound(pins),
          ...buildIndex(political),
          ...chronicleFound(chronicle?.chronicle, manifest('faiths')?.faiths?.faiths, political.countries, political.cultures),
          // The rulers and their houses, the rulers of the past and the towns that are gone.
          ...historyFound(history?.history, political.countries),
          // Where the monsters keep themselves.
          ...lairsFound(lairs, political.countries),
        ],
      };
    }
    return names.index;
  }

  const card = new Card(el('card'), {
    goTo: (spot) => showPlace(spot.lon, spot.lat, spot.name, 0),
    sky: (town) => app.sky.open(town),
    openCountry: (id) => openCountry(id, true),
    openState: (polity) => void openState(polity, true),
    close: () => closeCard(),
    rename: (what, id) => {
      const thing = app.tools.namedNow()?.list.find((n) => (what === 'country' ? n.country === id : n.capitalOf === id));
      if (!thing) return;
      app.tools.setEditing(true);
      if (edit.on) app.tools.pickThing(thing, what === 'capital' ? [thing.lon, thing.lat] : null);
    },
  });

  /** Opens the card of a state of the era on the timeline, by its polity, and outlines it. False when it held no land then. */
  function openState(polity: number, fly = false): boolean {
    const era = app.eraShown();
    const history = app.historyNow();
    const facts = era !== null && history ? stateFacts(history, era, polity, manifest('countries')?.cultures ?? []) : null;
    if (!facts) {
      closeCard();
      return false;
    }
    card.showState(facts);
    // The outline and the Diplomacy layer follow the state on the card.
    app.display.queueDisplay();
    app.link.note();
    if (fly) showPlace(facts.seat.lon, facts.seat.lat, facts.name, 0, false);
    return true;
  }

  /** The card follows the timeline: a country of today becomes the state it was in the era shown, and a state of the past the country it is today. */
  function followTimeline(before: { country: number | null; polity: number | null }): void {
    const history = app.historyNow();
    // Polity k is today's country k, for every country of today.
    const polity = before.polity ?? before.country;
    if (polity === null || state.frameIndex !== null) return closeCard();
    const era = app.eraShown();
    if (era === null) {
      // A country's card stays as it is; a state of the past becomes the country it is today, if it is one.
      const country = history?.polities[polity - 1]?.country ?? 0;
      if (before.country !== null && atPresent()) return;
      if (country > 0 && atPresent()) openCountry(country);
      else closeCard();
      return;
    }
    if (!history || !stateOf(history, era, polity)) {
      const name = history?.polities[polity - 1]?.name;
      closeCard();
      if (name) app.status.setStatus(`${name} held no land ${history!.eras[era].yearsAgo.toLocaleString('en-US')} years ago.`, 'info', 5);
      return;
    }
    openState(polity);
  }

  /** Opens a country's card and outlines the country. fly also turns the view to it. */
  function openCountry(id: number, fly = false): void {
    // A card tells of a country of today; in an era of the past the map shows other states.
    if (!atPresent()) return closeCard();
    const political = manifest('countries');
    const facts = political?.countries ? countryFacts(id, political.countries, political.cities, political.cultures, 5, cardExtras(political)) : null;
    if (!facts) return closeCard();
    const row = political!.countries!.find((r) => r.id === id);
    card.show(facts, { country: canEdit && !!row?.key, capital: canEdit && !!row?.capitalKey }, api.flagURL(world.keys.countries, id, 72, flagsLettered()));
    // Its name as its people write it, once the server has drawn their script.
    if (row) {
      const key = world.keys.countries;
      void loadScripts(app).then((scripts) => {
        const script = scriptOf(scripts, row.culture ?? 0);
        if (!script || card.country !== id || world.keys.countries !== key) return;
        card.setWriting(scriptSVG(script, row.name, 26), scriptLine(script), scriptNote(script), flagsLettered(), (on) => {
          setFlagsLettered(on);
          card.setFlag(api.flagURL(key, id, 72, on));
        });
      });
    }
    // The faith most of its people hold.
    const faiths = manifest('faiths')?.faiths;
    const faith = faiths ? countryFaithText(faiths.countries[id - 1], faiths.faiths) : null;
    if (faith) card.addFacts([['Faith', faith[0], faith[1]]]);
    // What it sells and buys, where the trade is worked out.
    const trade = app.tradeNow();
    if (trade?.trade && trade.goods) {
      const names = new Map(political!.countries!.map((r) => [r.id, r.name]));
      const name = (c: number) => names.get(c) ?? '';
      card.addFacts([
        ...wealthRow(trade.trade.countries[id - 1], trade.trade.countries),
        ...tradeRows(trade.trade.countries[id - 1], trade.goods, name),
        // What its quarrels cost its trade: the rivals it deals little with and the roads that are closed.
        ...barredRow(trade.trade.countries[id - 1], trade.trade.closed, name),
      ]);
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
    app.link.note();
    // What manner of people live in it, where the world has more than humans.
    if (row) {
      const key = world.keys.countries;
      void loadPeoples(app).then((peoples) => {
        const fact = raceFact(peoples, row.culture ?? 0, id);
        if (fact && card.country === id && world.keys.countries === key) card.addFacts([fact]);
      });
    }
    // Its beasts and plants, once the server has read them; an older server has none.
    {
      const key = world.keys.countries;
      void api.wildlifeOf(key, id).then(
        (at) => {
          // With them the herds and crops its people keep, the kinds they hunted out, and the lairs in it.
          if (card.country === id && world.keys.countries === key) card.setWildlife([...cardKinds(at.species), ...pastGroups(at)]);
        },
        () => undefined,
      );
    }
    // What the lore says of it, where the world has a history to read it from.
    void app.codex?.of(id).then((lore) => {
      if (lore && card.country === id) card.setLore(lore.sections, (chapter) => app.codex.open(chapter, id));
    });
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
    if (card.country === null && card.polity === null) return;
    card.hide();
    uniforms.uSelected.value = -1;
    if (view.layer === 'diplomacy') app.display.queueDisplay();
    app.link.note();
  }

  function placeAt(lonDeg: number, latDeg: number): Found | undefined {
    let best: Found | undefined;
    for (const f of placeIndex() ?? []) {
      if (f.region || f.era !== undefined || Math.abs(f.lat - latDeg) > 0.02 || Math.abs(((f.lon - lonDeg + 540) % 360) - 180) > 0.02) continue;
      if (!best || f.span < best.span || (f.span === best.span && f.rank < best.rank)) best = f;
    }
    return best;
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
    measure.avoid = [];
    if (measure.on) app.tools.paintRuler();
    if (edit.target) app.tools.pickNothing();
  }

  const finder = new Finder(el('finder'), {
    search: (typed) => {
      // With a region open, Find looks through the region's own names: its villages and finer sights are on no other map.
      if (app.tools.regionView.isOpen) return search(app.tools.regionView.names(), typed);
      const index = placeIndex();
      return index && search(index, typed);
    },
    go: (found) => {
      if (found.region) {
        app.tools.regionView.showSpot(found.region[0], found.region[1], found.name);
      } else if (found.era !== undefined && !measure.on) {
        // Something of the past: the history turns to its era, where it is on the map.
        dropPin();
        app.controls.timeline.showEra(found.era);
        if (found.polity !== undefined && openState(found.polity)) showPlace(found.lon, found.lat, found.name, 0, false);
        else showPlace(found.lon, found.lat, found.name, 0);
      } else if (found.country !== undefined && !measure.on) {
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

  return { card, finder, showPlace, openCountry, openState, followTimeline, closeCard, placeAt, towns, refreshTides, forgetPlaces };
}
