package world

import (
	"encoding/binary"
	"io"
)

// Faith is one religion: founded in a province at some moment of the
// history, or broken away from another.
type Faith struct {
	ID   int    `json:"id"` // 1…, the value in the faith layers
	Name string `json:"name"`
	// Parent is the faith it broke away from, 0 for one founded anew; Root
	// is the founded faith its line goes back to (itself for one).
	Parent int `json:"parent"`
	Root   int `json:"root"`
	// Step is the era it began in; YearsAgo when that was.
	Step     int `json:"step"`
	YearsAgo int `json:"yearsAgo"`
	// Hearth is the province it began in, and where that lies.
	Hearth int     `json:"hearth"`
	Lon    float64 `json:"lon"` // degrees
	Lat    float64 `json:"lat"`
	// Today: the provinces that hold it and the people living on them.
	Provinces int     `json:"provinces"`
	People    float64 `json:"people"`
}

// FaithStep is the faith of every province in one era, by province index;
// 0 where none has reached.
type FaithStep struct {
	YearsAgo int     `json:"yearsAgo"`
	Faith    []uint8 `json:"-"`
	Events   []Event `json:"events"`
}

// CountryFaith is the faith most of a country's people hold today.
type CountryFaith struct {
	ID    int     `json:"id"`    // country id
	Faith int     `json:"faith"` // 0 for none
	Pct   float64 `json:"pct"`   // the share of its people who hold it
	// Others are the other faiths held by at least a tenth of its people.
	Others []int `json:"others"`
}

type FaithStats struct {
	Faiths  int `json:"faiths"`
	Founded int `json:"founded"`
	Schisms int `json:"schisms"`
	// The faith with the most followers today, and their share of the people.
	LargestName string  `json:"largestName"`
	LargestPct  float64 `json:"largestPct"`
}

// Faiths is how religions rose and spread through the history: one step per
// era, the last the present.
type Faiths struct {
	Level     int
	Province  []int32 // the history's provinces, shared with it
	Faiths    []Faith
	Steps     []FaithStep
	Countries []CountryFaith // by country id - 1
	Stats     FaithStats
}

// StepIDs is the faith of each cell in a step: 0 on water, 255 on land no
// province covers or no faith has reached.
func (o *Faiths) StepIDs(s int) []uint8 {
	f := o.Steps[s].Faith
	ids := make([]uint8, len(o.Province))
	for i, p := range o.Province {
		switch {
		case p == ProvinceWater:
			ids[i] = 0
		case p < 0 || f[p] == 0:
			ids[i] = 255
		default:
			ids[i] = f[p]
		}
	}
	return ids
}

func (o *Faiths) SizeBytes() int64 {
	n := int64(len(o.Faiths))*128 + int64(len(o.Countries))*48
	for _, s := range o.Steps {
		n += int64(len(s.Faith)) + 160*int64(len(s.Events))
	}
	return n
}

func (o *Faiths) HashTo(w io.Writer) {
	for _, f := range o.Faiths {
		binary.Write(w, binary.LittleEndian, []int32{int32(f.Parent), int32(f.Step), int32(f.Hearth)})
		io.WriteString(w, f.Name+"\n")
	}
	for _, s := range o.Steps {
		w.Write(s.Faith)
		for _, e := range s.Events {
			io.WriteString(w, e.Text+"\n")
		}
	}
}
