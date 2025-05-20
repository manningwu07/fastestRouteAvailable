package main

// AbsTime represents minutes since a conceptual "day start" (e.g., 00:00).
type AbsTime int

type StationID string

type TripStop struct {
	Station StationID
	Time    AbsTime
}

type Trip struct {
	LineAbbr string
	Stops    []TripStop
}

type RunEdge struct {
	FromStation StationID
	ToStation   StationID
	TravelTime  AbsTime
}

// State for Dijkstra's algorithm
type State struct {
	CurrentTime       AbsTime
	CurrentStationIdx int
	TerminusMask       uint64
	MandatoryMask      uint64
	JourneyStartTime  AbsTime
	CurrentPathSegment *PathSegment
	PathLength         int
	IndexInPQ         int
	Heuristic         AbsTime
}

// PathSegment details a single leg of a journey
type PathSegment struct {
	IsStart         bool
	FromStation StationID
	ToStation   StationID
	LineAbbr    string
	DepartTime  AbsTime
	ArriveTime  AbsTime
	PreviousSegment *PathSegment
}

// MemoKey for memoization table
type MemoKey struct {
	StationIdx  int
	TerminusMask uint64
	MandatoryMask      uint64
	TimeRange   int
}

// MemoValue for memoization table
type MemoValue struct {
	MinDurationSoFar         AbsTime
	CurrentTimeAtMinDuration AbsTime
}

// Global variables (consider if some can be scoped differently or passed as params)
var allStationNames []StationID
var stationNameToIndex map[StationID]int
var lineSchedules []Trip
var runRoutes []RunEdge
var numAllStations int
var globalIndexToCompactBitPos map[int]int
var requiredGlobalIndicesList []int 
var compactTargetMask uint64
var numCompactBits int
var mandatoryGlobalIndicesList []int
var mandatoryIndexToBitPos    map[int]int
var mandatoryTargetMask        uint64

// var memo map[MemoKey]MemoValue
