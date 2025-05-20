package main

import (
	"log"
)

// Beam Search (Take top optimial and prune the rest; trades accuracy for speed + memory/time usage)
var useBeam bool = true

// var useBeam bool = false

const (
	maxBeamWidth   = 10000
	pruneThreshold = 25000
	pruneEveryPops = 1000
)

// A* Optimization
// MinTravelTimes holds the fastest possible travel times between stations
var minTravelTimes map[StationID]map[StationID]AbsTime

// Precompute minimum travel times between all critical stations
func precomputeMinTravelTimes(criticalStations map[StationID]bool, edges []SimplifiedEdge) map[StationID]map[StationID]AbsTime {
	result := make(map[StationID]map[StationID]AbsTime)

	// Initialize with direct connections
	for station := range criticalStations {
		result[station] = make(map[StationID]AbsTime)
		for otherStation := range criticalStations {
			if station == otherStation {
				result[station][otherStation] = 0
			} else {
				result[station][otherStation] = AbsTime(1<<31 - 1) // Very high initial value
			}
		}
	}

	// Add direct edges
	for _, edge := range edges {
		travelTime := edge.ArrivalTime - edge.DepartureTime
		if travelTime < result[edge.FromStation][edge.ToStation] {
			result[edge.FromStation][edge.ToStation] = travelTime
		}
	}

	// Floyd-Warshall algorithm to find shortest paths
	for k := range criticalStations {
		for i := range criticalStations {
			for j := range criticalStations {
				if minTimesOrMax(result[i][k])+minTimesOrMax(result[k][j]) < minTimesOrMax(result[i][j]) {
					result[i][j] = result[i][k] + result[k][j]
				}
			}
		}
	}

	log.Printf("Precomputed minimum travel times between %d critical stations", len(criticalStations))
	return result
}

// Helper function to handle the "infinity" case
func minTimesOrMax(t AbsTime) AbsTime {
	if t == AbsTime(1<<31-1) {
		return AbsTime(1 << 30) // Use a smaller but still large value to avoid overflow
	}
	return t
}

// calculateHeuristic builds an MST over {current} ∪ unvisited termini
// to connect them is via dead-ends.
func calculateHeuristic(
	currentStationGlobalIdx int,
	terminusMask uint64,
	mandatoryMask uint64,
) AbsTime {
	// 1) build list of unvisited required stations
	var reqIDs []StationID
	curID := allStationNames[currentStationGlobalIdx]

	// unvisited termini
	for bit := 0; bit < numCompactBits; bit++ {
		if (terminusMask & (1 << uint(bit))) == 0 {
			gi := requiredGlobalIndicesList[bit]
			reqIDs = append(reqIDs, allStationNames[gi])
		}
	}
	// unvisited mandatory
	for bit := 0; bit < len(mandatoryGlobalIndicesList); bit++ {
		if (mandatoryMask & (1 << uint(bit))) == 0 {
			gi := mandatoryGlobalIndicesList[bit]
			reqIDs = append(reqIDs, allStationNames[gi])
		}
	}
	if len(reqIDs) == 0 {
		// nothing left to force
		return 0
	}

	// 2) run Prim's MST over nodes = { curID } ∪ reqIDs
	const inf = AbsTime(1<<31 - 1)
	nodes := make([]StationID, 0, len(reqIDs)+1)
	nodes = append(nodes, curID)
	nodes = append(nodes, reqIDs...)

	// bestEdge[s] = cheapest edge to connect s into the growing MST
	bestEdge := make(map[StationID]AbsTime, len(nodes))
	inMST := make(map[StationID]bool, len(nodes))
	for _, s := range nodes {
		bestEdge[s] = inf
	}
	bestEdge[curID] = 0

	total := AbsTime(0)
	for i := 0; i < len(nodes); i++ {
		// pick the cheapest next node u
		u, w := StationID(""), inf
		for _, s := range nodes {
			if !inMST[s] && bestEdge[s] < w {
				w, u = bestEdge[s], s
			}
		}
		if u == "" {
			// disconnected remainder: heavy penalty per node
			rem := 0
			for _, s := range nodes {
				if !inMST[s] {
					rem++
				}
			}
			total += AbsTime(24*60) * AbsTime(rem)
			break
		}
		inMST[u] = true
		total += w

		// relax edges u→v for all v∉MST
		if nbrs, ok := minTravelTimes[u]; ok {
			for _, v := range nodes {
				if !inMST[v] {
					if d, ok2 := nbrs[v]; ok2 && d < bestEdge[v] {
						bestEdge[v] = d
					}
				}
			}
		}
	}

	return total
}

var heuristicCache = make(map[struct {
	StationIdx int
	TermMask   uint64
	MandMask   uint64
}]AbsTime)

func getOrCalculateHeuristic(stationIdx int, terminusMask uint64, mandatoryMask uint64) AbsTime {
	key := struct {
		StationIdx int
		TermMask   uint64
		MandMask   uint64
	}{StationIdx: stationIdx, TermMask: terminusMask, MandMask: mandatoryMask}
	if h, found := heuristicCache[key]; found {
		return h
	}
	h := calculateHeuristic(stationIdx, terminusMask, mandatoryMask) // Your current calculateHeuristic logic
	heuristicCache[key] = h
	return h
}
