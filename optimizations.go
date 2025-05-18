package main

import (
	"log"
)

// Beam Search (Take top optimial and prune the rest; trades accuracy for speed + memory/time usage)
var useBeam bool = true
// var useBeam bool = false

const (
	maxBeamWidth   = 10000
	pruneThreshold = 5000
	pruneEveryPops  = 1000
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

// Calculate heuristic estimate for remaining journey time
func calculateHeuristic(currentStationGlobalIdx int, currentCompactMask uint64) AbsTime {
	if numCompactBits == 0 || currentCompactMask == compactTargetMask {
		return 0 // All required stations (if any) have been visited
	}

	currentStationID := allStationNames[currentStationGlobalIdx]

	// 1. Identify unvisited required stations using the compact mask
	var unvisitedRequiredStationIDs []StationID
	var unvisitedRequiredGlobalIndices []int // For MST calculation if needed

	for compactBitPos := 0; compactBitPos < numCompactBits; compactBitPos++ {
		// Check if the bit for this required station is NOT set in the currentCompactMask
		if (currentCompactMask & (uint64(1) << uint(compactBitPos))) == 0 {
			globalIdx := requiredGlobalIndicesList[compactBitPos]
			unvisitedRequiredStationIDs = append(
                unvisitedRequiredStationIDs,
                allStationNames[globalIdx],
            )
			unvisitedRequiredGlobalIndices = append(unvisitedRequiredGlobalIndices, globalIdx)
		}
	}

	if len(unvisitedRequiredStationIDs) == 0 {
		// This case should ideally be caught by currentCompactMask == compactTargetMask,
		// but as a safeguard:
		return 0
	}

	// 2. Minimum time from current station to any unvisited required station
	minTimeToFirstUnvisited := AbsTime(1<<31 - 1)
	foundReachableUnvisited := false
	for _, unvisitedReqID := range unvisitedRequiredStationIDs {
		if _, ok := minTravelTimes[currentStationID]; !ok {
			continue
		}
		if travelTime, ok := minTravelTimes[currentStationID][unvisitedReqID]; ok {
			if travelTime < minTimeToFirstUnvisited {
				minTimeToFirstUnvisited = travelTime
				foundReachableUnvisited = true
			}
		}
	}

	if !foundReachableUnvisited {
		return AbsTime(24 * 60 * numCompactBits) 
	}
    // If minTimeToFirstUnvisited is still max value, it means no path from current to any unvisited.
    if minTimeToFirstUnvisited == AbsTime(1<<31 - 1) {
         return AbsTime(24 * 60 * numCompactBits)
    }


	// 3. MST heuristic for the remaining unvisited required stations
	if len(unvisitedRequiredStationIDs) <= 1 {
		return minTimeToFirstUnvisited
	}

	// Simplified Prim's-like approach for MST cost on unvisitedRequiredStationIDs
	mstCost := AbsTime(0)
	// Need a set of stations included in the MST, starting with one arbitrary unvisited station.
	// The cost is between the unvisited required stations themselves.
	if len(unvisitedRequiredStationIDs) > 0 {
		// `nodesForMST` are the StationIDs of the unvisited required stations
		nodesForMST := make([]StationID, len(unvisitedRequiredStationIDs))
		copy(nodesForMST, unvisitedRequiredStationIDs)

		// visitedInMST tracks stations added to our conceptual MST of *unvisited required stations*
		// visitedInMST := make(map[StationID]bool)
		// Add the "closest" unvisited required station to start building the MST from.
		// Or, more simply, just pick the first one.
        
        // Let's find the unvisited station that is closest to currentStationID to be the "entry point"
        // into the MST of remaining stations. The minTimeToFirstUnvisited is the cost to get to this "entry cloud".
        // Then, we sum the MST of the unvisitedRequiredStationIDs themselves.

		if len(nodesForMST) > 0 {
			// Initialize MST with the first node in nodesForMST
			// This is a simplification; a full Prim/Kruskal is more robust.
            // This greedy MST approximation is what was there before.
            
            // We need a set of nodes for the MST: unvisitedRequiredStationIDs
            mstNodes := make(map[StationID]struct{})
            for _, id := range unvisitedRequiredStationIDs {
                mstNodes[id] = struct{}{}
            }

            if len(mstNodes) > 0 {
                // Start MST from an arbitrary node in the set
                var startNodeMST StationID
                for id := range mstNodes { // get first element
                    startNodeMST = id
                    break
                }

                mstIncluded := make(map[StationID]bool)
                mstIncluded[startNodeMST] = true
                
                for len(mstIncluded) < len(mstNodes) {
                    minEdgeToMST := AbsTime(1<<31 - 1)
                    var nextNodeToInclude StationID
                    foundNextEdge := false

                    for includedNodeID := range mstIncluded {
                        for potentialNextNodeID := range mstNodes {
                            if !mstIncluded[potentialNextNodeID] {
                                if _, ok := minTravelTimes[includedNodeID]; !ok { continue }
                                if travelTime, ok := minTravelTimes[includedNodeID][potentialNextNodeID]; ok {
                                    if travelTime < minEdgeToMST {
                                        minEdgeToMST = travelTime
                                        nextNodeToInclude = potentialNextNodeID
                                        foundNextEdge = true
                                    }
                                }
                            }
                        }
                    }

                    if !foundNextEdge || minEdgeToMST == AbsTime(1<<31-1) {
                        // Cannot connect more nodes to the MST, graph might be partitioned
                        // among remaining required stations. Add a large penalty for each un-added node.
                        mstCost += AbsTime(24 * 60 * (len(mstNodes) - len(mstIncluded)))
                        break
                    }
                    mstCost += minEdgeToMST
                    mstIncluded[nextNodeToInclude] = true
                }
            }
		}
	}
	return minTimeToFirstUnvisited + mstCost
}