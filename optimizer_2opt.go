package main

import (
	"container/heap" // For the point-to-point A* inside evaluateSequence
	"fmt"
	"log"
	"math"
	"math/rand"
	"sort"
	"time"
)

// Tour represents a sequence of stations, its validity, and total travel time.
type Tour struct {
	Sequence      []StationID   // Ordered list: [Start, Agency1, ..., AgencyN, Terminus]
	TotalDuration AbsTime
	PathSegments  []PathSegment // Detailed path for this tour
	IsValid       bool
}

// findFastestRouteWith2Opt attempts to find a fast route visiting all required stations
// (agency stations) using the 2-Opt heuristic.
func findFastestRouteWith2Opt(
	terminusStationsInput []StationID,
	mandatoryPassThroughStationsInput []StationID,
	startStationID StationID,
	numRestarts int, // How many times to run 2-Opt with different initial tours
	maxIterationsNoImprovement int, // Stop 2-Opt if no improvement after this many full passes
) {
	rand.Seed(time.Now().UnixNano()) // Seed for random initial tours

	log.Println("Starting 2-Opt optimization...")

	// --- Setup (similar to A* findFastestRoute) ---
	isTerminusStationMap := make(map[StationID]bool)
	for _, s := range terminusStationsInput {
		isTerminusStationMap[s] = true
	}
	isMandatoryPassThroughStationMap := make(map[StationID]bool)
	for _, s := range mandatoryPassThroughStationsInput {
		isMandatoryPassThroughStationMap[s] = true
	}

	// Combine all unique stations that need to be visited for mask generation
	allRequiredStationsSet := make(map[StationID]struct{})
	for _, s := range terminusStationsInput {
		allRequiredStationsSet[s] = struct{}{}
	}
	for _, s := range mandatoryPassThroughStationsInput {
		allRequiredStationsSet[s] = struct{}{}
	}
	// This list will be used for building the simplified graph and the bitmask
	inputRequiredStationsForMasking := make([]StationID, 0, len(allRequiredStationsSet))
	for s := range allRequiredStationsSet {
		inputRequiredStationsForMasking = append(inputRequiredStationsForMasking, s)
	}
	// CRITICAL: Sort for consistent bit assignment in the mask
	sort.Slice(inputRequiredStationsForMasking, func(i, j int) bool {
		return inputRequiredStationsForMasking[i] < inputRequiredStationsForMasking[j]
	})

	if len(inputRequiredStationsForMasking) == 0 {
		// This check might need refinement based on whether start station alone is enough
		// or if terminus stations are always required.
		// For now, if onlyStartIsRequired handles the start station being a terminus.
		log.Println("No terminus or mandatory pass-through stations specified that are part of the graph data, or list is empty.")
		// If start station is the only goal and it's a terminus.
		if isTerminusStationMap[startStationID] {
			fmt.Println("Total time: 0:00")
			fmt.Println("(Times in h:mm)")
			fmt.Printf("%s; %s\n", AbsTime(0).FormatHHMM(), startStationID)
			fmt.Printf("%s; %s\n", AbsTime(0).FormatHHMM(), startStationID)
			log.Println("Start station is the only required station and is a terminus. Duration is 0.")
			return
		}
		fmt.Println("No valid route: No required stations to visit or start station is not a terminus in this case.")
		return
	}

	simplifiedGraph := buildSimplifiedGraph(inputRequiredStationsForMasking)

	// 1. Define the set of "core agency stations" to be visited.
	//    These are the stations that will be permuted in the tour.
	//    The tour structure will be [startStationID, ...permuted_core_stations..., end_station_from_core_that_is_terminus]
	coreStationsSet := make(map[StationID]struct{})
	for _, s := range terminusStationsInput {
		coreStationsSet[s] = struct{}{}
	}
	for _, s := range mandatoryPassThroughStationsInput {
		coreStationsSet[s] = struct{}{}
	}

	// Ensure startStationID is considered visited if it's part of the core set,
	// but it's fixed at the beginning of the tour.
	// The actual stations to permute should not include the startStationID.
	stationsToPermute := make([]StationID, 0, len(coreStationsSet))
	for s := range coreStationsSet {
		if s != startStationID {
			stationsToPermute = append(stationsToPermute, s)
		}
	}
	if len(stationsToPermute) == 0 {
		// Handle case: only start station is required, and it must be a terminus.
		if isTerminusStationMap[startStationID] && len(coreStationsSet) <= 1 {
			log.Println("Only start station is required and it's a terminus. 2-Opt not applicable, duration 0.")
			fmt.Println("Total time: 0:00")
			fmt.Println("(Times in h:mm)")
			fmt.Printf("%s; %s (Journey Begins)\n", AbsTime(0).FormatHHMM(), startStationID)
			fmt.Printf("%s; %s (Journey Ends at Start)\n", AbsTime(0).FormatHHMM(), startStationID)
			return
		}
		log.Println("No core stations to permute after excluding start station. Cannot form a tour.")
		fmt.Println("No route found: Not enough distinct required stations for a tour.")
		return
	}
	log.Printf("Number of core stations to permute (excluding start): %d", len(stationsToPermute))

	var bestOverallTour Tour
	bestOverallTour.TotalDuration = AbsTime(math.MaxInt32)
	bestOverallTour.IsValid = false

	// --- 2. Multiple Restarts for 2-Opt ---
	for restart := 0; restart < numRestarts; restart++ {
		log.Printf("2-Opt Restart #%d/%d", restart+1, numRestarts)

		// --- Initial Tour Generation ---
		// Current tour sequence: [startStationID, p1, p2, ..., pk] where p's are from stationsToPermute
		currentTourSequence := generateInitialTour(startStationID, stationsToPermute, isTerminusStationMap)
		if len(currentTourSequence) < 2 { // Need at least start and one other (terminus)
			log.Printf("Restart %d: Initial tour too short, skipping.", restart+1)
			continue
		}

		log.Printf("Restart %d: Initial sequence: %v", restart+1, currentTourSequence)
		currentTour := evaluateSequence(
			currentTourSequence,
			AbsTime(0), // Assuming journey conceptually starts at time 0 for evaluation
			simplifiedGraph, stationNameToIndex, allStationNames,
			isMandatoryPassThroughStationMap, isTerminusStationMap,
		)
		log.Printf("Restart %d: Initial tour evaluation - Valid: %t, Duration: %s", restart+1, currentTour.IsValid, FormatDurationHHMM(currentTour.TotalDuration))

		if !currentTour.IsValid {
			log.Printf("Restart %d: Initial tour is invalid, skipping this restart.", restart+1)
			continue
		}

		// --- 2-Opt Improvement Loop ---
		improvedInPass := true
		iterationsWithoutImprovement := 0
		for improvedInPass && iterationsWithoutImprovement < maxIterationsNoImprovement {
			improvedInPass = false
			log.Printf("Restart %d: Starting 2-Opt pass (current best for this restart: %s)", restart+1, FormatDurationHHMM(currentTour.TotalDuration))

			// Iterate i from 0 to n-3 (for edge (i, i+1))
			// The permutable part of the tour is currentTourSequence[1:]
			// So, actual indices in stationsToPermute equivalent: 0 to len-1
			// If tour is [S0, S1, S2, S3, S4], permutable is [S1,S2,S3,S4] (len=4)
			// i iterates for S1, S2 (0, 1 in permutable part)
			// j iterates for S3, S4 (i+2 ... )
			// Edges are (Si, Si+1) and (Sj, Sj+1) in the full sequence.
			// We operate on indices of currentTourSequence.
			// Start station (index 0) is fixed. Last station must be a terminus.
			// We permute stations between start and end.
			// The elements currentTourSequence[1...n-2] are the ones we can reorder.
			// Let n = len(currentTourSequence)
			// The swappable part is from index 1 to n-2. Length of swappable part m = n-2.
			// If m < 2, no 2-opt possible.

			n := len(currentTour.Sequence)
			if n < 4 { // Need at least [Start, A, B, Terminus] for a 2-opt swap on (A,B)
				break // Not enough stations to perform 2-Opt
			}

			for i := 1; i < n-2; i++ { // First edge is (seq[i], seq[i+1])
				for j := i + 1; j < n-1; j++ { // Second edge is (seq[j], seq[j+1])
					// Ensure j is not adjacent to i to make a valid 2-opt
					// (i, i+1) and (j, j+1). If j = i+1, edges are adjacent.
					// This is implicitly handled by j starting at i+1.
					// The actual edges are (seq[i], seq[i+1]) and (seq[j], seq[j+1])
					// We are swapping to (seq[i], seq[j]) and (seq[i+1], seq[j+1])
					// by reversing seq[i+1...j]

					if j == i+1 && (j+1 >= n) { // Avoids swapping with a non-existent next edge if j is the second to last
						continue
					}


					newSequence := make([]StationID, n)
					copy(newSequence, currentTour.Sequence)

					// Perform the 2-Opt swap: reverse segment from i+1 to j
					left, right := i+1, j
					for left < right {
						newSequence[left], newSequence[right] = newSequence[right], newSequence[left]
						left++
						right--
					}
					// Resulting sequence: S_0 ... S_i -- S_j -- S_{j-1} ... -- S_{i+1} -- S_{j+1} ... S_n-1

					// The last station in newSequence MUST be a terminus.
					// This is implicitly handled if the original sequence's end was a terminus
					// and it wasn't part of the reversed segment's ends.
					// If the terminus was S_j and it moved, or S_{i+1} and it moved, this needs care.
					// For simplicity, 2-Opt usually operates on a cycle where start=end,
					// or on a path where start/end are fixed.
					// Here, start is fixed. The last element of `stationsToPermute` (when ordered)
					// must be a terminus. Our `generateInitialTour` should ensure this.
					// The 2-opt swap only reorders intermediate stations.

					neighborTour := evaluateSequence(
						newSequence, AbsTime(0),
						simplifiedGraph, stationNameToIndex, allStationNames,
						isMandatoryPassThroughStationMap, isTerminusStationMap,
					)

					if neighborTour.IsValid && neighborTour.TotalDuration < currentTour.TotalDuration {
						// log.Printf("Restart %d: Found 2-Opt improvement: %s -> %s", restart+1, FormatDurationHHMM(currentTour.TotalDuration), FormatDurationHHMM(neighborTour.TotalDuration))
						// log.Printf("Old sequence: %v", currentTour.Sequence)
						// log.Printf("New sequence: %v", newSequence)
						currentTour = neighborTour
						improvedInPass = true
						iterationsWithoutImprovement = 0 // Reset counter
					}
				}
			}
			if !improvedInPass {
				iterationsWithoutImprovement++
			}
		} // End 2-Opt improvement loop for this restart

		if currentTour.IsValid && currentTour.TotalDuration < bestOverallTour.TotalDuration {
			log.Printf("Found new best overall tour from restart %d: %s", restart+1, FormatDurationHHMM(currentTour.TotalDuration))
			bestOverallTour = currentTour
		}
	} // End restarts loop

	// --- 4. Output Best Tour Found ---
	if bestOverallTour.IsValid {
		log.Printf("Best 2-Opt tour found: Duration %s", FormatDurationHHMM(bestOverallTour.TotalDuration))
		fmt.Printf("Total time: %s\n", FormatDurationHHMM(bestOverallTour.TotalDuration))
		fmt.Println("(Times in h:mm)")
		printPathSegments(bestOverallTour.PathSegments) // You'll need a similar print function
	} else {
		log.Println("2-Opt: No valid route found after all restarts.")
		fmt.Println("No route found.")
	}
}

