package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Immutable per-station index of outgoing scheduled edges.
// We freeze per-line schedules into slices (LineBucket) to avoid races
// when goroutines read during multi-start-time runs.
type LineBucket struct {
    Line  LineAbbr
    Agency  string
    DirKey string
    Edges []SimplifiedEdge // sorted by DepartureTime
}

type StationIndex struct {
    Lines []LineBucket
    Run   []SimplifiedEdge // always-available RUN edges
}

type SchedulesIndex struct {
    PerStation map[StationID]*StationIndex
}

func buildSchedulesIndex(g SimplifiedGraph) *SchedulesIndex {
	idx := &SchedulesIndex{
		PerStation: make(map[StationID]*StationIndex),
	}
	 adj := g.Adjacency
    if adj == nil {
        adj = g.Adjacency
    }
    for s, edges := range adj {
		byKey := map[string][]SimplifiedEdge{}
        runs := []SimplifiedEdge{}
        for _, e := range edges {
            if e.LineAbbr == "RUN" {
                runs = append(runs, e)
            } else {
                k := fmt.Sprintf("%s|%s|%s", e.Agency, e.LineAbbr, e.ToStation)
                byKey[k] = append(byKey[k], e)
            }
        }
        // freeze into stable slice of LineBucket
        keys := make([]string, 0, len(byKey))
        for k := range byKey {
            keys = append(keys, k)
        }
        slices.Sort(keys)

        buckets := make([]LineBucket, 0, len(keys))
        for _, k := range keys {
            arr := byKey[k]
            sort.Slice(arr, func(i, j int) bool { return arr[i].DepartureTime < arr[j].DepartureTime })
            
            parts := strings.SplitN(k, "|", 3)
            agency := parts[0]
            lineAbbr := LineAbbr(parts[1])
            buckets = append(buckets, LineBucket{
                Line:   lineAbbr,
                Agency: agency,
                DirKey: k,
                Edges:  arr,
            })
        }
        idx.PerStation[s] = &StationIndex{Lines: buckets, Run: runs}
    }
    return idx
}

// nextDepartures returns, for a station and an arrival time “now”:
// - at most one next departure per (line,direction) bucket
//   Transfer penalty is applied ONLY if taking a different line than lastLine.
func (si *StationIndex) nextDepartures(now AbsTime, lastAgency string) []SimplifiedEdge {
	out := []SimplifiedEdge{}

   for _, bucket := range si.Lines {
        minDep := now
        if lastAgency != "" && lastAgency != bucket.Agency {
            minDep = now + MinTransfer
        }
        edges := bucket.Edges
        i := sort.Search(len(edges), func(i int) bool {
            return edges[i].DepartureTime >= minDep
        })
        if i < len(edges) {
            out = append(out, edges[i])
        }
    }
    for _, e := range si.Run {
        virt := e
        virt.DepartureTime = now
        virt.ArrivalTime = now + e.TravelTime
        out = append(out, virt)
    }
    return out
}