package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var errSkipStation = errors.New("skip station")

func (t AbsTime) FormatHHMM() string {
	m := int(t)
	if m < 0 {
		m = 0
	}
	h := (m / 60) % 24
	min := m % 60
	ampm := "AM"
	if h >= 12 {
		ampm = "PM"
	}
	h12 := h
	if h12 == 0 {
		h12 = 12
	} else if h12 > 12 {
		h12 -= 12
	}
	return fmt.Sprintf("%d:%02d %s", h12, min, ampm)
}

func FormatDurationHHMM(d AbsTime) string {
	if d < 0 {
		d = 0
	}
	h := int(d) / 60
	m := int(d) % 60
	return fmt.Sprintf("%d:%02d", h, m)
}

// Parses “H:MM AM/PM” or “HH:MM” (24h). Returns minutes 0..1439.
func parseClock(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty time")
	}

	up := strings.ToUpper(s)
	ampm := ""
	if strings.HasSuffix(up, "AM") || strings.HasSuffix(up, "PM") {
		if strings.HasSuffix(up, "AM") {
			ampm = "AM"
			up = strings.TrimSpace(strings.TrimSuffix(up, "AM"))
		} else {
			ampm = "PM"
			up = strings.TrimSpace(strings.TrimSuffix(up, "PM"))
		}
	}
	parts := strings.Split(up, ":")
	if len(parts) != 2 {
		return 0, fmt.Errorf("bad time: %s", s)
	}
	h, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, err
	}
	m, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return 0, err
	}
	if ampm == "PM" && h != 12 {
		h += 12
	}
	if ampm == "AM" && h == 12 {
		h = 0
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, fmt.Errorf("out of range: %s", s)
	}
	return h*60 + m, nil
}

func parseTimeToAbsTime(s string) (AbsTime, error) {
	s = strings.TrimSpace(s)
	// Treat placeholders and em-dashes as "skip", even if they still have AM/PM attached
    up := strings.ToUpper(s)
    if s == "" || up == "--" {
        return 0, errSkipStation
    }
    mins, err := parseClock(s)
    if err != nil {
        return 0, err
    }
    return AbsTime(mins), nil
}