// generateInitialTour creates an initial sequence of stations for 2-Opt.
// Strategy: Start with startStationID, then greedily add unvisited core stations,
// ensuring the last station added from the core set is a terminus.
// If no core station is a terminus, this strategy might fail or need refinement.
func generateInitialTour(
	startStation StationID,
	stationsToPermute []StationID, // Core stations excluding start
	isTerminusStationMap map[StationID]bool,
) []StationID {
	if len(stationsToPermute) == 0 {
		if isTerminusStationMap[startStation] {
			return []StationID{startStation}
		}
		return nil // Cannot form a valid tour
	}

	// Try to ensure the tour ends with a terminus from the permutable set.
	// This is a simple greedy approach; more sophisticated ones exist.
	// For 2-Opt, we often just need *a* valid starting permutation.
	// A common approach is a random shuffle of stationsToPermute, then ensure end is terminus.

	permuted := make([]StationID, len(stationsToPermute))
	copy(permuted, stationsToPermute)
	rand.Shuffle(len(permuted), func(i, j int) { permuted[i], permuted[j] = permuted[j], permuted[i] })

	// Try to place a terminus station at the end of the permuted list
	// This is a bit naive; a better way would be to ensure the last *selected* station in a greedy build is a terminus.
	// For now, let's ensure the last element of the permuted list is a terminus if possible.
	foundTerminusForEnd := false
	for i, s := range permuted {
		if isTerminusStationMap[s] {
			// Swap it to the end of the permuted list
			permuted[i], permuted[len(permuted)-1] = permuted[len(permuted)-1], permuted[i]
			foundTerminusForEnd = true
			break
		}
	}

	if !foundTerminusForEnd {
		// If no station in stationsToPermute is a terminus, this initial tour might be invalid
		// according to the evaluateSequence check later.
		// This indicates a potential issue with input or problem formulation if all core stations must be visited
		// AND the tour must end at one of them, but none of them are termini.
		// For now, we proceed; evaluateSequence will determine validity.
		log.Printf("Warning: Could not ensure initial tour ends with a terminus from the permutable set. Last permuted: %s", permuted[len(permuted)-1])
	}


	initialTour := []StationID{startStation}
	initialTour = append(initialTour, permuted...)

	// Final check: if the very last station is not a terminus, the tour is likely invalid.
	// evaluateSequence should ultimately determine this.
	if !isTerminusStationMap[initialTour[len(initialTour)-1]] {
		log.Printf("Warning: Generated initial tour does not end in a designated terminus station: %v", initialTour)
        // This tour will likely be marked invalid by evaluateSequence.
        // A more robust initial tour generator might be needed if this is common.
	}

	return initialTour
}

