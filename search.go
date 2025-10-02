// algo.go
package main

import (
	"container/heap"
	"fmt"
	"log"
	"math/bits"
	// "sync"
)

// Build masks for required (terminus + mandatory)
func buildRequiredMasks(
	terminus []StationID,
	mandatory []StationID,
) {
	log.Printf("=== DEBUG buildRequiredMasks ===")
	log.Printf("Terminus input: %v", terminus)
	log.Printf("Mandatory input: %v", mandatory)

	// compile unique list for bit assignment
	uniq := map[int]bool{}
	for _, s := range append(append([]StationID{}, terminus...), mandatory...) {
		if idx, ok := stationNameToIndex[s]; ok {
			uniq[idx] = true
			log.Printf("  Station %s -> global index %d", s, idx)
		} else {
			log.Printf("  WARNING: Station %s NOT FOUND in stationNameToIndex", s)
		}
	}

	requiredGlobalIndices = requiredGlobalIndices[:0]
	for gi := range uniq {
		requiredGlobalIndices = append(requiredGlobalIndices, gi)
	}
	// sort for deterministic bit order
	sortInts(requiredGlobalIndices)

	log.Printf("Required global indices (sorted): %v", requiredGlobalIndices)

	globalIndexToBit = map[int]int{}
	for bit, gi := range requiredGlobalIndices {
		globalIndexToBit[gi] = bit
		log.Printf("  Bit %d -> GlobalIndex %d (%s)", bit, gi, allStationNames[gi])
	}

	if len(requiredGlobalIndices) > 64 {
		log.Fatalf("too many required stations (>64)")
	}

	requiredMask = 0
	for _, gi := range requiredGlobalIndices {
		requiredMask |= 1 << uint(globalIndexToBit[gi])
	}
	log.Printf("requiredMask: %0*b (%d bits set)", len(requiredGlobalIndices), requiredMask, len(requiredGlobalIndices))

	terminusMask = 0
	seenStations := map[int]bool{}
	for _, s := range terminus {
		if gi, ok := stationNameToIndex[s]; ok {
			if seenStations[gi] {
				continue // already satisfied by another line at same station
			}
			if b, ok2 := globalIndexToBit[gi]; ok2 {
				terminusMask |= 1 << uint(b)
				seenStations[gi] = true
				log.Printf("  Terminus %s: bit %d set", s, b)
			}
		}
	}
	log.Printf("terminusMask: %0*b", len(requiredGlobalIndices), terminusMask)

	mandatoryMask = 0
	for _, s := range mandatory {
		if gi, ok := stationNameToIndex[s]; ok {
			if b, ok2 := globalIndexToBit[gi]; ok2 {
				mandatoryMask |= 1 << uint(b)
				log.Printf("  Mandatory %s: bit %d set", s, b)
			}
		}
	}
	log.Printf("mandatoryMask: %0*b", len(requiredGlobalIndices), mandatoryMask)
}

func sortInts(a []int) {
	if len(a) <= 1 {
		return
	}
	// small inline sort; or use sort.Ints if you prefer
	for i := 0; i < len(a); i++ {
		for j := i + 1; j < len(a); j++ {
			if a[j] < a[i] {
				a[i], a[j] = a[j], a[i]
			}
		}
	}
}

