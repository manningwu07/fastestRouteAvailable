package main

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func loadScheduledCSV(filePath string, defaultLineAbbr string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open CSV %s: %w", filePath, err)
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1 // Allow variable number of fields initially
	fileLineNum := 0

	firstLine, err := reader.Read()
	fileLineNum++
	if err != nil {
		if err == io.EOF {
			log.Printf("Warning: Empty CSV (no agency/color): %s", filePath)
			return nil
		}
		return fmt.Errorf("read agency/color from %s (line %d): %w", filePath, fileLineNum, err)
	}
	if len(firstLine) < 2 {
		log.Printf("Warning: First line in %s (line %d) needs agency,color. Got %d. Skipping.", filePath, fileLineNum, len(firstLine))
		return nil
	}
	agency := strings.TrimSpace(firstLine[0])
	lineColor := strings.TrimSpace(firstLine[1])
	lineAbbrForTrip := defaultLineAbbr
	log.Printf("Loading: Agency: %s, Line: %s (File: %s, Abbr: %s)", agency, lineColor, filepath.Base(filePath), lineAbbrForTrip)

	header, err := reader.Read()
	fileLineNum++
	if err != nil {
		if err == io.EOF {
			log.Printf("Warning: No header in %s (line %d). Skipping.", filePath, fileLineNum)
			return nil
		}
		return fmt.Errorf("read header from %s (line %d): %w", filePath, fileLineNum, err)
	}
	expectedFields := len(header)
	if expectedFields == 0 {
		log.Printf("Warning: Empty header in %s (line %d). Skipping.", filePath, fileLineNum)
		return nil
	}
	reader.FieldsPerRecord = expectedFields // Enforce this for data rows

	csvStationNames := make([]StationID, len(header))
	for i, name := range header {
		sID := StationID(strings.TrimSpace(name))
		csvStationNames[i] = sID
		if _, exists := stationNameToIndex[sID]; !exists {
			stationNameToIndex[sID] = numAllStations
			allStationNames = append(allStationNames, sID)
			numAllStations++
		}
	}

	for {
		fileLineNum++
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read data row from %s (line %d): %w", filePath, fileLineNum, err)
		}
		// FieldsPerRecord check is handled by csv.Reader if set

		type RawStopTime struct {
			Station     StationID
			ParsedTime  AbsTime
			OriginalCol int
		}
		var tripRawStops []RawStopTime
		for colIndex, timeStrCell := range record {
			trimmedTimeStr := strings.TrimSpace(timeStrCell)
			if trimmedTimeStr == "" {
				continue
			}
			parsedClockTime, err := parseTimeToAbsTime(trimmedTimeStr)
			if err != nil {
				if errors.Is(err, errSkipStation) {
					continue
				}
				log.Printf("Warning: Parse time '%s' in %s (line %d, col '%s'): %v. Skip.",
					trimmedTimeStr, filePath, fileLineNum, header[colIndex], err)
				continue
			}
			tripRawStops = append(tripRawStops, RawStopTime{csvStationNames[colIndex], parsedClockTime, colIndex})
		}

		if len(tripRawStops) < 2 {
			continue
		}
		sort.Slice(tripRawStops, func(i, j int) bool { return tripRawStops[i].OriginalCol < tripRawStops[j].OriginalCol })

		finalTripStops := make([]TripStop, 0, len(tripRawStops))
		cumulativeDayOffset := AbsTime(0)
		lastParsedClockTime := AbsTime(-1)

		for _, rawStop := range tripRawStops {
			currentParsedClockTime := rawStop.ParsedTime // The H:MM time from CSV, converted to minutes 0-1439

			if lastParsedClockTime != -1 && currentParsedClockTime < lastParsedClockTime {
				cumulativeDayOffset += (24 * 60)
			}

			adjustedTime := currentParsedClockTime + cumulativeDayOffset
			finalTripStops = append(finalTripStops, TripStop{rawStop.Station, adjustedTime})

			lastParsedClockTime = currentParsedClockTime
		}
		if len(finalTripStops) > 1 {
			lineSchedules = append(lineSchedules, Trip{lineAbbrForTrip, finalTripStops})
		}

	}
	return nil
}

