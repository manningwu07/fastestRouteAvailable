package main

import (
	"slices"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func loadDir(dir string, abbrFn func(string) string,
	loader func(string, string) error,
) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		log.Printf("skip dir %s: %v", dir, err)
		return
	}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".csv") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		abbr := abbrFn(e.Name())
		if err := loader(path, abbr); err != nil {
			log.Printf("load %s: %v", path, err)
		}
	}
}

func main() {
	stationNameToIndex = map[StationID]int{}
	allStationNames = []StationID{}
	lineSchedules = []Trip{}
	runRoutes = nil
	numAllStations = 0

	var flagEarliest = flag.String("earliest", "06:00 AM", "Earliest allowed start time")
	var flagLatest = flag.String("latest", "11:59 PM", "Latest allowed finish time")
	flag.Parse()

	earliestStartMins, err := parseClock(*flagEarliest)
	if err != nil {
		log.Fatalf("Invalid --earliest time: %v", err)
	}
	latestFinishMins, err := parseClock(*flagLatest)
	if err != nil {
		log.Fatalf("Invalid --latest time: %v", err)
	}
	earliestStart := AbsTime(earliestStartMins)
	latestFinish  := AbsTime(latestFinishMins)

	loadDir("train_schedules", deriveLineAbbrFromName, loadScheduledCSV)
	loadDir("bus_schedules", deriveLineAbbrFromName, loadScheduledCSV)

	if len(lineSchedules) == 0 {
		log.Fatal("no trips loaded")
	}
	log.Printf("Loaded %d trips, %d stations", len(lineSchedules),
		len(allStationNames))

	
	runRoutes, err = loadRunRoutes("run_routes")
	if err != nil {
		log.Fatalf("load run routes: %v", err)
	}
	log.Printf("Loaded %d RUN edges", len(runRoutes))

	terminus, mandatory, start, err := readRequiredStations("required_stations.txt")
	log.Printf("Terminus stations: %v", terminus)
	log.Printf("Mandatory pass-through stations: %v", mandatory)
	log.Printf("Starting station: %s", start)
	// DEBUG: Check if these stations exist in our data
	log.Printf("=== DEBUG: Checking station existence ===")
	for _, s := range terminus {
		if idx, ok := stationNameToIndex[s]; ok {
			log.Printf("✓ Terminus station %s found (index %d)", s, idx)
		} else {
			log.Printf("✗ Terminus station %s NOT FOUND in data", s)
		}
	}
	for _, s := range mandatory {
		if idx, ok := stationNameToIndex[s]; ok {
			log.Printf("✓ Mandatory station %s found (index %d)", s, idx)
		} else {
			log.Printf("✗ Mandatory station %s NOT FOUND in data", s)
		}
	}
	if idx, ok := stationNameToIndex[start]; ok {
		log.Printf("✓ Start station %s found (index %d)", start, idx)
	} else {
		log.Printf("✗ Start station %s NOT FOUND in data", start)
	}

	if err != nil {
		log.Fatalf("read required_stations: %v", err)
	}
	if _, ok := stationNameToIndex[start]; !ok {
		log.Fatalf("unknown start station %s", start)
	}
	// ensure run endpoints also in station index
	for _, r := range runRoutes {
		for _, s := range []StationID{r.FromStation, r.ToStation} {
			if _, ok := stationNameToIndex[s]; !ok {
				stationNameToIndex[s] = numAllStations
				allStationNames = append(allStationNames, s)
				numAllStations++
			}
		}
	}

	reqSet := append([]StationID{}, terminus...)
	reqSet = append(reqSet, mandatory...)
	g := buildSimplifiedGraph(reqSet)
	index := buildSchedulesIndex(g)

	log.Printf("=== DEBUG: Simplified Graph Critical Stations ===")
	for _, req := range terminus {
		if g.Critical[req] {
			log.Printf("✓ Terminus %s is critical", req)
		} else {
			log.Printf("✗ Terminus %s is NOT critical (MISSING FROM GRAPH!)", req)
		}
	}
	for _, req := range mandatory {
		if g.Critical[req] {
			log.Printf("✓ Mandatory %s is critical", req)
		} else {
			log.Printf("✗ Mandatory %s is NOT critical (MISSING FROM GRAPH!)", req)
		}
	}
	
	log.Printf("=== DEBUG: Edges FROM Start Station ===")
	if edges, ok := g.Adjacency[start]; ok {
		log.Printf("Start station %s has %d edges:", start, len(edges))
		for i, e := range edges {
			log.Printf("  [%d] %s -> %s via %s (dep:%s arr:%s)", 
				i, e.FromStation, e.ToStation, e.LineAbbr,
				e.DepartureTime.FormatHHMM(), e.ArrivalTime.FormatHHMM())
		}
	} else {
		log.Printf("✗ Start station %s has NO edges in simplified graph!", start)
	}
	
	log.Printf("=== DEBUG: Edges TO Required Stations ===")
	for _, req := range append(terminus, mandatory...) {
		incomingCount := 0
		for src, edges := range g.Adjacency {
			for _, e := range edges {
				if e.ToStation == req {
					incomingCount++
					if incomingCount <= 3 {
						log.Printf("  Edge to %s: %s -> %s via %s", 
							req, src, e.ToStation, e.LineAbbr)
					}
				}
			}
		}
		if incomingCount == 0 {
			log.Printf("✗ %s has NO incoming edges (unreachable!)", req)
		} else {
			log.Printf("✓ %s has %d incoming edges", req, incomingCount)
		}
	}

	// Precompute masks once globally
	buildRequiredMasks(terminus, mandatory)

	// Start times = actual departures at start station, filtered by --earliest
	startTimes := []AbsTime{}
	if si, ok := index.PerStation[start]; ok {
		for _, bucket := range si.Lines {
			for _, e := range bucket.Edges {
				if e.FromStation == start && e.DepartureTime >= earliestStart {
					startTimes = append(startTimes, e.DepartureTime)
				}
			}
		}
		if len(si.Run) > 0 {
			// treat RUN start as valid at earliestStart
			startTimes = append(startTimes, earliestStart)
		}
	}
	slices.Sort(startTimes)

	if len(startTimes) == 0 {
        log.Printf("No start departures found at %s on/after %s. Check --earliest clamp, start station spelling, and schedules.",
            start, earliestStart.FormatHHMM())
        // If you want to fallback to trying every 5 minutes (snapping to next departure),
        // uncomment this block:
        // for t := int(earliestStart); t < 24*60; t += 5 {
        //     startTimes = append(startTimes, AbsTime(t))
        // }
        if len(startTimes) == 0 {
            fmt.Println("No route found.")
            return
        }
    }

	startWall := time.Now()
	stBest, durBest, pathBest, ok := runMultipleStartTimes(
		start, startTimes, g, index, terminus, mandatory, 6,
	)
	elapsed := time.Since(startWall)

	if !ok {
		fmt.Println("No route found.")
		return
	}

	// Check latest finish = disqualify if arr > latestFinish
	endTime := stBest + durBest
	if endTime > latestFinish {
		fmt.Printf("Best candidate ends at %s (after --latest %s), disqualified.\n",
			endTime.FormatHHMM(), latestFinish.FormatHHMM())
		return
	}

	fmt.Printf("Best start time: %s\n", stBest.FormatHHMM())
	printPath(stBest, pathBest, durBest)
	log.Printf("Elapsed: %s", elapsed)
}
