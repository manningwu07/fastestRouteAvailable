package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Custom error for indicating a station skip
var errSkipStation = errors.New("skip station indicator")

// Parses time strings like "5:23 AM", "11:42 PM", or skip patterns like "-:-- AM"
func parseTimeToAbsTime(timeStr string) (AbsTime, error) {
	trimmed := strings.TrimSpace(timeStr)
	upperTrimmed := strings.ToUpper(trimmed)

	skipPatterns := []string{"-:-- AM", "-:-- PM", "-:--", "--:-- AM", "--:-- PM", "--:--"}
	for _, sp := range skipPatterns {
		if upperTrimmed == sp {
			return AbsTime(0), errSkipStation
		}
	}
	if (strings.HasPrefix(trimmed, "-:") || strings.HasPrefix(trimmed, "--:")) &&
		(strings.Contains(trimmed, ":--")) {
		return AbsTime(0), errSkipStation
	}

	var parsedTime time.Time
	parsed := false
	layouts := []string{
		"3:04PM", "3:04 PM", "03:04PM", "03:04 PM",
		"3:04AM", "3:04 AM", "03:04AM", "03:04 AM",
		"15:04",
	}
	for _, layout := range layouts {
		pt, pErr := time.Parse(layout, upperTrimmed)
		if pErr == nil { parsedTime = pt; parsed = true; break }
	}
	if !parsed {
		pt, pErr := time.Parse("3:04", trimmed)
		if pErr == nil { parsedTime = pt; parsed = true
		} else { return AbsTime(0), fmt.Errorf("unsupported time format: '%s'", timeStr) }
	}
	return AbsTime(parsedTime.Hour()*60 + parsedTime.Minute()), nil
}

// FormatHHMM formats AbsTime as "h:mm" (24-hour clock style).
func (at AbsTime) FormatHHMM() string {
	if at < 0 { return "INVALID" }
	minutesInDay := int(at) % (24 * 60)
	h := minutesInDay / 60
	m := minutesInDay % 60
	return fmt.Sprintf("%d:%02d", h, m)
}

// FormatDurationHHMM formats a duration as "h:mm".
func FormatDurationHHMM(duration AbsTime) string {
	if duration < 0 { duration = 0 }
	h := int(duration) / 60
	m := int(duration) % 60
	return fmt.Sprintf("%d:%02d", h, m)
}


func FormatMaskForLog(mask uint64, currentStationIdx int, allStationNames []StationID, requiredStationIndices map[int]struct{}, targetMask uint64) string {
	var visitedRequiredNames []string
	// var visitedNonRequiredNames []string 
	numVisitedRequired := 0
	numRequiredInTarget := 0 // Renamed for clarity

	// Count total required stations in the targetMask for the denominator
	for i := 0; i < len(allStationNames); i++ {
		if (targetMask & (uint64(1) << uint(i))) != 0 {
			numRequiredInTarget++
		}
	}


	for i := 0; i < len(allStationNames); i++ {
		isStationInMask := (mask & (uint64(1) << uint(i))) != 0
		_, isRequired := requiredStationIndices[i]

		if isStationInMask {
			if isRequired {
				visitedRequiredNames = append(visitedRequiredNames, string(allStationNames[i]))
				numVisitedRequired++
			} else {
				// visitedNonRequiredNames = append(visitedNonRequiredNames, string(allStationNames[i])) // Uncomment if you want to see these
			}
		}
	}
	sort.Strings(visitedRequiredNames) // For consistent output

	currentStationName := "UNKNOWN_IDX"
	if currentStationIdx >= 0 && currentStationIdx < len(allStationNames) {
		currentStationName = string(allStationNames[currentStationIdx])
	}


	// Example of also showing non-required visited:
	// return fmt.Sprintf("Mask %016x (Cur: %s [%d] | Req Visited (%d/%d): [%s] | Non-Req Visited: [%s])",
	//  mask,
	//  currentStationName, currentStationIdx,
	//  numVisitedRequired, numRequiredInTarget,
	//  strings.Join(visitedRequiredNames, ","),
	//  strings.Join(visitedNonRequiredNames, ","), // Add this part if you uncommented its population
	// )

	return fmt.Sprintf("Mask %016x (Cur: %s [%d] | Req Visited (%d/%d): [%s])",
		mask,
		currentStationName, currentStationIdx,
		numVisitedRequired, numRequiredInTarget,
		strings.Join(visitedRequiredNames, ","),
	)
}