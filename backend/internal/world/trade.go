package world

import (
	"encoding/binary"
	"io"
	"math"
)

// TradeGoods are the goods that move between countries, in the order the
// stats and the UI list them.
var TradeGoods = []TradeGood{
	{Key: "grain", Name: "Grain", Color: "#e3b448"},
	{Key: "timber", Name: "Timber", Color: "#5d8a3a"},
	{Key: "fish", Name: "Fish", Color: "#4aa3c9"},
	{Key: "ore", Name: "Metal ore", Color: "#d4582a"},
	{Key: "coal", Name: "Coal", Color: "#59606b"},
	{Key: "salt", Name: "Salt", Color: "#e8c9d4"},
}

// TradeGood is one good as the UI needs it.
type TradeGood struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// TradeFlow is one good going from one country to another. Amount is in
// percent of the world's output of that good.
type TradeFlow struct {
	From   int     `json:"from"` // country ids
	To     int     `json:"to"`
	Good   string  `json:"good"`
	Amount float64 `json:"amount"`
}

// TradeLink is one leg of the trade network: the land road between two
// neighbours' capitals, or a sea lane between two countries' ports.
type TradeLink struct {
	A, B   int          `json:"-"` // country ids
	Ends   [2]int       `json:"ends"`
	Sea    bool         `json:"sea"`
	Points [][2]float32 `json:"points"` // lon°, lat° per vertex
	// Volume is the sum of every flow that runs along it, in percent of a
	// good's world output; Good is the good it carries most of.
	Volume float64 `json:"volume"`
	Good   string  `json:"good"`
}

// CountryTrade is what one country sells and buys, in percent of each
// good's world output, the most first.
type CountryTrade struct {
	ID       int          `json:"id"`
	Exports  []GoodAmount `json:"exports"`
	Imports  []GoodAmount `json:"imports"`
	Partners []int        `json:"partners"` // the countries it trades most with, the most first
	Balance  float64      `json:"balance"`  // exports minus imports, summed over goods
	// Wealth is how well off its people are, as an index with the world's
	// mean at 100: what the land yields per head, and what the trade brings.
	Wealth float64 `json:"wealth"`
	// Transit is what crosses the country on its way between two others, in
	// percent of each good's world output, summed over goods.
	Transit float64 `json:"transit"`
}

// TownTrade is what the trade means to one town.
type TownTrade struct {
	// Site is the town's number: the capitals in table order, then the cities.
	Site    int     `json:"site"`
	Country int     `json:"country"` // the id of the country it lies in, 0 for none
	Name    string  `json:"name"`
	Lon     float64 `json:"lon"` // degrees
	Lat     float64 `json:"lat"`
	Capital bool    `json:"capital,omitempty"`
	Port    bool    `json:"port,omitempty"`
	// Traffic is what passes through the town on its way from one capital
	// to another, in percent of each good's world output, summed over goods;
	// Good is the good it handles most of.
	Traffic float64 `json:"traffic"`
	Good    string  `json:"good,omitempty"`
	// Wealth is the town's own index: its country's, and more for a
	// capital, a harbour and the traffic.
	Wealth float64 `json:"wealth"`
	// Hub marks the busiest market towns of the world.
	Hub bool `json:"hub,omitempty"`
}

type GoodAmount struct {
	Good   string  `json:"good"`
	Amount float64 `json:"amount"`
}

type TradeStats struct {
	Flows int `json:"flows"`
	Links int `json:"links"`
	// TradedPct is the share of each good's world output that crosses a border.
	TradedPct map[string]float64 `json:"tradedPct"`
	// SeaPct is the share of all trade volume carried by sea on some leg.
	SeaPct float64 `json:"seaPct"`
	// Hubs is the number of market towns marked as hubs; Richest and Poorest
	// are the ids of the countries with the highest and the lowest wealth, 0
	// when no country has people.
	Hubs    int `json:"hubs"`
	Richest int `json:"richest"`
	Poorest int `json:"poorest"`
}

// WealthMax is the top of the wealth index.
const WealthMax = 600

// Trade is how goods move between the countries: from where the land yields
// more than the people need to where it yields less, the more between near
// partners, and over the sea more cheaply than over land.
type Trade struct {
	Flows     []TradeFlow    `json:"flows"`
	Links     []TradeLink    `json:"links"`
	Countries []CountryTrade `json:"countries"` // by country id - 1
	// Towns by site: the capitals in table order, then the cities.
	Towns []TownTrade `json:"towns"`
	Stats TradeStats  `json:"stats"`
	Level int         `json:"-"`
	// Wealth is the index on every cell: a country's on its land, more near
	// its rich towns, 0 on water and on land no country holds.
	Wealth []float32 `json:"-"`
}

func (o *Trade) SizeBytes() int64 {
	n := int64(64*len(o.Flows)+64*len(o.Countries)+96*len(o.Towns)) + 4*int64(len(o.Wealth))
	for _, l := range o.Links {
		n += 64 + 8*int64(len(l.Points))
	}
	return n
}

func (o *Trade) HashTo(w io.Writer) {
	for _, f := range o.Flows {
		binary.Write(w, binary.LittleEndian, [2]int32{int32(f.From), int32(f.To)})
		binary.Write(w, binary.LittleEndian, math.Round(f.Amount*1e6))
		io.WriteString(w, f.Good+"\n")
	}
	for _, l := range o.Links {
		binary.Write(w, binary.LittleEndian, [2]int32{int32(l.A), int32(l.B)})
		binary.Write(w, binary.LittleEndian, math.Round(l.Volume*1e6))
	}
	for _, c := range o.Countries {
		binary.Write(w, binary.LittleEndian, [2]float64{c.Wealth, math.Round(c.Transit * 1e6)})
	}
	for _, t := range o.Towns {
		binary.Write(w, binary.LittleEndian, [2]float64{math.Round(t.Traffic * 1e6), t.Wealth})
		hub := uint8(0)
		if t.Hub {
			hub = 1
		}
		w.Write([]byte{hub})
	}
	w.Write(F32Bytes(o.Wealth))
}