// evaluateSequence calculates the total travel time for an ORDERED sequence of stations.
// This is the most complex new piece. It simulates the journey leg by leg.
func evaluateSequence(
	sequence []StationID,
	journeyStartTime AbsTime, // The conceptual start time of the entire journey
	sg SimplifiedGraph,
	sNameToIdx map[StationID]int,
	allStationNames []StationID, // For global index lookups if needed by sub-pathfinder
	isMandatoryPassThroughMap map[StationID]bool,
	isTerminusMap map[StationID]bool,
) Tour {
	tour := Tour{Sequence: sequence, IsValid: false, TotalDuration: AbsTime(math.MaxInt32)}
	if len(sequence) < 2 {
		return tour // Not a valid sequence to evaluate
	}

	// The last station in the sequence MUST be a terminus for the tour to be valid.
	if !isTerminusMap[sequence[len(sequence)-1]] {
		// log.Printf("EvaluateSequence: Tour invalid - last station %s is not a terminus.", sequence[len(sequence)-1])
		return tour // Invalid tour as it doesn't end at a terminus
	}


	var currentPathSegments []PathSegment
	currentTime := journeyStartTime // This will be updated after each leg
	var actualJourneyStartTime AbsTime = -1 // Will be set by the first actual departure

	// Conceptual start segment for the first leg's "PreviousSegment"
	// This helps the no-backtrack rule for the very first travel segment if start is mandatory.
	var prevPathSegForNextLeg *PathSegment = &PathSegment{
		IsStart:     true,
		FromStation: sequence[0],
		ToStation:   sequence[0],
		DepartTime:  journeyStartTime, // Conceptual
		ArriveTime:  journeyStartTime,  // Conceptual
	}


	for i := 0; i < len(sequence)-1; i++ {
		fromStationID := sequence[i]
		toStationID := sequence[i+1]

		// Call a point-to-point pathfinder
		// This pathfinder needs to respect time-dependency and no-backtrack rules.
		_, legSegments, legArrivalTime, legIsValid := findPathBetweenTwoStations(
			fromStationID, toStationID, currentTime,
			sg, sNameToIdx, allStationNames, isMandatoryPassThroughMap,
			prevPathSegForNextLeg, // Pass the previous segment for backtracking check
		)

		if !legIsValid {
			// log.Printf("EvaluateSequence: Leg %s -> %s invalid.", fromStationID, toStationID)
			return tour // Tour is invalid if any leg is impossible
		}

		if actualJourneyStartTime < 0 && len(legSegments) > 0 {
			actualJourneyStartTime = legSegments[0].DepartTime
		}
		
		currentPathSegments = append(currentPathSegments, legSegments...)
		currentTime = legArrivalTime // Update current time for the start of the next leg

		if len(legSegments) > 0 {
			prevPathSegForNextLeg = &legSegments[len(legSegments)-1]
		} else { // Should not happen if legIsValid is true and legDuration > 0
			// Create a conceptual "stay" segment if duration was 0 (e.g. same station)
			prevPathSegForNextLeg = &PathSegment{
				FromStation: toStationID, // Arrived at toStationID
				ToStation:   toStationID,
				DepartTime:  currentTime,
				ArriveTime:  currentTime,
				PreviousSegment: prevPathSegForNextLeg,
			}
		}
	}

	if actualJourneyStartTime < 0 && len(currentPathSegments) > 0 { // Should have been set
	    actualJourneyStartTime = currentPathSegments[0].DepartTime
	} else if actualJourneyStartTime < 0 {
	    actualJourneyStartTime = 0 // Default if no travel
	}


	tour.IsValid = true
	tour.PathSegments = currentPathSegments
	if len(currentPathSegments) > 0 {
		finalArrivalTime := currentPathSegments[len(currentPathSegments)-1].ArriveTime
		tour.TotalDuration = finalArrivalTime - actualJourneyStartTime
	} else if len(sequence) == 1 && isTerminusMap[sequence[0]] { // Special case: tour of 1 station if it's a terminus
	    tour.TotalDuration = 0
		// Add a conceptual segment for printing
		tour.PathSegments = append(tour.PathSegments, PathSegment{
			IsStart: true, FromStation: sequence[0], ToStation: sequence[0],
			DepartTime: 0, ArriveTime: 0,
		})
	} else {
		tour.TotalDuration = 0 // Or handle as invalid if sequence was > 1 but no segments
	}

	return tour
}


