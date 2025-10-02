package main

type AbsTime int       // minutes since a conceptual day start
type StationID string  // station key
type LineAbbr string   // line/route key (Y, R, B, G, O, BUS, OAK, RUN)

type TripStop struct {
	Station StationID
	Time    AbsTime // absolute minutes; monotonically non-decreasing within a trip
}

type Trip struct {
	Agency   string
	LineAbbr string
	Stops    []TripStop
}

type RunEdge struct {
	FromStation StationID
	ToStation   StationID
	TravelTime  AbsTime // minutes
}

type SimplifiedGraph struct {
	Adjacency map[StationID][]SimplifiedEdge
	Critical  map[StationID]bool
}

type SimplifiedEdge struct {
	FromStation   StationID
	ToStation     StationID
	LineAbbr      LineAbbr
	Agency        string
	DepartureTime AbsTime
	ArrivalTime   AbsTime
	TravelTime    AbsTime
}

// Dijkstra state across the “visit all” product space.
type State struct {
	CurrentTime       AbsTime
	CurrentStationIdx int
	VisitedMask       uint64
	LastAgency 		string

	Prev   *StateEdge // backpointer
	Index  int        // heap index
	GScore AbsTime    // elapsed = CurrentTime - StartTime for priority
}

type StateEdge struct {
	Edge 		*SimplifiedEdge
	Prev        *StateEdge
}

// Global registries
var (
	allStationNames       []StationID
	stationNameToIndex    map[StationID]int
	lineSchedules         []Trip
	runRoutes             []RunEdge
	numAllStations        int
	requiredGlobalIndices []int
	globalIndexToBit      map[int]int

	// required masks
	requiredMask uint64 // union of terminus + mandatory
	terminusMask uint64 // terminus-only
	mandatoryMask uint64 // mandatory-only
)

const (
	MinTransfer AbsTime = 1 // 1 minute transfer penalty when switching vehicles/agencies
)