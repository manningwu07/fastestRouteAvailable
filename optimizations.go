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
	// var unvisitedRequiredGlobalIndices []int // For MST calculation if needed

	for compactBitPos := range numCompactBits {
		// Check if the bit for this required station is NOT set in the currentCompactMask
		if (currentCompactMask & (uint64(1) << uint(compactBitPos))) == 0 {
			globalIdx := requiredGlobalIndicesList[compactBitPos]
			unvisitedRequiredStationIDs = append(
                unvisitedRequiredStationIDs,
                allStationNames[globalIdx],
            )
			// unvisitedRequiredGlobalIndices = append(unvisitedRequiredGlobalIndices, globalIdx)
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

	mstCost := AbsTime(0)
numUnvisited := len(unvisitedRequiredStationIDs)

if numUnvisited > 0 {
    // --- Start Prim's Algorithm for MST on unvisitedRequiredStationIDs ---
    
    // `key` stores the minimum weight edge to connect a station to the MST.
    // Initialize with "infinity".
    minEdgeWeightToMST := make(map[StationID]AbsTime)
    
    // `inMST` tracks stations already included in the MST.
    inMST := make(map[StationID]bool)
    
    // `parent` can store the MST structure if needed, but for cost, not essential.

    // Convert unvisitedRequiredStationIDs to a map for quick lookups
    unvisitedSet := make(map[StationID]struct{}, numUnvisited)
    for _, id := range unvisitedRequiredStationIDs {
        unvisitedSet[id] = struct{}{}
        minEdgeWeightToMST[id] = AbsTime(1<<31 - 1) // Initialize to "infinity"
    }

    // Start Prim's from the first unvisited required station
    // (or any arbitrary one from unvisitedRequiredStationIDs)
    startNodeMST := unvisitedRequiredStationIDs[0]
    minEdgeWeightToMST[startNodeMST] = 0 // Cost to add the first node is 0

    for count := 0; count < numUnvisited; count++ {
        // Find the station `u` not yet in MST with the minimum edge weight.
        minWeight := AbsTime(1<<31 - 1)
        var u StationID = "" // Current station to add to MST

        for _, stationID := range unvisitedRequiredStationIDs {
            if !inMST[stationID] && minEdgeWeightToMST[stationID] < minWeight {
                minWeight = minEdgeWeightToMST[stationID]
                u = stationID
            }
        }

        if u == "" { // Should not happen if graph is connected
            // Could happen if remaining unvisited stations are disconnected
            // Add a penalty for remaining disconnected nodes
            disconnectedCount := 0
            for _, stationID := range unvisitedRequiredStationIDs {
                if !inMST[stationID] {
                    disconnectedCount++
                }
            }
            mstCost += AbsTime(24 * 60 * disconnectedCount) // Heavy penalty
            break
        }

        inMST[u] = true
        if minEdgeWeightToMST[u] == AbsTime(1<<31 - 1) {
            // This station is unreachable from the current MST component.
            // This implies the graph of unvisited required stations is disconnected.
            // Add a large penalty.
             mstCost += AbsTime(24 * 60) // Penalty for this one node
             continue // Try to connect other components if they exist
        }
        mstCost += minEdgeWeightToMST[u]


        // Update minEdgeWeightToMST for all adjacent stations `v` of `u`
        // "Adjacent" here means all other unvisited required stations.
        if _, uInMinTravel := minTravelTimes[u]; !uInMinTravel {
            // If u itself is not a source in minTravelTimes (shouldn't happen if precomputed correctly for all critical/required)
            continue
        }

        for _, v := range unvisitedRequiredStationIDs {
            if !inMST[v] { // If v is not yet in MST
                if travelTime, connected := minTravelTimes[u][v]; connected {
                    if travelTime < minEdgeWeightToMST[v] {
                        minEdgeWeightToMST[v] = travelTime
                        // If using a PQ that supports DecreaseKey, update it here.
                    }
                }
            }
        }
    }
    // --- End Prim's Algorithm ---
}
return minTimeToFirstUnvisited + mstCost
}