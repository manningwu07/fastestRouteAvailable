package main

import (
	"fmt"
	"log"
	"sort"
)

// graph.go - Replace buildSimplifiedGraph function
func buildSimplifiedGraph(requiredStations []StationID) SimplifiedGraph {
	criticalStations := make(map[StationID]bool)
	
	// Mark required stations as critical
	for _, s := range requiredStations {
		criticalStations[s] = true
	}
	
	// Mark RUN endpoints as critical
	for _, r := range runRoutes {
		criticalStations[r.FromStation] = true
		criticalStations[r.ToStation] = true
	}

	// Canonicalize lines in pairs for split/join detection only
	lineSeen := map[string]bool{}
	lineAbbrs := []string{}
	for _, tr := range lineSchedules {
		if !lineSeen[tr.LineAbbr] {
			lineSeen[tr.LineAbbr] = true
			lineAbbrs = append(lineAbbrs, tr.LineAbbr)
		}
	}
	lineToCanonical := map[string]string{}
	for i := range lineAbbrs {
		lineToCanonical[lineAbbrs[i]] = fmt.Sprintf("LINE_%d", i/2)
	}

	// Build connection maps for split/join detection
	type Conn struct {
		Next map[StationID]map[string]bool
		Prev map[StationID]map[string]bool
	}
	conns := map[StationID]*Conn{}

	addConn := func(a, b StationID, line string, dir string) {
		if conns[a] == nil {
			conns[a] = &Conn{
				Next: map[StationID]map[string]bool{},
				Prev: map[StationID]map[string]bool{},
			}
		}
		if dir == "next" {
			if conns[a].Next[b] == nil {
				conns[a].Next[b] = map[string]bool{}
			}
			conns[a].Next[b][line] = true
		} else {
			if conns[a].Prev[b] == nil {
				conns[a].Prev[b] = map[string]bool{}
			}
			conns[a].Prev[b][line] = true
		}
	}

	// Build connections using canonical line names
	for _, tr := range lineSchedules {
		canon := lineToCanonical[tr.LineAbbr]
		for i := range tr.Stops {
			if i+1 < len(tr.Stops) {
				addConn(tr.Stops[i].Station, tr.Stops[i+1].Station, canon, "next")
			}
			if i > 0 {
				addConn(tr.Stops[i].Station, tr.Stops[i-1].Station, canon, "prev")
			}
		}
	}

	// Detect splits and joins → mark as critical
	for s, c := range conns {
		// Check for splits (one station → multiple next stations on different lines)
		if len(c.Next) > 1 {
			out := map[string]bool{}
			for _, ls := range c.Next {
				for l := range ls {
					out[l] = true
				}
			}
			if len(out) > 1 {
				criticalStations[s] = true
			}
		}
		// Check for joins (multiple prev stations on different lines → one station)
		if len(c.Prev) > 1 {
			in := map[string]bool{}
			for _, ls := range c.Prev {
				for l := range ls {
					in[l] = true
				}
			}
			if len(in) > 1 {
				criticalStations[s] = true
			}
		}
	}

	// Build edges between consecutive critical stops
	adjacencyList := make(map[StationID][]SimplifiedEdge)
	
	for _, tr := range lineSchedules {
		lastIdx := -1
		for i, st := range tr.Stops {
			if criticalStations[st.Station] {
				if lastIdx != -1 {
					from := tr.Stops[lastIdx]
					to := st
					dep := from.Time
					arr := to.Time
					// Only add if different stations and valid timing
					if from.Station != to.Station && arr >= dep {
						adjacencyList[from.Station] = append(adjacencyList[from.Station], SimplifiedEdge{
							FromStation:   from.Station,
							ToStation:     to.Station,
							LineAbbr:      LineAbbr(tr.LineAbbr), // Use ORIGINAL line abbr, not canonical
							Agency: 	  tr.Agency,
							DepartureTime: dep,
							ArrivalTime:   arr,
							TravelTime:    arr - dep,
						})
					}
				}
				lastIdx = i
			}
		}
	}
	
	// Add RUN edges
	for _, r := range runRoutes {
		adjacencyList[r.FromStation] = append(adjacencyList[r.FromStation], SimplifiedEdge{
			FromStation:   r.FromStation,
			ToStation:     r.ToStation,
			LineAbbr:      "RUN",
			Agency:        "RUN",
			DepartureTime: 0,
			ArrivalTime:   0,
			TravelTime:    r.TravelTime,
		})
	}

	log.Printf("Critical stations: %d", len(criticalStations))
	
	// Debug output
	keys := make([]string, 0, len(criticalStations))
	for s := range criticalStations {
		keys = append(keys, string(s))
	}
	sort.Strings(keys)
	for _, k := range keys {
		log.Printf(" - %s", k)
	}
	
	log.Printf("Built adjacency list with %d source stations", len(adjacencyList))

	return SimplifiedGraph{
		Adjacency:    adjacencyList,
		Critical: criticalStations,
	}
}