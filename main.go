package main

import (
	"container/heap"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func findFastestRoute(inputRequiredStations []StationID, startStationID StationID) {
	if len(inputRequiredStations) == 0 {
		fmt.Println("No required stations specified.")
		return
	}

	// Build the simplified graph
	simplifiedGraph := buildSimplifiedGraph(inputRequiredStations)

	allSimplifiedEdgesForPrecompute := []SimplifiedEdge{}
	for _, edgesFromNode := range simplifiedGraph.AdjacencyList {
		allSimplifiedEdgesForPrecompute = append(allSimplifiedEdgesForPrecompute, edgesFromNode...)
	}

	minTravelTimes = precomputeMinTravelTimes( // This is your OLD precomputeMinTravelTimes
		simplifiedGraph.CriticalStations,
		allSimplifiedEdgesForPrecompute,
	)

	// 1. Identify all unique required stations and get their global indices
	tempReq := make(map[StationID]struct{})
	for _, s := range inputRequiredStations {
		tempReq[s] = struct{}{}
	}

	// This map still maps global index to struct{} for required stations
	// It's useful for quick lookups if a global index is required.
	_requiredStationGlobalIndicesSet := make(map[int]struct{})
	for i, name := range allStationNames {
		if _, ok := tempReq[name]; ok {
			_requiredStationGlobalIndicesSet[i] = struct{}{}
		}
	}

	// 2. Create the compact mapping
	requiredGlobalIndicesList = []int{} // Reset/initialize
	for globalIdx := range _requiredStationGlobalIndicesSet {
		requiredGlobalIndicesList = append(requiredGlobalIndicesList, globalIdx)
	}
	sort.Ints(requiredGlobalIndicesList) // CRITICAL: Sort for consistent bit assignment

	globalIndexToCompactBitPos = make(map[int]int) // Reset/initialize
	for compactBitPos, globalIdx := range requiredGlobalIndicesList {
		globalIndexToCompactBitPos[globalIdx] = compactBitPos
	}

	numCompactBits = len(requiredGlobalIndicesList)
	if numCompactBits == 0 && len(inputRequiredStations) > 0 {
		log.Printf(
			"Warning: No required stations from input list were found in the station data. Input: %v",
			inputRequiredStations,
		)
		// Depending on desired behavior, you might want to exit or handle this.
		// For now, we'll proceed, and compactTargetMask will be 0.
	}

	if numCompactBits > 64 {
		log.Fatalf(
			"FATAL: Number of unique required stations (%d) exceeds 64, compact bitmask will not work.",
			numCompactBits,
		)
		return
	}

	compactTargetMask = 0 // Reset/initialize
	if numCompactBits > 0 {
		compactTargetMask = (uint64(1) << uint(numCompactBits)) - 1
	}

	log.Printf("Number of unique required stations for compact mask: %d", numCompactBits)
	for i, globalIdx := range requiredGlobalIndicesList {
		log.Printf(
			"  CompactBit %2d -> GlobalIdx %3d (%s)",
			i,
			globalIdx,
			allStationNames[globalIdx],
		)
	}
	log.Printf("Compact Target Mask: %0*b", numCompactBits, compactTargetMask)
	// --- END REPLACEMENT OF targetVisitedMask and requiredStationIndices SETUP ---

	startStationIdx, startStationExistsInAll := stationNameToIndex[startStationID]
	if !startStationExistsInAll {
		log.Fatalf("Start station %s not found in stationNameToIndex.", startStationID)
		return
	}

	isStartStationRequiredCompact := false
	var startStationCompactBitPos int = -1
	if cbPos, ok := globalIndexToCompactBitPos[startStationIdx]; ok {
		isStartStationRequiredCompact = true
		startStationCompactBitPos = cbPos
	}

	// onlyStartIsRequired means:
	// 1. There is exactly one required station (numCompactBits == 1)
	// 2. That one required station is the start station.
	onlyStartIsRequired := numCompactBits == 1 && isStartStationRequiredCompact && ((uint64(1) << uint(startStationCompactBitPos)) == compactTargetMask)

	noRequiredStationsAtAll := numCompactBits == 0

	if onlyStartIsRequired || noRequiredStationsAtAll {
		fmt.Println("Total time: 0:00")
		fmt.Println("(Times in h:mm)")
		fmt.Printf("%s; %s\n", AbsTime(0).FormatHHMM(), startStationID)
		fmt.Printf("%s; %s\n", AbsTime(0).FormatHHMM(), startStationID)
		if noRequiredStationsAtAll {
			log.Println("No required stations to visit. Duration is 0.")
		} else {
			log.Println("Start station is the only required station. Duration is 0.")
		}
		return
	}

	// Init PQ & memo
	pq := make(PriorityQueue, 0)
	heap.Init(&pq)
	memo := make(map[MemoKey]MemoValue)

	bestOverallDuration := AbsTime(1<<31 - 1)
	var bestFinalPathSegment *PathSegment

	log.Printf("Seeding initial states from start station: %s (global index %d)", startStationID, startStationIdx)
	if edgesFromStart, ok := simplifiedGraph.AdjacencyList[startStationID]; ok {
		for _, edge := range edgesFromStart {
			toIdx, okT := stationNameToIndex[edge.ToStation]
			if !okT {
				log.Printf("Warning: Dest station %s for edge from %s not in index. Skipping.", edge.ToStation, edge.FromStation)
				continue
			}

			currentCompactMask := uint64(0)
			if cbPos, isReq := globalIndexToCompactBitPos[startStationIdx]; isReq {
				currentCompactMask |= (uint64(1) << uint(cbPos))
			}
			if cbPos, isReq := globalIndexToCompactBitPos[toIdx]; isReq {
				currentCompactMask |= (uint64(1) << uint(cbPos))
			}

			journeyStartTimeForThisPath := edge.DepartureTime
			conceptualStartSeg := &PathSegment{
                IsStart:         true,
                FromStation:     startStationID,
                ToStation:       startStationID, // Stays at start initially
                DepartTime:      journeyStartTimeForThisPath,
                ArriveTime:      journeyStartTimeForThisPath,
                PreviousSegment: nil,
            }

            firstTravelSeg := &PathSegment{
                FromStation:     edge.FromStation, // This is startStationID
                ToStation:       edge.ToStation,
                LineAbbr:        edge.LineAbbr,
                DepartTime:      edge.DepartureTime,
                ArriveTime:      edge.ArrivalTime,
                PreviousSegment: conceptualStartSeg, // Link to conceptual start
            }

			st := &State{
				CurrentTime:       edge.ArrivalTime,
				CurrentStationIdx: toIdx,
				VisitedMask:       currentCompactMask,
				JourneyStartTime:  journeyStartTimeForThisPath,
				CurrentPathSegment: firstTravelSeg,
				PathLength:         1,
			}
			st.Heuristic = calculateHeuristic(st.CurrentStationIdx, st.VisitedMask)
			heap.Push(&pq, st)
		}
	}
	if pq.Len() == 0 {
		log.Printf("No outgoing edges found from start station %s. Cannot find a route.", startStationID)
		fmt.Println("No route found starting from the specified station.")
		return
	}

	processed := 0
	pops := 0
	log.Println("Starting A* time-dependent search...")
	for pq.Len() > 0 {
		cur := heap.Pop(&pq).(*State)
		processed++
		pops++
		if processed%10000 == 0 {
			log.Printf("Processed %d states. PQ size: %d. Best: %s",
				processed, pq.Len(), FormatDurationHHMM(bestOverallDuration))
		}

		g := cur.CurrentTime - cur.JourneyStartTime
		// prune by best
		if bestOverallDuration < AbsTime(1<<31-1) && g >= bestOverallDuration {
			continue
		}

		// time-bucket for memo
		tb := int(cur.CurrentTime%(24*60)) / 10
		key := MemoKey{
			StationIdx:  cur.CurrentStationIdx,
			VisitedMask: cur.VisitedMask,
			TimeRange:   tb,
		}
		if mv, ok := memo[key]; ok {
			if g >= mv.MinDurationSoFar {
				continue
			}
		}
		memo[key] = MemoValue{MinDurationSoFar: g, CurrentTimeAtMinDuration: cur.CurrentTime}

		// goal?
		if cur.VisitedMask == compactTargetMask {
            if g < bestOverallDuration {
                bestOverallDuration = g
                bestFinalPathSegment = cur.CurrentPathSegment // Store the tail of this new best path
                log.Printf("New best! %s. Path ends with segment to %s.", // Path length needs reconstruction
                    FormatDurationHHMM(g), cur.CurrentPathSegment.ToStation)
            }
            continue
        }

		curID := allStationNames[cur.CurrentStationIdx]
		now := cur.CurrentTime
		isFirstHop := (cur.JourneyStartTime < 0)

		if edgesFromCur, ok := simplifiedGraph.AdjacencyList[curID]; ok {
			for _, edge := range edgesFromCur {
				var depart, arrive AbsTime
				if edge.LineAbbr == "RUN" {
					// always available, zero wait
					depart = now
					arrive = now + edge.TravelTime
				} else {
					if edge.DepartureTime < now {
						continue
					}
					depart = edge.DepartureTime
					arrive = edge.ArrivalTime
				}

				js := cur.JourneyStartTime
				if isFirstHop {
					js = depart
				}

				// same visited‐mask / best‐so‐far pruning as before
				nextStationGlobalIdx := stationNameToIndex[edge.ToStation]
				newCompactMask := cur.VisitedMask // Start with current compact mask
				if compactBitPos, isReq := globalIndexToCompactBitPos[nextStationGlobalIdx]; isReq {
					newCompactMask |= (uint64(1) << uint(compactBitPos))
				}
				newG := arrive - cur.JourneyStartTime
				if bestOverallDuration < AbsTime(1<<31-1) && newG >= bestOverallDuration {
					continue
				}
				tb2 := int(arrive%(24*60)) / 10
				key2 := MemoKey{
					StationIdx:  nextStationGlobalIdx,
					VisitedMask: newCompactMask,
					TimeRange:   tb2,
				}
				if mv, ok := memo[key2]; ok && newG >= mv.MinDurationSoFar {
					continue
				}

				// build the new PathSegment (with "RUN" as LineAbbr)
				nextSeg := &PathSegment{
                    FromStation:     curID, // current station
                    ToStation:       edge.ToStation,
                    LineAbbr:        edge.LineAbbr,
                    DepartTime:      depart,
                    ArriveTime:      arrive,
                    PreviousSegment: cur.CurrentPathSegment, // Link to the end of the current path
                }

				// push new state
				ns := &State{
                    CurrentTime:        arrive,
                    CurrentStationIdx:  nextStationGlobalIdx,
                    VisitedMask:        newCompactMask,
                    JourneyStartTime:   js,
                    CurrentPathSegment: nextSeg, 
					PathLength:         cur.PathLength + 1,
                }
				ns.Heuristic = calculateHeuristic(ns.CurrentStationIdx, ns.VisitedMask)
				heap.Push(&pq, ns)
			}
		}

		// Use beam search to keep the queue small
		if useBeam && pops%pruneEveryPops == 0 && pq.Len() > pruneThreshold {
			trimmed := make(PriorityQueue, 0, maxBeamWidth)
			for i := 0; i < maxBeamWidth && pq.Len() > 0; i++ {
				trimmed = append(trimmed, heap.Pop(&pq).(*State))
			}
			pq = trimmed
			heap.Init(&pq)
		}
	}

	if bestFinalPathSegment == nil { // Changed from bestOverallPath == nil
        fmt.Println("No route found.")
        return
    }

    // Reconstruct the best path into a slice for printing
    var reconstructedPath []PathSegment
    pathWalker := bestFinalPathSegment
    for pathWalker != nil {
        // Prepend to get the path in the correct order
        reconstructedPath = append([]PathSegment{*pathWalker}, reconstructedPath...)
        pathWalker = pathWalker.PreviousSegment
    }
    // The `reconstructedPath` now holds the segments from start to end.
    // The very first segment might be your "conceptualStartSeg" if you used it.

    if len(reconstructedPath) == 0 { // Should not happen if bestFinalPathSegment was not nil
        fmt.Println("Error: Path reconstruction failed.")
        return
    }
    
    // Adjust start/end time based on the reconstructed path
    // The first segment in reconstructedPath is the "conceptual start" if you kept it.
    // The actual travel starts from the second segment if so.
    // Or, if conceptualStartSeg.IsStart is true, use its DepartTime.
    // The last segment's ArriveTime is the end.

    var journeyActualStartTime AbsTime
    if reconstructedPath[0].IsStart { // Assuming conceptualStartSeg has IsStart = true
        journeyActualStartTime = reconstructedPath[0].DepartTime
    } else if len(reconstructedPath) > 0 { // Fallback if no IsStart segment
        journeyActualStartTime = reconstructedPath[0].DepartTime
    }


    finalArrivalTime := reconstructedPath[len(reconstructedPath)-1].ArriveTime
    fmt.Printf("Total time: %s\n", FormatDurationHHMM(finalArrivalTime-journeyActualStartTime))
    fmt.Println("(Times in h:mm)")

    for i, seg := range reconstructedPath {
        // If the first segment is the conceptual start, you might want to print it differently
        // or skip it if it just represents being at the start station at departure time.
        if seg.IsStart && seg.FromStation == seg.ToStation { // This is the conceptual start
             fmt.Printf("%s; %s (Journey Begins)\n", seg.DepartTime.FormatHHMM(), seg.FromStation)
        } else {
            // This is an actual travel segment
            fmt.Printf("%s > %s; %s > %s (%s)\n",
                seg.DepartTime.FormatHHMM(),
                seg.ArriveTime.FormatHHMM(),
                seg.FromStation, seg.ToStation, seg.LineAbbr)
        }

        // Print arrival at the final destination station
        if i == len(reconstructedPath)-1 && !(seg.IsStart && seg.FromStation == seg.ToStation) {
             fmt.Printf("%s; %s (Journey Ends)\n",
                seg.ArriveTime.FormatHHMM(), seg.ToStation)
        } else if i == len(reconstructedPath)-1 && (seg.IsStart && seg.FromStation == seg.ToStation && len(reconstructedPath) == 1) {
            // Case: Only the conceptual start segment exists (e.g., onlyStartIsRequired)
            // This case is handled earlier, but as a safeguard for printing:
            fmt.Printf("%s; %s (Journey Ends at Start)\n", seg.ArriveTime.FormatHHMM(), seg.ToStation);
        }
    }
}

func main() {
	// reset globals
	stationNameToIndex = make(map[StationID]int)
	allStationNames = []StationID{}
	lineSchedules = []Trip{}
	runRoutes = nil
	numAllStations = 0

	loadDir("train_schedules", deriveLineAbbrFromName, loadScheduledCSV)
	loadDir("bus_schedules", deriveLineAbbrFromName, loadScheduledCSV)

	if len(lineSchedules) == 0 {
		log.Fatal("no train or bus trips loaded; check your CSV dirs")
	}
	log.Printf("Loaded %d trips from %d stations.",
		len(lineSchedules), len(allStationNames))

	// load running routes (always-available edges)
	var err error
	runRoutes, err = loadRunRoutes("run_routes")
	if err != nil {
		log.Fatalf("failed to load run routes: %v", err)
	}
	log.Printf("Loaded %d running edges", len(runRoutes))

	// read required stations
	reqFile := "required_stations.txt"
	reqStations, startStationID, err := readRequiredStations(reqFile)
	if err != nil {
		log.Fatalf("read required stations file %s: %v", reqFile, err)
	}
	if len(reqStations) == 0 {
		log.Printf("Warning: no required stations specified in %s, but continuing with start station.", reqFile)
		// Or log.Fatalf if required stations are mandatory for your use case
	}
	if _, ok := stationNameToIndex[startStationID]; !ok {
		log.Fatalf("The specified start station '%s' is not a known station.", startStationID)
	}
	log.Printf("Required stations: %v", reqStations)
	log.Printf("Starting station: %s", startStationID)

	for _, r := range runRoutes {
		for _, s := range []StationID{r.FromStation, r.ToStation} {
			if _, exists := stationNameToIndex[s]; !exists {
				stationNameToIndex[s] = numAllStations
				allStationNames = append(allStationNames, s)
				numAllStations++
			}
		}
	}

	start := time.Now()
	findFastestRoute(reqStations, startStationID)
	log.Printf("Elapsed time: %s", time.Since(start))
}

// loadDir loads every .csv in dir via the provided loader
func loadDir(
	dir string,
	abbrFn func(string) string,
	loader func(string, string) error,
) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Printf("skipping directory %q: %v", dir, err)
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".csv") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		abbr := abbrFn(e.Name())
		if err := loader(path, abbr); err != nil {
			log.Printf("error loading %s: %v", path, err)
		}
	}
}
