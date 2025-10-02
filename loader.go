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
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("open %s: %w", filePath, err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.FieldsPerRecord = -1

	// 1) agency, line-color
	first, err := r.Read()
	if err != nil {
		return fmt.Errorf("read first line %s: %w", filePath, err)
	}
	if len(first) < 2 {
		log.Printf("skip %s: first line needs agency,color", filePath)
		return nil
	}
	agency := strings.TrimSpace(first[0])
	lineColor := strings.TrimSpace(first[1])
	_ = agency
	_ = lineColor
	lineAbbr := defaultLineAbbr
	log.Printf("Loading CSV: %s line=%s abbr=%s", filepath.Base(filePath),
		lineColor, lineAbbr)

	// 2) header = station names
	header, err := r.Read()
	if err != nil {
		return fmt.Errorf("read header %s: %w", filePath, err)
	}
	if len(header) == 0 {
		return nil
	}
	r.FieldsPerRecord = len(header)

	csvStations := make([]StationID, len(header))
	for i, h := range header {
		id := StationID(strings.TrimSpace(h))
		csvStations[i] = id
		if _, ok := stationNameToIndex[id]; !ok {
			stationNameToIndex[id] = numAllStations
			allStationNames = append(allStationNames, id)
			numAllStations++
		}
	}

	// 3) rows = trips
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read row %s: %w", filePath, err)
		}
		type RS struct {
			Station StationID
			T      AbsTime
			Col    int
		}
		raw := []RS{}
		for col, cell := range row {
			cell = strings.TrimSpace(cell)
			if cell == "" {
				continue
			}
			t, err := parseTimeToAbsTime(cell)
			if err != nil {
				if errors.Is(err, errSkipStation) {
					continue
				}
				continue
			}
			raw = append(raw, RS{csvStations[col], t, col})
		}
		if len(raw) < 2 {
			continue
		}
		sort.Slice(raw, func(i, j int) bool { return raw[i].Col < raw[j].Col })

		stops := make([]TripStop, 0, len(raw))
		dayOffset := AbsTime(0)
		lastClock := AbsTime(-1)
		for _, rs := range raw {
			clock := rs.T
			if lastClock != -1 && clock < lastClock {
				dayOffset += 24 * 60
			}
			stops = append(stops, TripStop{rs.Station, clock + dayOffset})
			lastClock = clock
		}
		if len(stops) >= 2 {
			lineSchedules = append(lineSchedules, Trip{
				LineAbbr: lineAbbr,
				Agency:   agency,
				Stops:    stops,
			})
		}
	}
	return nil
}

func loadRunRoutes(dir string) ([]RunEdge, error) {
	var runs []RunEdge
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".csv") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.Split(line, ",")
			if len(parts) != 3 {
				return nil, fmt.Errorf("bad run line: %s", line)
			}
			a := StationID(strings.TrimSpace(parts[0]))
			b := StationID(strings.TrimSpace(parts[1]))
			dur, err := parseTimeToAbsTime(parts[2])
			if err != nil {
				return nil, fmt.Errorf("parse run duration %s: %w", parts[2], err)
			}
			runs = append(runs, RunEdge{a, b, dur})
		}
		_ = f.Close()
		if err := sc.Err(); err != nil {
			return nil, err
		}
	}
	return runs, nil
}

func deriveLineAbbrFromName(filename string) string {
	name := strings.ToLower(strings.TrimSuffix(filename, filepath.Ext(filename)))
	if strings.Contains(name, "oak") &&
		(strings.Contains(name, "connector") || strings.Contains(name, "airport")) {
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
		ch := strings.ToUpper(string(name[0]))
		switch ch {
		case "Y", "R", "B", "G", "O":
			return ch
		}
	}
	parts := strings.Split(name, "_")
	if len(parts) > 1 {
		return strings.ToUpper(parts[1])
	}
	return strings.ToUpper(name)
}

func readRequiredStations(path string) (
	terminus []StationID,
	mandatory []StationID,
	start StationID,
	err error,
) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, "", err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	line := 0

	// line 1: terminus
	if sc.Scan() {
		line++
		s := strings.TrimSpace(sc.Text())
		if s != "" && !strings.HasPrefix(s, "#") {
			for _, seg := range strings.Split(s, ",") {
				if t := strings.TrimSpace(seg); t != "" {
					terminus = append(terminus, StationID(t))
				}
			}
		}
	} else {
		if err := sc.Err(); err != nil {
			return nil, nil, "", err
		}
		return nil, nil, "", fmt.Errorf("missing terminus line")
	}

	// line 2: mandatory
	if sc.Scan() {
		line++
		s := strings.TrimSpace(sc.Text())
		if s != "" && !strings.HasPrefix(s, "#") {
			for _, seg := range strings.Split(s, ",") {
				if t := strings.TrimSpace(seg); t != "" {
					mandatory = append(mandatory, StationID(t))
				}
			}
		}
	} else {
		if err := sc.Err(); err != nil {
			return nil, nil, "", err
		}
	}

	// line 3: start
	if sc.Scan() {
		line++
		s := strings.TrimSpace(sc.Text())
		if s != "" && !strings.HasPrefix(s, "#") {
			parts := strings.Split(s, ",")
			if len(parts) > 0 {
				start = StationID(strings.TrimSpace(parts[0]))
			}
		}
	} else {
		if err := sc.Err(); err != nil {
			return nil, nil, "", err
		}
	}
	if start == "" {
		return nil, nil, "", fmt.Errorf("start station empty")
	}
	return terminus, mandatory, start, nil
}