// Pure Dijkstra on the product state space.
// State key for pruning: (stationIdx, visitedMask, lastLine) -> best time we've seen.
// No heuristic, no beam.
func solveForStartTime(start StationID, startTime AbsTime, idx *SchedulesIndex, terminus, mandatory []StationID) (bestDur AbsTime, bestPath *StateEdge, ok bool) {
	log.Printf("=== DEBUG solveForStartTime ===")
	log.Printf("Start: %s, StartTime: %s", start, startTime.FormatHHMM())

	startIdx, okS := stationNameToIndex[start]
	if !okS {
		log.Printf("ERROR: start station %s not found", start)
		return 0, nil, false
	}
	log.Printf("Start index: %d", startIdx)

	// initial visited mask
	initVisited := uint64(0)
	if b, ok := globalIndexToBit[startIdx]; ok {
		initVisited |= 1 << uint(b)
		log.Printf("Initial visited mask: %0*b (bit %d set for start)", len(requiredGlobalIndices), initVisited, b)
	} else {
		log.Printf("WARNING: Start station not in globalIndexToBit map")
		log.Printf("Initial visited mask: 0 (start not required)")
	}

	// prune map
	type key struct {
		StationIdx int
		Visited    uint64
		LastAgency string
	}
	bestSeen := map[key]AbsTime{}

	pq := PriorityQueue{}
	heap.Init(&pq)

	heap.Push(&pq, &State{
		CurrentTime:       startTime,
		CurrentStationIdx: startIdx,
		VisitedMask:       initVisited,
		LastAgency:        "",
		GScore:            0, // elapsed = 0 at start
		Prev:              nil,
	})
	// log.Printf("Seeded initial state. PQ size: %d", pq.Len())

	bestDur = AbsTime(1<<31 - 1)
	var bestEnd *State

	processed := 0
	goalChecks := 0

	for pq.Len() > 0 {
		cur := heap.Pop(&pq).(*State)
		if processed%100000 == 0 {
			log.Printf("Processed %d states | PQ size=%d | BestDur=%s | Mask progress=%d/%d",
				processed,
				pq.Len(),
				FormatDurationHHMM(bestDur),
				bits.OnesCount64(cur.VisitedMask),
				bits.OnesCount64(requiredMask))
		}
		processed++

		// if processed <= 5 || processed%10000 == 0 {
		// 	curStation := allStationNames[cur.CurrentStationIdx]
		// 	log.Printf("Pop #%d: station=%s, time=%s, visited=%0*b, lastLine=%s, elapsed=%s, pqSize=%d",
		// 		processed, curStation, cur.CurrentTime.FormatHHMM(),
		// 		len(requiredGlobalIndices), cur.VisitedMask,
		// 		cur.LastAgency, FormatDurationHHMM(cur.CurrentTime-startTime), pq.Len())
		// }

		elapsed := cur.CurrentTime - startTime
		if elapsed >= bestDur {
			continue
		}

		k := key{cur.CurrentStationIdx, cur.VisitedMask, cur.LastAgency}
		if t, ok := bestSeen[k]; ok && elapsed >= t {
			continue
		}
		bestSeen[k] = elapsed

		// goal condition:
		// 1. All required stations visited
		// 2. All mandatory stations visited
		// 3. Current station is a valid terminus
		requiredMet := (cur.VisitedMask & requiredMask) == requiredMask
		mandatoryMet := (cur.VisitedMask & mandatoryMask) == mandatoryMask

		if requiredMet && mandatoryMet {
			goalChecks++
			if goalChecks <= 10 {
				// log.Printf("=== GOAL CHECK #%d ===", goalChecks)
				// log.Printf("  Station: %s (idx %d)", allStationNames[cur.CurrentStationIdx], cur.CurrentStationIdx)
				// log.Printf("  Visited mask: %0*b", len(requiredGlobalIndices), cur.VisitedMask)
				// log.Printf("  Required mask: %0*b (met: %v)", len(requiredGlobalIndices), requiredMask, requiredMet)
				// log.Printf("  Mandatory mask: %0*b (met: %v)", len(requiredGlobalIndices), mandatoryMask, mandatoryMet)
				// log.Printf("  Terminus mask: %0*b", len(requiredGlobalIndices), terminusMask)
			}

			if b, ok := globalIndexToBit[cur.CurrentStationIdx]; ok {
				isTerminus := (terminusMask & (1 << uint(b))) != 0
				// if goalChecks <= 10 {
				// 	log.Printf("  Current station bit: %d, isTerminus: %v", b, isTerminus)
				// }

				if isTerminus {
					if elapsed < bestDur {
						bestDur = elapsed
						bestEnd = cur
						log.Printf("✓ NEW BEST! Duration: %s at %s",
							FormatDurationHHMM(elapsed), allStationNames[cur.CurrentStationIdx])
					}
				} else if goalChecks <= 10 {
					// log.Printf("  Not at terminus, continuing...")
				}
			} else if goalChecks <= 10 {
				// log.Printf("  Current station not in globalIndexToBit map!")
			}
		}

		curStation := allStationNames[cur.CurrentStationIdx]
		si := idx.PerStation[curStation]
		if si == nil {
			if processed <= 5 {
				// log.Printf("  No schedule index for station %s", curStation)
			}
			continue
		}

		// we are at "curStation" at time "cur.CurrentTime"
		// switching if taking a line != cur.LastAgency and LastLine != ""
		nexts := si.nextDepartures(cur.CurrentTime, cur.LastAgency)

		if processed <= 5 {
			// log.Printf("  Found %d next departures from %s", len(nexts), curStation)
		}

		edgesAdded := 0
		for _, e := range nexts {
			var depart, arrive AbsTime
			if e.LineAbbr == "RUN" {
				depart = cur.CurrentTime
				arrive = depart + e.TravelTime
				if cur.LastAgency != "" && cur.LastAgency != "RUN" {
					arrive += MinTransfer
				}
			} else {
				depart = e.DepartureTime
				if cur.LastAgency != "" && cur.LastAgency != e.Agency {
					if depart < cur.CurrentTime+MinTransfer {
						continue
					}
				}
				arrive = e.ArrivalTime
			}

			toIdx, okT := stationNameToIndex[e.ToStation]
			if !okT {
				continue
			}

			newVisited := cur.VisitedMask
			if b, ok := globalIndexToBit[toIdx]; ok {
				newVisited |= 1 << uint(b)
			}
			newTime := arrive
			newElapsed := newTime - startTime
			if newElapsed >= bestDur {
				continue
			}

			nk := key{toIdx, newVisited, e.Agency}
			if t, ok := bestSeen[nk]; ok && newElapsed >= t {
				continue
			}

			// build simplified edge hop
			simp := &SimplifiedEdge{
				FromStation:   allStationNames[cur.CurrentStationIdx],
				ToStation:     e.ToStation,
				LineAbbr:      e.LineAbbr,
				DepartureTime: depart,
				ArrivalTime:   arrive,
				TravelTime:    arrive - depart,
			}
			edge := &StateEdge{
				Edge: simp,
				Prev: cur.Prev,
			}
			ns := &State{
				CurrentTime:       newTime,
				CurrentStationIdx: toIdx,
				VisitedMask:       newVisited,
				LastAgency:        e.Agency,
				GScore:            newElapsed,
				Prev:              edge,
			}
			heap.Push(&pq, ns)
			edgesAdded++
		}

		if processed <= 5 {
			log.Printf("  Added %d new states to PQ", edgesAdded)
		}
	}

	// log.Printf("=== Search complete ===")
	// log.Printf("Processed: %d states", processed)
	// log.Printf("Goal checks: %d", goalChecks)
	// log.Printf("Best duration: %s", FormatDurationHHMM(bestDur))
	// log.Printf("Best path found: %v", bestEnd != nil)

	if bestEnd == nil {
		log.Printf("ERROR: No valid path found")
		return 0, nil, false
	}

	// rebuild path edges (reverse through Prev)
	var tail *StateEdge
	pathLen := 0
	for e := bestEnd.Prev; e != nil; e = e.Prev {
		copy := *e
		copy.Prev = tail
		tail = &copy
		pathLen++
	}
	log.Printf("Path rebuilt: %d segments", pathLen)
	return bestDur, tail, true
}

