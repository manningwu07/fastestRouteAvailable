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

func FormatMaskForLog(
    compactMask uint64,
    currentStationGlobalIdx int,
    // Pass these explicitly if they are not global/package-level
    // localAllStationNames []StationID,
    // localNumCompactBits int,
    // localRequiredGlobalIndicesList []int,
) string {
	var visitedRequiredNames []string
	numVisitedRequired := 0

	for compactBitPos := 0; compactBitPos < numCompactBits; compactBitPos++ {
		if (compactMask & (uint64(1) << uint(compactBitPos))) != 0 {
			numVisitedRequired++
			if compactBitPos < len(requiredGlobalIndicesList) { // Safety check
				globalIdx := requiredGlobalIndicesList[compactBitPos]
				if globalIdx >= 0 && globalIdx < len(allStationNames) { // Safety check
					visitedRequiredNames = append(visitedRequiredNames, string(allStationNames[globalIdx]))
				} else {
					visitedRequiredNames = append(visitedRequiredNames, fmt.Sprintf("INVALID_GLOBAL_IDX(%d)_FOR_COMPACT_BIT(%d)", globalIdx, compactBitPos))
				}
			} else {
                 visitedRequiredNames = append(visitedRequiredNames, fmt.Sprintf("INVALID_COMPACT_BIT(%d)", compactBitPos))
            }
		}
	}
	sort.Strings(visitedRequiredNames)

	currentStationName := "UNKNOWN_STATION"
	if currentStationGlobalIdx >= 0 && currentStationGlobalIdx < len(allStationNames) {
		currentStationName = string(allStationNames[currentStationGlobalIdx])
	} else if currentStationGlobalIdx != -1 { // -1 might be a sentinel for "no current station"
        currentStationName = fmt.Sprintf("INVALID_CURRENT_IDX(%d)", currentStationGlobalIdx)
    }


	return fmt.Sprintf("CompactMask %0*b (Cur: %s [gIdx %d] | Req Visited (%d/%d): [%s])",
		numCompactBits, 
		compactMask,
		currentStationName,
		currentStationGlobalIdx,
		numVisitedRequired,
		numCompactBits,
		strings.Join(visitedRequiredNames, ","),
	)
}