func loadRunRoutes(dir string) ([]RunEdge, error) {
	var runs []RunEdge
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(strings.ToLower(f.Name()), ".csv") {
			continue
		}
		path := filepath.Join(dir, f.Name())
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.Split(line, ",")
			if len(parts) != 3 {
				return nil, fmt.Errorf("bad run line '%s' in %s", line, path)
			}
			a := StationID(strings.TrimSpace(parts[0]))
			b := StationID(strings.TrimSpace(parts[1]))
			parsed, err := parseTimeToAbsTime(parts[2])
			if err != nil {
				return nil, fmt.Errorf("parse run duration '%s': %w", parts[2], err)
			}
			runs = append(runs, RunEdge{
				FromStation: a,
				ToStation:   b,
				TravelTime:  parsed,
			})
		}
		file.Close()
		if err := scanner.Err(); err != nil {
			return nil, err
		}
	}
	log.Printf("Loaded %d running edges", len(runs))
	return runs, nil
}

func deriveLineAbbrFromName(filename string) string {
	name := strings.ToLower(strings.TrimSuffix(filename, filepath.Ext(filename)))
	if strings.Contains(name, "oak") && (strings.Contains(name, "connector") || strings.Contains(name, "airport")) {
		return "OAK"
	}
	if strings.Contains(name, "yellow") {
		return "Y"
	}
	if strings.Contains(name, "red") {
		return "R"
	}
	if strings.Contains(name, "blue") {
		return "B"
	}
	if strings.Contains(name, "green") {
		return "G"
	}
	if strings.Contains(name, "orange") {
		return "O"
	}
	if strings.Contains(name, "bus") {
		return "BUS"
	}
	if len(name) > 0 {
		firstChar := strings.ToUpper(string(name[0]))
		switch firstChar {
		case "Y", "R", "B", "G", "O":
			return firstChar
		}
	}

	parts := strings.Split(name, "_")
	return parts[1]
}

func readRequiredStations(filePath string) (
	terminusStations []StationID,
	mandatoryPassThroughStations []StationID,
	startStation StationID,
	err error,
) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, nil, "", fmt.Errorf("open required_stations %s: %w", filePath, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNum := 0

	// Read terminus stations (first line)
	lineNum++
	if scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			parts := strings.Split(line, ",")
			for _, name := range parts {
				trimmedName := strings.TrimSpace(name)
				if trimmedName != "" {
					terminusStations = append(terminusStations, StationID(trimmedName))
				}
			}
		}
	} else {
		if scanErr := scanner.Err(); scanErr != nil {
			return nil, nil, "", fmt.Errorf("read terminus_stations (line %d) from %s: %w", lineNum, filePath, scanErr)
		}
		// It's an error if terminus stations are expected but not found
		return nil, nil, "", fmt.Errorf("terminus_stations line (line %d) missing or empty in %s", lineNum, filePath)
	}

	// Read mandatory pass-through stations (second line)
	lineNum++
	if scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			parts := strings.Split(line, ",")
			for _, name := range parts {
				trimmedName := strings.TrimSpace(name)
				if trimmedName != "" {
					mandatoryPassThroughStations = append(mandatoryPassThroughStations, StationID(trimmedName))
				}
			}
		}
	} else {
		if scanErr := scanner.Err(); scanErr != nil {
			return nil, nil, "", fmt.Errorf("read mandatory_pass_through_stations (line %d) from %s: %w", lineNum, filePath, scanErr)
		}
		// Allow empty mandatory pass-through stations
	}

	// Read start station (third line)
	lineNum++
	if scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			parts := strings.Split(line, ",") // Handle if accidentally comma-separated
			if len(parts) > 0 {
				trimmedName := strings.TrimSpace(parts[0])
				if trimmedName != "" {
					startStation = StationID(trimmedName)
				}
			}
		}
	} else {
		if scanErr := scanner.Err(); scanErr != nil {
			return nil, nil, "", fmt.Errorf("read start_station (line %d) from %s: %w", lineNum, filePath, scanErr)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, nil, "", fmt.Errorf("read required_stations %s (after line %d): %w", filePath, lineNum, err)
	}

	if startStation == "" {
		return nil, nil, "", fmt.Errorf("start station not specified or empty in %s (expected on line %d)", filePath, lineNum)
	}
	if len(terminusStations) == 0 {
		log.Printf("Warning: No terminus stations specified in %s. The route must end at a terminus station.", filePath)
		// Depending on strictness, you might want to error here if terminus stations are always required.
	}

	return terminusStations, mandatoryPassThroughStations, startStation, nil
}

type SimplifiedGraph struct {
    AdjacencyList    map[StationID][]SimplifiedEdge // Add this
    CriticalStations map[StationID]bool
}

