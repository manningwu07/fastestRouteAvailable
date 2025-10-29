package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"time"
)

func main() {
	outFile := "../train_schedules/cta_pink_sat_Loop_54th-Cermak.csv"

	f, err := os.Create(outFile)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()

	w.Write([]string{"CTA", "pink"})
	headers := []string{
		"Adams/Wabash",
		"Clark/Lake",
		"Ashland",
		"Polk",
		"Western",
		"AR 54th/Cermak",
	}
	w.Write(headers)

	loc, _ := time.LoadLocation("America/Chicago")
	const fmt_time = "3:04 PM"

	offsets := []int{0, 5, 10, 12, 23, 34}

	makeRow := func(dep time.Time) []string {
		row := make([]string, len(headers))
		for i, offset := range offsets {
			t := dep.Add(time.Duration(offset) * time.Minute)
			row[i] = t.In(loc).Format(fmt_time)
		}
		return row
	}

	parseTime := func(s string) time.Time {
		t, _ := time.ParseInLocation(fmt_time, s, loc)
		return t
	}

	writeExplicit := func(times []string) {
		for _, t := range times {
			w.Write(makeRow(parseTime(t)))
		}
	}

	generateBlock := func(startStr, endStr string, headway int) {
		start := parseTime(startStr)
		end := parseTime(endStr)
		for t := start; t.Before(end) || t.Equal(end); t = t.Add(time.Duration(headway) * time.Minute) {
			w.Write(makeRow(t))
		}
	}

	// 5:25–8:16 AM: explicit
	writeExplicit([]string{
		"5:25 AM", "5:40 AM", "5:55 AM", "6:10 AM", "6:25 AM", "6:40 AM",
		"6:55 AM", "7:14 AM", "8:16 AM",
	})

	// 8:16 AM–8:08 PM: every 12 min
	generateBlock("8:28 AM", "8:08 PM", 12)

	// 8:08–8:43 PM: every 12 min continues
	generateBlock("8:20 PM", "12:19 AM", 12)

	fmt.Printf("✅ Generated: %s\n", outFile)
}