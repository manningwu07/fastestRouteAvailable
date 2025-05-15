package main

import (
	"container/heap"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func findFastestRoute(inputRequiredStations []StationID) {
    if len(inputRequiredStations) == 0 {
        fmt.Println("No required stations specified.")
        return
    }

    // Build the simplified graph
    simplifiedGraph := buildSimplifiedGraph(inputRequiredStations)
    
    // Set up the required stations mask
    tempRequiredStationsMap := make(map[StationID]struct{})
    for _, s := range inputRequiredStations {
        tempRequiredStationsMap[s] = struct{}{}
    }

    requiredStationIndices = make(map[int]struct{})
    targetVisitedMask = 0
    foundRequiredCount := 0
    for i, name := range allStationNames {
        if _, ok := tempRequiredStationsMap[name]; ok {
            targetVisitedMask |= (uint64(1) << uint(i))
            requiredStationIndices[i] = struct{}{}
            foundRequiredCount++
        }
    }

    // Initialize priority queue and memoization table
    pq := make(PriorityQueue, 0)
    heap.Init(&pq)
    
    // Change to track more info in memo table
    memo := make(map[MemoKey]MemoValue)

    bestOverallDuration := AbsTime(1<<31 - 1)
    var bestOverallPath []PathSegment

    // Start the search from each simplified edge
    for _, edge := range simplifiedGraph.Edges {
        fromStationIdx, okFrom := stationNameToIndex[edge.FromStation]
        toStationIdx, okTo := stationNameToIndex[edge.ToStation]
        if !okFrom || !okTo { continue }

        initialVisitedMask := uint64(0)
        if _, ok := requiredStationIndices[fromStationIdx]; ok { 
            initialVisitedMask |= (uint64(1) << uint(fromStationIdx)) 
        }
        if _, ok := requiredStationIndices[toStationIdx]; ok { 
            initialVisitedMask |= (uint64(1) << uint(toStationIdx)) 
        }

        path := []PathSegment{
            {IsStart: true, FromStation: edge.FromStation, DepartTime: edge.DepartureTime, ArriveTime: edge.DepartureTime},
            {FromStation: edge.FromStation, ToStation: edge.ToStation, LineAbbr: edge.LineAbbr, 
             DepartTime: edge.DepartureTime, ArriveTime: edge.ArrivalTime},
        }
        
        initialState := &State{
            CurrentTime:       edge.ArrivalTime,
            CurrentStationIdx: toStationIdx,
            VisitedMask:       initialVisitedMask,
            JourneyStartTime:  edge.DepartureTime,
            Path:              path,
        }
        heap.Push(&pq, initialState)
    }

    processedStates := 0
    log.Println("Starting optimized time-dependent search algorithm...")

    // Main Dijkstra loop
    for pq.Len() > 0 {
        currentState := heap.Pop(&pq).(*State)
        processedStates++

        if processedStates%10000 == 0 {
            log.Printf("Processed %d states. PQ size: %d. Best duration so far: %s", 
                       processedStates, pq.Len(), FormatDurationHHMM(bestOverallDuration))
        }

        // Calculate duration of current path
        currentPathDuration := currentState.CurrentTime - currentState.JourneyStartTime
        
        // Check if this path is already too long
        if currentPathDuration >= bestOverallDuration && bestOverallDuration != AbsTime(1<<31-1) {
            continue
        }
        
        // Create time-specific key for memo - divide the day into 10-minute buckets
        // This accounts for time-dependent service patterns
        timeOfDayBucket := int(currentState.CurrentTime % (24*60)) / 10
        
        // Memoization with time awareness
        key := MemoKey{
            StationIdx:  currentState.CurrentStationIdx,
            VisitedMask: currentState.VisitedMask,
            TimeRange:   timeOfDayBucket,
        }
        
        if val, ok := memo[key]; ok {
            if currentPathDuration >= val.MinDurationSoFar { 
                continue
            }
        }
        memo[key] = MemoValue{MinDurationSoFar: currentPathDuration, CurrentTimeAtMinDuration: currentState.CurrentTime}

        // Check if we've visited all required stations
        if currentState.VisitedMask == targetVisitedMask {
            if currentPathDuration < bestOverallDuration {
                bestOverallDuration = currentPathDuration
                bestOverallPath = currentState.Path
                log.Printf("New best solution! Duration: %s, End: %s, Start: %s, Segments: %d",
                    FormatDurationHHMM(currentPathDuration), 
                    currentState.CurrentTime.FormatHHMM(), 
                    currentState.JourneyStartTime.FormatHHMM(), 
                    len(currentState.Path)-1)
            } else if currentPathDuration == bestOverallDuration {
                // Tie-breaking: prefer fewer segments if same duration
                if len(currentState.Path) < len(bestOverallPath) {
                    bestOverallPath = currentState.Path
                    log.Printf("New best solution (same duration, fewer segments)! Segments: %d", len(currentState.Path)-1)
                }
            }
            continue
        }

        // Explore next possible edges
        currentStationID := allStationNames[currentState.CurrentStationIdx]
        currentTimeAtStation := currentState.CurrentTime

        // Find all outgoing edges from current station in simplified graph
        for _, edge := range simplifiedGraph.Edges {
            if edge.FromStation == currentStationID && edge.DepartureTime >= currentTimeAtStation {
                // Don't take edges that start way too late in the future
                // This prevents waiting hours at a station
                if edge.DepartureTime > currentTimeAtStation + 60 { // Max wait: 60 minutes
                    // But we should allow exceptions if it's a required line/connection
                    if nextStationIdx, exists := stationNameToIndex[edge.ToStation]; exists {
                        if _, isRequired := requiredStationIndices[nextStationIdx]; !isRequired {
                            continue
                        }
                    }
                }
                
                nextStationIdx := stationNameToIndex[edge.ToStation]

                // Update visited mask
                newVisitedMask := currentState.VisitedMask
                if _, ok := requiredStationIndices[nextStationIdx]; ok {
                    newVisitedMask |= (1 << nextStationIdx)
                }

                // Check if adding this edge would exceed our best duration
                durationIfTaken := edge.ArrivalTime - currentState.JourneyStartTime
                if durationIfTaken >= bestOverallDuration && bestOverallDuration != AbsTime(1<<31-1) {
                    continue
                }

                // Calculate the new time bucket for this next state
                nextTimeOfDayBucket := int(edge.ArrivalTime % (24*60)) / 10
                
                // Check memoization for next state with time-dependent context
                nextKey := MemoKey{
                    StationIdx:  nextStationIdx,
                    VisitedMask: newVisitedMask,
                    TimeRange:   nextTimeOfDayBucket,
                }
                
                val, exists := memo[nextKey]
                if !exists || durationIfTaken < val.MinDurationSoFar {
                    // Create new path
                    newPath := make([]PathSegment, len(currentState.Path))
                    copy(newPath, currentState.Path)
                    newPath = append(newPath, PathSegment{
                        FromStation: currentStationID,
                        ToStation: edge.ToStation,
                        LineAbbr: edge.LineAbbr,
                        DepartTime: edge.DepartureTime,
                        ArriveTime: edge.ArrivalTime,
                    })
                    
                    // Create and add new state
                    heap.Push(&pq, &State{
                        CurrentTime:       edge.ArrivalTime,
                        CurrentStationIdx: nextStationIdx,
                        VisitedMask:       newVisitedMask,
                        JourneyStartTime:  currentState.JourneyStartTime,
                        Path:              newPath,
                    })
                }
            }
        }
    }

    // Output the best path found
    if bestOverallPath != nil {
        finalPath := make([]PathSegment, len(bestOverallPath))
        copy(finalPath, bestOverallPath)
        journeyActualStartTime := finalPath[0].DepartTime
        journeyActualEndTime := finalPath[len(finalPath)-1].ArriveTime
        finalDuration := journeyActualEndTime - journeyActualStartTime

        finalPath = append(finalPath, PathSegment{
            IsEnd: true, 
            FromStation: finalPath[len(finalPath)-1].ToStation,
            ArriveTime: journeyActualEndTime, 
            DepartTime: journeyActualEndTime,
        })

        fmt.Printf("Total time: %s\n", FormatDurationHHMM(finalDuration))
        fmt.Println("(Note: Times below are in h:mm format)")
        for _, segment := range finalPath {
            if segment.IsStart {
                fmt.Printf("%s; %s\n", segment.DepartTime.FormatHHMM(), segment.FromStation)
            } else if segment.IsEnd {
                fmt.Printf("%s; %s\n", segment.ArriveTime.FormatHHMM(), segment.FromStation)
            } else {
                fmt.Printf("%s > %s; %s > %s (%s)\n",
                    segment.DepartTime.FormatHHMM(), segment.ArriveTime.FormatHHMM(),
                    segment.FromStation, segment.ToStation, segment.LineAbbr)
            }
        }
    } else {
        fmt.Println("No route found to visit all required stations.")
    }
}


func main() {
	// Initialize global variables (defined in types.go)
	stationNameToIndex = make(map[StationID]int)
	allStationNames = []StationID{}
	numAllStations = 0
	lineSchedules = []Trip{}
	// memo will be initialized in findFastestRoute

	csvDir := "train_schedules"
	if _, err := os.Stat(csvDir); os.IsNotExist(err) {
		log.Printf("Directory %s does not exist. Please create it and add schedule CSV files.", csvDir)
		return
	}

	files, err := os.ReadDir(csvDir)
	if err != nil {
		log.Fatalf("Failed to read CSV directory %s: %v", csvDir, err)
	}
	if len(files) == 0 {
		log.Printf("No files found in directory %s. Please add schedule CSV files.", csvDir)
		return
	}

	for _, file := range files {
		if !file.IsDir() && strings.HasSuffix(strings.ToLower(file.Name()), ".csv") {
			filePath := filepath.Join(csvDir, file.Name())
			lineAbbr := deriveLineAbbrFromName(file.Name()) 
			err := loadCSV(filePath, lineAbbr)              
			if err != nil {
				log.Printf("Error loading CSV %s: %v. Skipping this file.", filePath, err)
			}
		}
	}
	if len(lineSchedules) == 0 {
		log.Fatalf("No schedules were successfully loaded. Exiting.")
	}
	log.Printf("Successfully loaded %d trips from %d unique stations.", len(lineSchedules), len(allStationNames))

	requiredStationsFile := "required_stations.txt"
	parsedRequiredStations, err := readRequiredStations(requiredStationsFile) 
	if err != nil {
		log.Fatalf("Error reading required stations from %s: %v", requiredStationsFile, err)
	}

	if len(parsedRequiredStations) == 0 {
		log.Println("No required stations specified in the file. Exiting.")
		return
	}

	log.Printf("Attempting to find route for %d required stations from %s", len(parsedRequiredStations), requiredStationsFile)
	requiredStationsStr := make([]string, len(parsedRequiredStations))
	for i, s := range parsedRequiredStations {
		requiredStationsStr[i] = string(s)
	}
	log.Printf("Required stations: %s", strings.Join(requiredStationsStr, ", "))

	findFastestRoute(parsedRequiredStations)
}
