package metroman_client

import (
	"tgrcode.com/baidu_client"
	"tgrcode.com/china_gtfs/common"
)

type MetromanServer struct {
	CityZips      map[string][]byte
	Cities        map[string]*MetromanCity
	ZipDateLookup map[string]string

	ChinaHandler *common.ChinaHandler

	BaiduServer *baidu_client.BaiduServer

	// Payload format selected by the caller, see PayloadFormat
	format PayloadFormat

	// Version indexes for both payload generations, keyed by their own city keys
	legacyVersions map[string]string
	v26Versions    map[string]string
}

type MetromanDate struct {
	Year  int
	Month int
	Day   int
}

type MetromanSchedule struct {
	Code       string
	DaysOfWeek [7]int

	// Service flags from schedule.csv/services.csv
	Holidays    bool // Runs on public holidays
	Workdays    bool // Runs on make-up working weekends
	PreHolidays bool // Runs on the day before a holiday
}

type MetromanCity struct {
	Lines  []*MetromanLine
	Routes []*MetromanRoute

	// Heuristic key for stations is SimplifiedName, will be experimenting
	Stations       []*MetromanStation
	StationsByName map[string]*MetromanStation
	StationsByCode map[string]*MetromanStation

	StationExitsByCode map[string][]*MetromanExit

	FareMatrices       []*[][]int
	FareMatrixStations [][]*MetromanStation

	Holidays []MetromanDate
	// Workdays are make-up working days that fall on a weekend. Only the v26
	// payload describes these, the legacy payload leaves the slice empty.
	Workdays []MetromanDate

	AgencyID   string
	AgencyName string

	ScheduleDef map[string]*MetromanSchedule
}

type MetromanStation struct {
	Code  string
	Index int // Assigned by us

	EnglishName      string
	SimplifiedName   string
	TraditionalName  string
	JapaneseName     string
	EnglishShortName string

	ShortName string

	Lat float64
	Lng float64

	SubwayMapX int
	SubwayMapY int
}

type MetromanLine struct {
	Code string

	EnglishName     string
	SimplifiedName  string
	TraditionalName string
	JapaneseName    string

	ShortName string

	Color string

	Stations []*MetromanStation
	// Just a simple lookup table for paths between stations
	StationPaths map[string][]common.Coordinate
}

type MetromanRoute struct {
	Code string

	EnglishName     string
	SimplifiedName  string
	TraditionalName string
	JapaneseName    string

	Stations               []*MetromanStation
	StationToScheduleIndex map[int]int // Station index -> index within schedule (schedule is not in order, is actually in sorted order)
	Line                   *MetromanLine
	IdxWithinLine          int
	Schedules              []*MetromanSchedule
	Trips                  [][]MetromanTrip // Set of trips for each schedule
}

type MetromanTrip struct {
	TripEnded bool
	Visits    []MetromanStationVisit
}

type MetromanStationVisit struct {
	Station                 *MetromanStation
	ArrivalAndDepartMinutes int
	//NextArrivalMinutes int
}

// Exits include toilets, may exclude outright for now
type MetromanExit struct {
	Code string

	SimplifiedName        string
	SimplifiedDescription string
}