type result struct {
	StartTime AbsTime
	Duration  AbsTime
	Path      *StateEdge
	OK        bool
}

func runMultipleStartTimes(
	start StationID,
	startTimes []AbsTime,
	g SimplifiedGraph,
	idx *SchedulesIndex,
	terminus, mandatory []StationID,
	workers int,
) (AbsTime, AbsTime, *StateEdge, bool) {
	log.Printf("=== DEBUG runMultipleStartTimes ===")
	log.Printf("Start times to try: %d", len(startTimes))
	log.Printf("Workers: %d", workers)

	// SINGLE-THREADED MODE FOR DEBUGGING
	log.Printf("Running in SINGLE-THREADED mode for debugging")
	best := AbsTime(1<<31 - 1)
	var bestST AbsTime
	var bestPath *StateEdge
	found := false

	for i, st := range startTimes {
		log.Printf("\n=== Trying start time %d/%d: %s ===", i+1, len(startTimes), st.FormatHHMM())
		dur, path, ok := solveForStartTime(start, st, idx, terminus, mandatory)
		if ok && dur < best {
			best = dur
			bestST = st
			bestPath = path
			found = true
			log.Printf("✓ New best from start time %s: %s", st.FormatHHMM(), FormatDurationHHMM(dur))
		} else if ok {
			log.Printf("  Found route but not better: %s", FormatDurationHHMM(dur))
		} else {
			// log.Printf("  No route found for this start time")
		}
	}

	log.Printf("\n=== All start times tried ===")
	log.Printf("Best start time: %s", bestST.FormatHHMM())
	log.Printf("Best duration: %s", FormatDurationHHMM(best))
	log.Printf("Found: %v", found)

	return bestST, best, bestPath, found

	/* ORIGINAL MULTI-THREADED CODE (commented out for debugging)
	chIn := make(chan AbsTime)
	chOut := make(chan result)
	var wg sync.WaitGroup

	worker := func() {
		defer wg.Done()
		for st := range chIn {
			dur, path, ok := solveForStartTime(start, st, idx, terminus, mandatory)
			chOut <- result{StartTime: st, Duration: dur, Path: path, OK: ok}
		}
	}

	if workers <= 0 {
		workers = 1
	}
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go worker()
	}

	go func() {
		for _, t := range startTimes {
			chIn <- t
		}
		close(chIn)
		wg.Wait()
		close(chOut)
	}()

	best := AbsTime(1<<31 - 1)
	var bestST AbsTime
	var bestPath *StateEdge
	found := false
	for r := range chOut {
		if r.OK && r.Duration < best {
			best = r.Duration
			bestST = r.StartTime
			bestPath = r.Path
			found = true
		}
	}
	return bestST, best, bestPath, found
	*/
}

func printPath(startTime AbsTime, p *StateEdge, total AbsTime) {
	fmt.Printf("Total time: %s\n", FormatDurationHHMM(total))
	fmt.Println("(Times in h:mm)")

	printed := map[string]bool{}
	for e := p; e != nil; e = e.Prev {
		if e.Edge == nil {
			continue
		}
		key := fmt.Sprintf("%s|%s|%s|%d",
			e.Edge.FromStation, e.Edge.ToStation,
			e.Edge.LineAbbr, e.Edge.ArrivalTime)
		if printed[key] {
			continue // skip duplicate hop
		}
		printed[key] = true

		fmt.Printf("%s > %s; %s > %s (%s)\n",
			e.Edge.DepartureTime.FormatHHMM(),
			e.Edge.ArrivalTime.FormatHHMM(),
			e.Edge.FromStation,
			e.Edge.ToStation,
			e.Edge.LineAbbr)
		if e.Prev == nil {
			fmt.Printf("%s; %s (Journey Ends)\n",
				e.Edge.ArrivalTime.FormatHHMM(),
				e.Edge.ToStation)
		}
	}
}