// findPathBetweenTwoStations finds the fastest path from fromStationID to toStationID
// starting at or after 'startTime', respecting constraints.
// This is a simplified A* or Dijkstra for a point-to-point query.
// It does NOT use the global TSP bitmask.
// `prevSegForConstraint` is the segment *leading into* fromStationID, used for the no-backtrack rule.
func findPathBetweenTwoStations(
	fromStationID StationID,
	toStationID StationID,
	departureAfterTime AbsTime,
	sg SimplifiedGraph,
	sNameToIdx map[StationID]int,
	allStationNamesList []StationID, // Renamed to avoid conflict
	isMandatoryPassThroughMap map[StationID]bool,
	prevSegForConstraint *PathSegment,
) (duration AbsTime, segments []PathSegment, arrivalTime AbsTime, isValid bool) {

	fromIdx, fromExists := sNameToIdx[fromStationID]
	toIdx, toExists := sNameToIdx[toStationID]

	if !fromExists || !toExists {
		return 0, nil, 0, false
	}

	if fromStationID == toStationID { // Already at the destination
		return 0, []PathSegment{ // Return a "stay" segment
            // This segment might need more careful construction if it's to be part of a larger path
            // For now, let's assume 0 duration means no actual travel segments needed for this leg.
            // Or, the caller (evaluateSequence) handles this.
            // Let's return an empty segment list and 0 duration.
            // evaluateSequence will then just move to the next leg with currentTime unchanged.
        }, departureAfterTime, true
	}

	pqP2P := make(PriorityQueueP2P, 0)
	heap.Init(&pqP2P)

	// Memoization for this point-to-point search: map[stationIdx_timeBucket]minTime
	// Key: stationGlobalIndex, Value: earliest arrival time at that station for this leg
	memoP2P := make(map[int]AbsTime)


    // Initial seeding:
    // We need to find the first actual edge departure from fromStationID
    // This is tricky because the conceptual prevSegForConstraint might be for fromStationID itself.
    
    // The conceptual "start" of this leg is at fromStationID at departureAfterTime.
    // The first *actual* travel will be an edge from fromStationID.
    
    // Path reconstruction for this leg will start from the first actual travel segment.
    // The `prevSegForConstraint` is about the arrival *into* fromStationID for the *overall tour*.

	initialP2PState := &P2PState{
		CurrentTime:       departureAfterTime, // We must depart *at or after* this time
		CurrentStationIdx: fromIdx,
		PathSoFar:         nil, // Path for this leg starts empty
		JourneyLegStartTime: -1, // Will be set by the first actual departure of this leg
	}
    heap.Push(&pqP2P, initialP2PState)
    memoP2P[fromIdx] = departureAfterTime // Or a very low value if we consider path cost

	bestArrivalTimeAtDest := AbsTime(math.MaxInt32)
	var bestPathToDest []PathSegment
    var bestJourneyLegStartTime AbsTime = -1


	for pqP2P.Len() > 0 {
		curP2P := heap.Pop(&pqP2P).(*P2PState)

		// If already found a better or equal path to this station at this time (or earlier)
        // This memo is for *arrival time*, not duration from leg start.
		if memoTime, ok := memoP2P[curP2P.CurrentStationIdx]; ok && curP2P.CurrentTime >= memoTime && len(curP2P.PathSoFar) > 0 { // len check to ensure not initial state
			continue
		}
        if len(curP2P.PathSoFar) > 0 { // Don't update memo for initial state before any travel
		    memoP2P[curP2P.CurrentStationIdx] = curP2P.CurrentTime
        }


		if curP2P.CurrentStationIdx == toIdx { // Reached destination for this leg
			if curP2P.CurrentTime < bestArrivalTimeAtDest {
				bestArrivalTimeAtDest = curP2P.CurrentTime
				bestPathToDest = curP2P.PathSoFar
                bestJourneyLegStartTime = curP2P.JourneyLegStartTime
			}
			continue // Found a path, but keep searching for better ones if PQ allows
		}

        // Pruning if current path is already worse than best found to destination
        if bestArrivalTimeAtDest < AbsTime(math.MaxInt32) && curP2P.CurrentTime >= bestArrivalTimeAtDest {
            continue
        }


		currentStationName := allStationNamesList[curP2P.CurrentStationIdx]
		edgesFromCurrent, ok := sg.AdjacencyList[currentStationName]
		if !ok {
			continue
		}

		for _, edge := range edgesFromCurrent {
			// --- Backtracking prevention for mandatory pass-through stations ---
			// This check applies if currentStationName (which is edge.FromStation) is mandatory
			// AND we are trying to go back to where prevSegForConstraint came from.
			if isMandatoryPassThroughMap[currentStationName] &&
				prevSegForConstraint != nil &&
				!prevSegForConstraint.IsStart &&
				edge.ToStation == prevSegForConstraint.FromStation && // Going back to overall tour's previous station
				edge.LineAbbr != "RUN" {
				// log.Printf("P2P: Preventing backtrack at mandatory %s to %s (came from %s). Edge line: %s", currentStationName, edge.ToStation, prevSegForConstraint.FromStation, edge.LineAbbr)
				continue
			}

			var departTime, arriveTimeLeg AbsTime
			if edge.LineAbbr == "RUN" {
				// RUN edges can be taken immediately if current station is the start of the leg
                // or after arriving from a previous scheduled service.
                // The `curP2P.CurrentTime` is the arrival time at `currentStationName`
                // or `departureAfterTime` if `currentStationName` is `fromStationID` (start of leg).
				departTime = curP2P.CurrentTime
				arriveTimeLeg = departTime + edge.TravelTime
			} else { // Scheduled edge
				if edge.DepartureTime < curP2P.CurrentTime { // Missed this specific scheduled service
					continue
				}
				departTime = edge.DepartureTime
				arriveTimeLeg = edge.ArrivalTime
			}

            // If this is the first actual travel segment of the leg
            currentLegStartTime := curP2P.JourneyLegStartTime
            if currentLegStartTime < 0 {
                currentLegStartTime = departTime
            }


			nextStationIdx, _ := sNameToIdx[edge.ToStation]
			newPathSoFar := make([]PathSegment, len(curP2P.PathSoFar))
			copy(newPathSoFar, curP2P.PathSoFar)
			
            // Construct the PreviousSegment for this new segment
            var prevSegForThisNewEdge *PathSegment
            if len(newPathSoFar) > 0 {
                prevSegForThisNewEdge = &newPathSoFar[len(newPathSoFar)-1]
            } else { // This is the first segment of the leg
                // Create a conceptual segment representing arrival at fromStationID
                prevSegForThisNewEdge = &PathSegment{
                    FromStation: fromStationID,
                    ToStation:   fromStationID,
                    ArriveTime:  departureAfterTime, // Time we were ready to depart fromStationID
                    DepartTime:  departureAfterTime,
                    IsStart:     true, // Indicates it's a conceptual start for this leg
                }
            }


			newSeg := PathSegment{
				FromStation:     currentStationName,
				ToStation:       edge.ToStation,
				LineAbbr:        edge.LineAbbr,
				DepartTime:      departTime,
				ArriveTime:      arriveTimeLeg,
				PreviousSegment: prevSegForThisNewEdge, // Link within the leg
			}
			newPathSoFar = append(newPathSoFar, newSeg)

			heap.Push(&pqP2P, &P2PState{
				CurrentTime:       arriveTimeLeg,
				CurrentStationIdx: nextStationIdx,
				PathSoFar:         newPathSoFar,
                JourneyLegStartTime: currentLegStartTime,
			})
		}
	}

	if bestArrivalTimeAtDest < AbsTime(math.MaxInt32) {
        if bestJourneyLegStartTime < 0 && len(bestPathToDest) > 0 { // Should be set if path found
            bestJourneyLegStartTime = bestPathToDest[0].DepartTime
        } else if bestJourneyLegStartTime < 0 {
             bestJourneyLegStartTime = departureAfterTime // Fallback
        }
		return bestArrivalTimeAtDest - bestJourneyLegStartTime, bestPathToDest, bestArrivalTimeAtDest, true
	}

	return 0, nil, 0, false
}


