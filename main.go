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
        ToStation:   edge.ToStation,
        LineAbbr:    edge.LineAbbr,
        DepartTime:  edge.DepartureTime,
        ArriveTime:  edge.ArrivalTime},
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

    // expand neighbors
    curID := allStationNames[cur.CurrentStationIdx]
    now := cur.CurrentTime
    for _, edge := range simplifiedGraph.Edges {
      if edge.FromStation != curID || edge.DepartureTime < now {
        continue
      }
      // max wait 60m unless next is required
      if edge.DepartureTime > now+60 {
        ni := stationNameToIndex[edge.ToStation]
        if _, req := requiredStationIndices[ni]; !req {
          continue
        }
      }
      ni := stationNameToIndex[edge.ToStation]
      newMask := cur.VisitedMask
      if _, req := requiredStationIndices[ni]; req {
        newMask |= (1 << uint(ni))
      }
      newG := edge.ArrivalTime - cur.JourneyStartTime
      if bestOverallDuration < AbsTime(1<<31-1) && newG >= bestOverallDuration {
        continue
      }
      // memo for child
      tb2 := int(edge.ArrivalTime%(24*60)) / 10
      key2 := MemoKey{StationIdx: ni, VisitedMask: newMask, TimeRange: tb2}
      if mv, ok := memo[key2]; ok && newG >= mv.MinDurationSoFar {
        continue
      }
      // build path
      np := make([]PathSegment, len(cur.Path))
      copy(np, cur.Path)
      np = append(np, PathSegment{
        FromStation: curID,
        ToStation:   edge.ToStation,
        LineAbbr:    edge.LineAbbr,
        DepartTime:  edge.DepartureTime,
        ArriveTime:  edge.ArrivalTime,
      })
      // push new state
      ns := &State{
        CurrentTime:       edge.ArrivalTime,
        CurrentStationIdx: ni,
        VisitedMask:       newMask,
        JourneyStartTime:  cur.JourneyStartTime,
        Path:              np,
      }
      ns.Heuristic = calculateHeuristic(ns.CurrentStationIdx, ns.VisitedMask)
      heap.Push(&pq, ns)
    }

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
  stationNameToIndex = make(map[StationID]int)
  allStationNames = []StationID{}
  lineSchedules = []Trip{}

  csvDir := "train_schedules"
  if _, err := os.Stat(csvDir); os.IsNotExist(err) {
    log.Printf("Directory %s missing; add your CSVs.", csvDir)
    return
  }
  files, err := os.ReadDir(csvDir)
  if err != nil {
    log.Fatalf("read dir %s: %v", csvDir, err)
  }
  for _, f := range files {
    if f.IsDir() || !strings.HasSuffix(strings.ToLower(f.Name()), ".csv") {
      continue
    }
    path := filepath.Join(csvDir, f.Name())
    abbr := deriveLineAbbrFromName(f.Name())
    if err := loadCSV(path, abbr); err != nil {
      log.Printf("err load %s: %v", path, err)
    }
  }
  if len(lineSchedules) == 0 {
    log.Fatal("no trips loaded")
  }
  log.Printf("Loaded %d trips from %d stations.",
    len(lineSchedules), len(allStationNames))

  reqFile := "required_stations.txt"
  req, err := readRequiredStations(reqFile)
  if err != nil {
    log.Fatalf("read req %s: %v", reqFile, err)
  }
  log.Printf("Required: %v", req)
  var startTime = time.Now()
  findFastestRoute(req)
  log.Printf("Time: %s", time.Since(startTime))
}
