package stages

import (
	"context"
	"fmt"
	"math/rand/v2"

	"planet/internal/folk"
	"planet/internal/pipeline"
	"planet/internal/rng"
	"planet/internal/stages/countries"
	"planet/internal/stages/history"
	"planet/internal/stages/nature"
	"planet/internal/stages/trade"
	"planet/internal/wildlife"
	"planet/internal/world"
)

// Countries is the countries stage as the pipeline runs it. With "history
// makes the map" on it draws twice. The first drawing is the stage as it
// always was: the towns, the peoples, and the countries grown from the
// capitals. On that ground it plays the history with an open ending, and
// the states standing at the end are the countries of today: the map is
// drawn again from them, and the history is handed on with it for the
// history stage to give out. So the borders of today are what the history
// left, and not a map the history was fitted to.
//
// The history needs the dangers of the land and the trade of the first
// drawing, so both are worked out here too, from the same inputs their own
// stages read. With the switch off, or a history of no centuries, the first
// drawing is the map.
type Countries struct{ countries.Stage }

func (Countries) Deps() []string {
	return append(countries.Stage{}.Deps(), "climate")
}

// Free reports whether a recipe's history makes its map.
func Free(p pipeline.Params) bool { return p.HistoryMakesMap() }

// KeyExtra is what the map depends on beside the stage's own settings when
// the history makes it: the history's settings, the moons the dangers of
// the land are reckoned with, and whether the peoples are of many races.
func (Countries) KeyExtra(p pipeline.Params) string {
	if !Free(p) {
		return ""
	}
	return fmt.Sprintf("free/%d/%g/%g/%d/%g/%d/%g/n%d/t%d/h%d", p.HistoryCenturies, p.HistoryTurmoil, p.Disasters,
		p.Moons, p.MoonMonth, p.Races(), p.DayLength,
		nature.Stage{}.Version(), trade.Stage{First: true}.Version(), history.Stage{}.Version())
}

func (c Countries) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	free := Free(p)
	share := 1.0
	if free {
		share = 0.5
	}
	out, err := c.Stage.Run(ctx, in, p, r, func(f float64, msg string) { progress(share*f, msg) })
	if err != nil || !free {
		return out, err
	}
	draft := out.(*world.Countries)
	if len(draft.Table) == 0 {
		return draft, nil
	}
	seed := p.MasterSeed()
	quiet := func(float64, string) {}
	get := func(names ...string) map[string]pipeline.Output {
		m := map[string]pipeline.Output{}
		for _, n := range names {
			m[n] = in.Get(n)
		}
		return m
	}

	// The dangers of the land and the trade of open borders, as their own
	// stages work them out.
	na, err := nature.Stage{}.Run(ctx, pipeline.NewInputs(get("drift", "erosion", "climate", "hydrology")), p,
		rng.ForStage(seed, "nature", nature.Stage{}.Version()), quiet)
	if err != nil {
		return nil, err
	}
	first := get("erosion", "biomes", "habitability", "resources")
	first["countries"] = draft
	tr, err := trade.Stage{First: true}.Run(ctx, pipeline.NewInputs(first), p,
		rng.ForStage(seed, "trade1", trade.Stage{First: true}.Version()), quiet)
	if err != nil {
		return nil, err
	}
	progress(0.6, "the land of each town, the dangers and the trade")

	w := history.World{Countries: draft, Lands: c.Stage.TownLands(in, p, draft)}
	w.Resources, _ = in.Get("resources").(*world.Resources)
	w.Nature, _ = na.(*world.Nature)
	w.Trade, _ = tr.(*world.Trade)
	if p.FantasyRaces != 0 {
		bi, _ := in.Get("biomes").(*world.Biomes)
		er, _ := in.Get("erosion").(*world.Erosion)
		cl, _ := in.Get("climate").(*world.Climate)
		if hab := wildlife.HabitatMap(bi, er, cl); hab != nil {
			for _, b := range folk.Bearings(folk.Assign(folk.Input{Seed: seed, Countries: draft, Habitat: hab, Made: p.MadeRaces != 0})) {
				w.Tempers = append(w.Tempers, history.Temper{Race: b.Race, War: b.War, Hold: b.Hold, Raid: b.Raid})
			}
		}
	}
	played := history.Play(w, history.Options{Eras: 100 / history.StepYears * p.HistoryCenturies, Turmoil: p.HistoryTurmoil,
		Disasters: p.Disasters, Free: true, Target: len(draft.Table)}, rng.ForStage(seed, "history", history.Stage{}.Version()))
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.75, "the history played to its end")
	f, ok := played.Today()
	if !ok {
		return draft, nil
	}
	final := c.Stage.Redraw(in, p, draft, f, rng.ForStage(seed, c.Name(), c.Version()))
	final.Told = played.Finish(final)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(1, "done")
	return final, nil
}