// PriorityQueue for P2PState (sorts by CurrentTime - earliest arrival)
type P2PState struct {
	CurrentTime       AbsTime
	CurrentStationIdx int
	PathSoFar         []PathSegment
	JourneyLegStartTime AbsTime
	IndexInPQ         int
}

type PriorityQueueP2P []*P2PState
func (pq PriorityQueueP2P) Len() int { return len(pq) }
func (pq PriorityQueueP2P) Less(i, j int) bool {
	// Prefer earlier arrival time
	if pq[i].CurrentTime != pq[j].CurrentTime {
		return pq[i].CurrentTime < pq[j].CurrentTime
	}
	// Tie-break by shorter path length for this leg
	return len(pq[i].PathSoFar) < len(pq[j].PathSoFar)
}
func (pq PriorityQueueP2P) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].IndexInPQ = i
	pq[j].IndexInPQ = j
}
func (pq *PriorityQueueP2P) Push(x interface{}) {
	item := x.(*P2PState)
	item.IndexInPQ = len(*pq)
	*pq = append(*pq, item)
}
func (pq *PriorityQueueP2P) Pop() interface{} {
	old := *pq
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.IndexInPQ = -1
	*pq = old[0 : n-1]
	return item
}

// printPathSegments is a helper to display the tour
func printPathSegments(segments []PathSegment) {
	if len(segments) == 0 {
		fmt.Println("No segments in path.")
		return
	}
    // Assuming the first segment's DepartTime is the actual journey start for this evaluated sequence
    journeyActualStartTime := segments[0].DepartTime
    finalArrivalTime := segments[len(segments)-1].ArriveTime
    // This duration was already calculated by evaluateSequence, but good for consistency.
    fmt.Printf("Total time (from printPathSegments): %s\n", FormatDurationHHMM(finalArrivalTime-journeyActualStartTime))

	// The first segment in the list is the actual first travel step.
	// The "Journey Begins" printout should be handled by the caller (findFastestRouteWith2Opt)
	// based on the overall tour's start station and first segment's departure.

	for i, seg := range segments {
		if i == 0 { // Print the journey start based on the first segment
			fmt.Printf("%s; %s (Journey Leg Begins)\n", seg.DepartTime.FormatHHMM(), seg.FromStation)
		}
		fmt.Printf("%s > %s; %s > %s (%s)\n",
			seg.DepartTime.FormatHHMM(),
			seg.ArriveTime.FormatHHMM(),
			seg.FromStation, seg.ToStation, seg.LineAbbr)

		// Print arrival at the final destination station of the whole tour
		if i == len(segments)-1 {
			fmt.Printf("%s; %s (Journey Leg Ends)\n",
				seg.ArriveTime.FormatHHMM(), seg.ToStation)
		}
	}
}