type SimplifiedEdge struct {
	FromStation   StationID
	ToStation     StationID
	LineAbbr      string
	TravelTime    AbsTime
	DepartureTime AbsTime
	ArrivalTime   AbsTime
}

// Build a simplified graph with direction-pair aware line processing
func buildSimplifiedGraph(requiredStations []StationID) SimplifiedGraph {
	criticalStations := make(map[StationID]bool)

	// Add required stations
	for _, station := range requiredStations {
		criticalStations[station] = true
	}

	for _, r := range runRoutes {
		criticalStations[r.FromStation] = true
		criticalStations[r.ToStation] = true
	}

	// First, assign a canonical line ID based on the assumption that files come in pairs
	// (each consecutive pair of files represents the same line in opposite directions)
	lineAbbrevToCanonical := make(map[string]string)

	// Get all unique line abbreviations in the data
	uniqueLineAbbrs := make([]string, 0)
	seenAbbrs := make(map[string]bool)
	for _, trip := range lineSchedules {
		if !seenAbbrs[trip.LineAbbr] {
			uniqueLineAbbrs = append(uniqueLineAbbrs, trip.LineAbbr)
			seenAbbrs[trip.LineAbbr] = true
		}
	}

	// Assign canonical IDs (pair every two abbreviations)
	for i := range uniqueLineAbbrs {
		canonicalID := fmt.Sprintf("LINE_%d", i/2)
		lineAbbrevToCanonical[uniqueLineAbbrs[i]] = canonicalID
	}

	// Build a map of station connections with canonical line IDs
	type StationConnection struct {
		Next map[StationID]map[string]bool
		Prev map[StationID]map[string]bool
	}

	stationConnections := make(map[StationID]StationConnection)

	// Initialize connection maps using canonical line IDs
	for _, trip := range lineSchedules {
		canonicalLine := lineAbbrevToCanonical[trip.LineAbbr]

		for i, stop := range trip.Stops {
			if _, exists := stationConnections[stop.Station]; !exists {
				stationConnections[stop.Station] = StationConnection{
					Next: make(map[StationID]map[string]bool),
					Prev: make(map[StationID]map[string]bool),
				}
			}

			// Add next station
			if i < len(trip.Stops)-1 {
				nextStation := trip.Stops[i+1].Station
				if stationConnections[stop.Station].Next[nextStation] == nil {
					stationConnections[stop.Station].Next[nextStation] = make(map[string]bool)
				}
				stationConnections[stop.Station].Next[nextStation][canonicalLine] = true
			}

			// Add previous station
			if i > 0 {
				prevStation := trip.Stops[i-1].Station
				if stationConnections[stop.Station].Prev[prevStation] == nil {
					stationConnections[stop.Station].Prev[prevStation] = make(map[string]bool)
				}
				stationConnections[stop.Station].Prev[prevStation][canonicalLine] = true
			}
		}
	}

	// Find terminal stations (start and end of each canonical line)
	lineTerminals := make(map[string]map[StationID]bool) // Map line to its terminals

	// First, identify terminal stations (those with only outgoing or only incoming connections for a line)
	for station, connections := range stationConnections {
		// Check each connected station and lines
		for nextStation, nextLines := range connections.Next {
			for line := range nextLines {
				if lineTerminals[line] == nil {
					lineTerminals[line] = make(map[StationID]bool)
				}

				// A terminal has outgoing but no matching incoming connections
				hasMatchingIncoming := false
				for _, prevLines := range connections.Prev {
					if prevLines[line] {
						hasMatchingIncoming = true
						break
					}
				}

				if !hasMatchingIncoming {
					lineTerminals[line][station] = true // This is a start terminal
				}

				// Also check if nextStation is a terminal (end of the line)
				nextConnections := stationConnections[nextStation]
				hasOutgoing := false
				for _, outLines := range nextConnections.Next {
					if outLines[line] {
						hasOutgoing = true
						break
					}
				}

				if !hasOutgoing {
					lineTerminals[line][nextStation] = true // This is an end terminal
				}
			}
		}
	}

	// Identify transfer stations where lines join or split
	transferCount := 0
	for station, connections := range stationConnections {
		// Check for splits: multiple next stations with different line combinations
		if len(connections.Next) > 1 {
			// Get all unique outgoing lines
			outgoingLines := make(map[string]bool)
			for _, lines := range connections.Next {
				for line := range lines {
					outgoingLines[line] = true
				}
			}

			// If we have more than one outgoing line, we need to check if they split here
			if len(outgoingLines) > 1 {
				// For each pair of next stations, check if they have different line combinations
				nextStations := make([]StationID, 0, len(connections.Next))
				for nextStation := range connections.Next {
					nextStations = append(nextStations, nextStation)
				}

				hasSplit := false
				for i := 0; i < len(nextStations)-1 && !hasSplit; i++ {
					for j := i + 1; j < len(nextStations) && !hasSplit; j++ {
						station1Lines := connections.Next[nextStations[i]]
						station2Lines := connections.Next[nextStations[j]]

						// Check if these have different line sets
						for line := range outgoingLines {
							if station1Lines[line] != station2Lines[line] {
								hasSplit = true
								break
							}
						}
					}
				}

				if hasSplit {
					criticalStations[station] = true
					transferCount++
				}
			}
		}

		// Check for joins: multiple previous stations with different line combinations
		if len(connections.Prev) > 1 {
			// Get all unique incoming lines
			incomingLines := make(map[string]bool)
			for _, lines := range connections.Prev {
				for line := range lines {
					incomingLines[line] = true
				}
			}

			// If we have more than one incoming line, we need to check if they join here
			if len(incomingLines) > 1 {
				// For each pair of prev stations, check if they have different line combinations
				prevStations := make([]StationID, 0, len(connections.Prev))
				for prevStation := range connections.Prev {
					prevStations = append(prevStations, prevStation)
				}

				hasJoin := false
				for i := 0; i < len(prevStations)-1 && !hasJoin; i++ {
					for j := i + 1; j < len(prevStations) && !hasJoin; j++ {
						station1Lines := connections.Prev[prevStations[i]]
						station2Lines := connections.Prev[prevStations[j]]

						// Check if these have different line sets
						for line := range incomingLines {
							if station1Lines[line] != station2Lines[line] {
								hasJoin = true
								break
							}
						}
					}
				}

				if hasJoin {
					criticalStations[station] = true
					transferCount++
				}
			}
		}
	}

	// Count required stations that were added
	requiredCount := 0
	for _, station := range requiredStations {
		if criticalStations[station] {
			requiredCount++
		}
	}
	log.Printf("Added %d required stations from user input", requiredCount)

	// Create direct edges between critical stations
	adjacencyList := make(map[StationID][]SimplifiedEdge)

	for _, trip := range lineSchedules {
		var lastCriticalIdx int = -1

		for i, stop := range trip.Stops {
			if criticalStations[stop.Station] {
				if lastCriticalIdx != -1 {
					// Create an edge between the last critical station and this one
					fromStation := trip.Stops[lastCriticalIdx].Station
					toStation := stop.Station
					departureTime := trip.Stops[lastCriticalIdx].Time
					arrivalTime := stop.Time

					sEdge := SimplifiedEdge{
						FromStation:   fromStation,
						ToStation:     toStation,
						LineAbbr:      trip.LineAbbr,
						TravelTime:    arrivalTime - departureTime, // Ensure this is MIN_DURATION
						DepartureTime: departureTime,
						ArrivalTime:   arrivalTime,
					}

					// Only add the edge if it involves actual travel (not staying at the same station)
					if fromStation != toStation {
						adjacencyList[fromStation] = append(adjacencyList[fromStation], sEdge)
					 }
				}
				lastCriticalIdx = i
			}
		}
	}
	
    for _, r := range runRoutes {
        sEdge := SimplifiedEdge{
            FromStation:   r.FromStation,
            ToStation:     r.ToStation,
            LineAbbr:      "RUN",
            TravelTime:    r.TravelTime,
            DepartureTime: 0, 
            ArrivalTime:   r.TravelTime,
        }
        adjacencyList[r.FromStation] = append(adjacencyList[r.FromStation], sEdge)
    }

	// Log critical stations
	log.Printf("Identified %d total critical stations", len(criticalStations))
	log.Println("Critical Stations in Simplified Graph:")
	criticalStationList := make([]string, 0, len(criticalStations))
	for station := range criticalStations {
		criticalStationList = append(criticalStationList, string(station))
	}
	sort.Strings(criticalStationList) // Sort for consistency
	for _, station := range criticalStationList {
		log.Printf("- %s", station)
	}

	// Log edge count
	log.Printf("Built adjacency list with %d source stations.", len(adjacencyList))

	return SimplifiedGraph{
		AdjacencyList:    adjacencyList,
		CriticalStations: criticalStations,
	}
}
