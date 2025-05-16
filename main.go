package main

import (
	"container/heap"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func findFastestRoute(inputRequiredStations []StationID) {
	if len(inputRequiredStations) == 0 {
		fmt.Println("No required stations specified.")
		return
	}

	// Build the simplified graph
	simplifiedGraph := buildSimplifiedGraph(inputRequiredStations)

	// Precompute the heuristic distances for A*
	minTravelTimes = precomputeMinTravelTimes(
		simplifiedGraph.CriticalStations,
		simplifiedGraph.Edges,
	)

	// Build target mask & requiredStationIndices
	tempReq := make(map[StationID]struct{})
	for _, s := range inputRequiredStations {
		tempReq[s] = struct{}{}
	}
	requiredStationIndices = make(map[int]struct{})
	targetVisitedMask = 0
	for i, name := range allStationNames {
		if _, ok := tempReq[name]; ok {
			targetVisitedMask |= (1 << uint(i))
			requiredStationIndices[i] = struct{}{}
		}
	}

	// Init PQ & memo
	pq := make(PriorityQueue, 0)
	heap.Init(&pq)
	memo := make(map[MemoKey]MemoValue)

	bestOverallDuration := AbsTime(1<<31 - 1)
	var bestOverallPath []PathSegment

	// Seed initial states from every edge
	for _, edge := range simplifiedGraph.Edges {
		fromIdx, okF := stationNameToIndex[edge.FromStation]
		toIdx, okT := stationNameToIndex[edge.ToStation]
		if !okF || !okT {
			continue
		}
		mask := uint64(0)
		if _, ok := requiredStationIndices[fromIdx]; ok {
			mask |= (1 << uint(fromIdx))
		}
		if _, ok := requiredStationIndices[toIdx]; ok {
			mask |= (1 << uint(toIdx))
		}
		path := []PathSegment{
			{IsStart: true,
				FromStation: edge.FromStation,
				DepartTime:  edge.DepartureTime,
				ArriveTime:  edge.DepartureTime},
			{FromStation: edge.FromStation,
				ToStation:  edge.ToStation,
				LineAbbr:   edge.LineAbbr,
				DepartTime: edge.DepartureTime,
				ArriveTime: edge.ArrivalTime},
		}
		st := &State{
			CurrentTime:       edge.ArrivalTime,
			CurrentStationIdx: toIdx,
			VisitedMask:       mask,
			JourneyStartTime:  edge.DepartureTime,
			Path:              path,
		}
		// A*: assign heuristic
		st.Heuristic = calculateHeuristic(st.CurrentStationIdx, st.VisitedMask)
		heap.Push(&pq, st)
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
		if cur.VisitedMask == targetVisitedMask {
			if g < bestOverallDuration {
				bestOverallDuration = g
				bestOverallPath = cur.Path
				log.Printf("New best! %s (%d segments)",
					FormatDurationHHMM(g), len(cur.Path)-1)
			}
			continue
		}

		curID := allStationNames[cur.CurrentStationIdx]
		now := cur.CurrentTime

		for _, edge := range simplifiedGraph.Edges {
			if edge.FromStation != curID {
				continue
			}

			// Scheduled edges must respect departureTime ≥ now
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

			// same visited‐mask / best‐so‐far pruning as before
			ni := stationNameToIndex[edge.ToStation]
			newMask := cur.VisitedMask
			if _, req := requiredStationIndices[ni]; req {
				newMask |= (1 << uint(ni))
			}
			newG := arrive - cur.JourneyStartTime
			if bestOverallDuration < AbsTime(1<<31-1) && newG >= bestOverallDuration {
				continue
			}
			tb2 := int(arrive%(24*60)) / 10
			key2 := MemoKey{StationIdx: ni, VisitedMask: newMask, TimeRange: tb2}
			if mv, ok := memo[key2]; ok && newG >= mv.MinDurationSoFar {
				continue
			}

			// build the new PathSegment (with "RUN" as LineAbbr)
			np := make([]PathSegment, len(cur.Path))
			copy(np, cur.Path)
			np = append(np, PathSegment{
				FromStation: curID,
				ToStation:   edge.ToStation,
				LineAbbr:    edge.LineAbbr,
				DepartTime:  depart,
				ArriveTime:  arrive,
			})

			// push new state
			ns := &State{
				CurrentTime:       arrive,
				CurrentStationIdx: ni,
				VisitedMask:       newMask,
				JourneyStartTime:  cur.JourneyStartTime,
				Path:              np,
			}
			ns.Heuristic = calculateHeuristic(ni, newMask)
			heap.Push(&pq, ns)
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

	// print result
	if bestOverallPath == nil {
		fmt.Println("No route found.")
		return
	}
	start := bestOverallPath[0].DepartTime
	end := bestOverallPath[len(bestOverallPath)-1].ArriveTime
	fmt.Printf("Total time: %s\n", FormatDurationHHMM(end-start))
	fmt.Println("(Times in h:mm)")
	for i, seg := range bestOverallPath {
		switch {
		case seg.IsStart:
			fmt.Printf("%s; %s\n", seg.DepartTime.FormatHHMM(), seg.FromStation)
		default:
			fmt.Printf("%s > %s; %s > %s (%s)\n",
				seg.DepartTime.FormatHHMM(),
				seg.ArriveTime.FormatHHMM(),
				seg.FromStation, seg.ToStation, seg.LineAbbr)
		}
		if i == len(bestOverallPath)-1 {
			fmt.Printf("%s; %s\n",
				seg.ArriveTime.FormatHHMM(), seg.ToStation)
		}
	}
}

func main() {
	// reset globals
	stationNameToIndex = make(map[StationID]int)
	allStationNames = []StationID{}
	lineSchedules = []Trip{}
	runRoutes = nil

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
	req, err := readRequiredStations(reqFile)
	if err != nil {
		log.Fatalf("read required stations %s: %v", reqFile, err)
	}
	if len(req) == 0 {
		log.Fatalf("no required stations specified in %s", reqFile)
	}
	log.Printf("Required stations: %v", req)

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
	findFastestRoute(req)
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
