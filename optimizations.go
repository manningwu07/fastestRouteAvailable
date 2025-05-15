package main

import ( 
	"log"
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
                if minTimesOrMax(result[i][k]) + minTimesOrMax(result[k][j]) < minTimesOrMax(result[i][j]) {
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
        return AbsTime(1<<30) // Use a smaller but still large value to avoid overflow
    }
    return t
}


// Calculate heuristic estimate for remaining journey time
func calculateHeuristic(stationIdx int, visitedMask uint64) AbsTime {
    if visitedMask == targetVisitedMask {
        return 0 // Already visited all required stations
    }
    
    currentStation := allStationNames[stationIdx]
    unvisitedMask := targetVisitedMask &^ visitedMask
    
    // Minimum spanning tree heuristic:
    // 1. Find minimum time from current station to any unvisited required station
    // 2. Find minimum spanning tree of remaining unvisited required stations
    
    // 1. Minimum time to first unvisited station
    minTimeToFirst := AbsTime(1<<31 - 1)
    for i := 0; i < len(allStationNames); i++ {
        if (unvisitedMask & (1 << uint(i))) != 0 {
            target := allStationNames[i]
            if minTravelTimes[currentStation][target] < minTimeToFirst {
                minTimeToFirst = minTravelTimes[currentStation][target]
            }
        }
    }
    
    // If we can't reach any remaining station, return a large value
    if minTimeToFirst == AbsTime(1<<31 - 1) {
        return AbsTime(24 * 60) // One day as penalty
    }
    
    // 2. Get all unvisited required stations
    var unvisitedStations []StationID
    for i := 0; i < len(allStationNames); i++ {
        if (unvisitedMask & (1 << uint(i))) != 0 {
            unvisitedStations = append(unvisitedStations, allStationNames[i])
        }
    }
    
    // 3. Find minimum spanning tree
    // This is a simplification - for few nodes this works fine
    // For more nodes, you'd want to use Prim's or Kruskal's algorithm
    if len(unvisitedStations) <= 1 {
        return minTimeToFirst
    }
    
    // Simple greedy MST approximation
    totalMSTTime := AbsTime(0)
    visited := make(map[StationID]bool)
    visited[unvisitedStations[0]] = true
    
    for len(visited) < len(unvisitedStations) {
        minEdge := AbsTime(1<<31 - 1)
        var nextStation StationID
        
        for src := range visited {
            for _, dst := range unvisitedStations {
                if !visited[dst] && minTravelTimes[src][dst] < minEdge {
                    minEdge = minTravelTimes[src][dst]
                    nextStation = dst
                }
            }
        }
        
        if minEdge == AbsTime(1<<31 - 1) {
            break // No more reachable stations
        }
        
        visited[nextStation] = true
        totalMSTTime += minEdge
    }
    
    return minTimeToFirst + totalMSTTime
}
