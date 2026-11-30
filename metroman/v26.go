package metroman_client

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"tgrcode.com/china_gtfs/common"
)

// The current MetroMan app downloads an "engine" package per city. The package
// contains normalised CSV files plus engine.dat, a little endian binary blob
// holding the routing graph and timetable. This parser reproduces the same
// MetromanCity model as the legacy parser so the GTFS generators work unchanged.
//
// engine.dat layout (all u32 little endian, in this exact order):
//
//	"MM26"                       engine format version (matches the /v26/ path)
//	u32                          payload date, e.g. 20261029
//	u32 n + n*7                  StopNode(stopID, lineID, stationID, connOffset,
//	                             connCount, stopRouteOffset, stopRouteCount)
//	u32 n + n*6                  ConnectionNode(fromStop, toStop, type, fareReset,
//	                             distance, time)
//	u32 n + n*5                  SectionNode(lineID, fromStop, toStop, distance, time)
//	u32 n + n*11                 ServiceNode(id, mon, tue, wed, thu, fri, sat, sun,
//	                             workday, preHoliday, holiday)
//	u32 n + n*2                  CalendarNode(date, type)  3=holiday, 1=make-up workday
//	u32 n + n*7                  RouteNode(id, lineID, patternID, stopsOffset,
//	                             stopsCount, servicesOffset, servicesCount)
//	u32 n + n*4                  RouteServiceNode(routeID, serviceID, tripsOffset, tripsCount)
//	u32 n + n                    route stop IDs
//	u32 n + n*2                  StopRouteNode(routeID, stopIndex)
//	u32 n + n*3                  TripNode(tripID, serviceID, stopTimesOffset)
//	u32 n + n                    stop times as (arrival, departure) second pairs
//
// Stop time seconds are relative to 03:00 local time, so add 3 hours to get
// GTFS seconds since midnight. Dwell time is zero, like the legacy feed.

const (
	v26EngineMagic       = "MM26"
	v26TimeOffsetSeconds = 3 * 60 * 60
	v26MaxRows           = 10_000_000
)

// v26SlugByLegacyCode maps legacy / baidu_city_uid_to_city.csv city codes to
// the English slugs used by the v26 payload.
var v26SlugByLegacyCode = map[string]string{
	"am": "macau", "bj": "beijing", "cc": "changchun", "cd": "chengdu",
	"cq": "chongqing", "cs": "changsha", "cz": "changzhou", "dg": "dongguan",
	"dl": "dalian", "fz": "fuzhou", "gx": "kaohsiung", "gy": "guiyang",
	"gz": "guangzhou", "hb": "harbin", "hf": "hefei", "hh": "hohhot",
	"hk": "hongkong", "hz": "hangzhou", "jh": "jinhua",
	"jn": "jinan", "km": "kunming", "ly": "luoyang", "lz": "lanzhou",
	"nb": "ningbo", "nc": "nanchang", "nj": "nanjing", "nn": "nanning",
	"nt": "nantong", "qd": "qingdao", "sh": "shanghai", "sj": "shijiazhuang",
	"su": "suzhou", "sy": "shenyang", "sz": "shenzhen", "tb": "taipei",
	"tc": "taichung", "tj": "tianjin", "ty": "taiyuan", "tz": "taizhou",
	"wh": "wuhan", "wl": "urumqi", "wu": "wuhu", "wx": "wuxi",
	"wz": "wenzhou", "xa": "xian", "xm": "xiamen", "xz": "xuzhou",
	"zz": "zhengzhou",
}

// v26LegacyCodeBySlug is the reverse lookup, used to find a city's agency name.
var v26LegacyCodeBySlug = func() map[string]string {
	lookup := make(map[string]string, len(v26SlugByLegacyCode))
	for code, slug := range v26SlugByLegacyCode {
		lookup[slug] = code
	}
	return lookup
}()

// v26KeepsRawCoordinates lists cities whose coordinates are already WGS84.
// Mainland city packages store GCJ-02 coordinates, same as the legacy payload.
var v26KeepsRawCoordinates = map[string]bool{
	"hongkong": true, "macau": true, "taipei": true, "kaohsiung": true, "taichung": true,
}

func loadV26Versions() (map[string]string, error) {
	resp, err := http.Get(v26BaseURL + "/version.txt")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	reader := csv.NewReader(resp.Body)
	// Rows are "slug,date,size"; only slug and date are needed.
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	versions_lookup := make(map[string]string)
	for _, record := range records {
		if len(record) >= 2 {
			versions_lookup[record[0]] = record[1]
		}
	}
	return versions_lookup, nil
}

type v26Stop struct {
	stopID, lineID, stationID           uint32
	connectionsOffset, connectionsCount uint32
	stopRoutesOffset, stopRoutesCount   uint32
}

type v26Connection struct {
	fromStopID, toStopID, connectionType, fareReset uint32
	distance, time                                  uint32
}

type v26Section struct {
	lineID, fromStopID, toStopID, distance, time uint32
}

type v26Service struct {
	serviceID                         uint32
	mon, tue, wed, thu, fri, sat, sun uint32
	workday, preHoliday, holiday      uint32
}

type v26Calendar struct {
	date, calendarType uint32
}

type v26Route struct {
	routeID, lineID, patternID              uint32
	routeStopsOffset, routeStopsCount       uint32
	routeServicesOffset, routeServicesCount uint32
}

type v26RouteService struct {
	routeID, serviceID, tripsOffset, tripsCount uint32
}

type v26StopRoute struct {
	routeID, stopIndex uint32
}

type v26Trip struct {
	tripID, serviceID, stopTimesOffset uint32
}

type v26Engine struct {
	date          uint32
	stops         []v26Stop
	connections   []v26Connection
	sections      []v26Section
	services      []v26Service
	calendars     []v26Calendar
	routes        []v26Route
	routeServices []v26RouteService
	routeStops    []uint32
	stopRoutes    []v26StopRoute
	trips         []v26Trip
	stopTimes     []uint32
}

type v26Reader struct {
	data []byte
	pos  int
}

func (r *v26Reader) u32() (uint32, error) {
	if r.pos+4 > len(r.data) {
		return 0, io.ErrUnexpectedEOF
	}
	value := binary.LittleEndian.Uint32(r.data[r.pos:])
	r.pos += 4
	return value, nil
}

func (r *v26Reader) count(record_size int) (int, error) {
	value, err := r.u32()
	if err != nil {
		return 0, err
	}
	if value > v26MaxRows || uint64(value)*uint64(record_size) > uint64(len(r.data)-r.pos) {
		return 0, fmt.Errorf("invalid engine.dat section size %d (record size %d)", value, record_size)
	}
	return int(value), nil
}

func (r *v26Reader) u32s(n int) ([]uint32, error) {
	if n < 0 || n > len(r.data)-r.pos {
		return nil, io.ErrUnexpectedEOF
	}
	values := make([]uint32, n)
	for i := range values {
		value, err := r.u32()
		if err != nil {
			return nil, err
		}
		values[i] = value
	}
	return values, nil
}

func parseV26Engine(data []byte) (*v26Engine, error) {
	if len(data) < 8 || string(data[:4]) != v26EngineMagic {
		return nil, fmt.Errorf("engine.dat does not start with %s", v26EngineMagic)
	}

	r := &v26Reader{data: data, pos: 4}
	engine := &v26Engine{}

	var err error
	if engine.date, err = r.u32(); err != nil {
		return nil, err
	}

	read_records := func(size int, assign func([]uint32)) error {
		count, err := r.count(size)
		if err != nil {
			return err
		}
		for i := 0; i < count; i++ {
			record, err := r.u32s(size)
			if err != nil {
				return err
			}
			assign(record)
		}
		return nil
	}

	if err := read_records(7, func(v []uint32) {
		engine.stops = append(engine.stops, v26Stop{v[0], v[1], v[2], v[3], v[4], v[5], v[6]})
	}); err != nil {
		return nil, err
	}
	if err := read_records(6, func(v []uint32) {
		engine.connections = append(engine.connections, v26Connection{v[0], v[1], v[2], v[3], v[4], v[5]})
	}); err != nil {
		return nil, err
	}
	if err := read_records(5, func(v []uint32) {
		engine.sections = append(engine.sections, v26Section{v[0], v[1], v[2], v[3], v[4]})
	}); err != nil {
		return nil, err
	}
	if err := read_records(11, func(v []uint32) {
		engine.services = append(engine.services, v26Service{v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8], v[9], v[10]})
	}); err != nil {
		return nil, err
	}
	if err := read_records(2, func(v []uint32) {
		engine.calendars = append(engine.calendars, v26Calendar{v[0], v[1]})
	}); err != nil {
		return nil, err
	}
	if err := read_records(7, func(v []uint32) {
		engine.routes = append(engine.routes, v26Route{v[0], v[1], v[2], v[3], v[4], v[5], v[6]})
	}); err != nil {
		return nil, err
	}
	if err := read_records(4, func(v []uint32) {
		engine.routeServices = append(engine.routeServices, v26RouteService{v[0], v[1], v[2], v[3]})
	}); err != nil {
		return nil, err
	}

	count, err := r.count(1)
	if err != nil {
		return nil, err
	}
	if engine.routeStops, err = r.u32s(count); err != nil {
		return nil, err
	}

	if err := read_records(2, func(v []uint32) {
		engine.stopRoutes = append(engine.stopRoutes, v26StopRoute{v[0], v[1]})
	}); err != nil {
		return nil, err
	}
	if err := read_records(3, func(v []uint32) {
		engine.trips = append(engine.trips, v26Trip{v[0], v[1], v[2]})
	}); err != nil {
		return nil, err
	}

	count, err = r.count(1)
	if err != nil {
		return nil, err
	}
	if engine.stopTimes, err = r.u32s(count); err != nil {
		return nil, err
	}

	if r.pos != len(data) {
		return nil, fmt.Errorf("engine.dat has %d trailing bytes", len(data)-r.pos)
	}
	return engine, nil
}

func (s *MetromanServer) loadV26CityInternal(zip_prefix string, payload []byte, slug string) (*MetromanCity, error) {
	payload_reader, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return nil, fmt.Errorf("could not open zip reader: %v", err)
	}

	engine_payload, err := common.ReadFileFromZip(payload_reader, fmt.Sprintf("%s/engine.dat", zip_prefix))
	if err != nil {
		return nil, fmt.Errorf("could not open engine.dat: %v", err)
	}
	engine, err := parseV26Engine(engine_payload)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%d", engine.date) != zip_prefix {
		return nil, fmt.Errorf("engine.dat version %d does not match package directory %s", engine.date, zip_prefix)
	}

	// Lines
	line_rows, err := readV26CSV(payload_reader, fmt.Sprintf("%s/lines.csv", zip_prefix))
	if err != nil {
		return nil, err
	}
	lines := make([]*MetromanLine, len(line_rows))
	for i, row := range line_rows {
		color := v26Field(row, 7)
		if color != "" {
			color = "#" + color
		}
		lines[i] = &MetromanLine{
			Code:            v26Field(row, 1),
			EnglishName:     v26Field(row, 10),
			SimplifiedName:  v26Field(row, 11),
			TraditionalName: v26Field(row, 12),
			JapaneseName:    v26Field(row, 13),
			ShortName:       v26Field(row, 3),
			Color:           color,
			Stations:        []*MetromanStation{},
			StationPaths:    map[string][]common.Coordinate{},
		}
	}

	// Agencies. A city can list several (e.g. Beijing Subway + Beijing MTR), but
	// the GTFS generators model one agency per feed like the legacy payload.
	agency_id, agency_name := "", ""
	agency_rows, err := readV26CSV(payload_reader, fmt.Sprintf("%s/agencies.csv", zip_prefix))
	if err != nil {
		return nil, err
	}
	if len(agency_rows) > 0 {
		agency_id = v26Field(agency_rows[0], 0)
		agency_name = v26Field(agency_rows[0], 6)
	}

	// Stations. Coordinates are GCJ-02 on the mainland and WGS84 elsewhere.
	station_rows, err := readV26CSV(payload_reader, fmt.Sprintf("%s/stations.csv", zip_prefix))
	if err != nil {
		return nil, err
	}
	keep_raw_coords := v26KeepsRawCoordinates[slug]
	stations := make([]*MetromanStation, len(station_rows))
	stations_by_name := make(map[string]*MetromanStation)
	stations_by_code := make(map[string]*MetromanStation)
	for i, row := range station_rows {
		coord := common.Coordinate{
			Lat: v26Float(v26Field(row, 2)),
			Lng: v26Float(v26Field(row, 3)),
		}
		if !keep_raw_coords {
			coord = s.ChinaHandler.GCJ02ToWGS84(coord)
		}

		station := &MetromanStation{
			Code:             v26Field(row, 0),
			Index:            i,
			EnglishName:      v26Field(row, 9),
			SimplifiedName:   v26Field(row, 1),
			TraditionalName:  v26Field(row, 11),
			JapaneseName:     v26Field(row, 12),
			EnglishShortName: v26Field(row, 7),
			ShortName:        v26Field(row, 6),
			Lat:              coord.Lat,
			Lng:              coord.Lng,
			SubwayMapX:       v26Int(v26Field(row, 4)),
			SubwayMapY:       v26Int(v26Field(row, 5)),
		}
		stations[i] = station
		stations_by_name[station.SimplifiedName] = station
		stations_by_code[station.Code] = station
	}

	// Map engine stop IDs (platforms) to GTFS stations. Several platforms may
	// share a station, so trips collapse them to the station code.
	stop_to_station := make([]*MetromanStation, len(engine.stops))
	for i, stop := range engine.stops {
		if int(stop.stationID) < len(stations) {
			stop_to_station[i] = stations[stop.stationID]
		}
	}

	// Services / calendar flags
	service_rows, err := readV26CSV(payload_reader, fmt.Sprintf("%s/services.csv", zip_prefix))
	if err != nil {
		return nil, err
	}
	schedule_def := make(map[string]*MetromanSchedule)
	service_code_by_id := make([]string, len(engine.services))
	for i := range engine.services {
		var schedule *MetromanSchedule
		if i < len(service_rows) {
			row := service_rows[i]
			schedule = &MetromanSchedule{
				Code:        v26Field(row, 0),
				Workdays:    v26Field(row, 8) == "1",
				PreHolidays: v26Field(row, 9) == "1",
				Holidays:    v26Field(row, 10) == "1",
			}
			for day := 0; day < 7; day++ {
				if v26Field(row, 1+day) == "1" {
					schedule.DaysOfWeek[day] = 1
				}
			}
		} else {
			// Defensive: derive a schedule from the engine if services.csv is short.
			service := engine.services[i]
			schedule = &MetromanSchedule{
				Code:        fmt.Sprintf("service_%d", i),
				Workdays:    service.workday == 1,
				PreHolidays: service.preHoliday == 1,
				Holidays:    service.holiday == 1,
			}
			days := [7]uint32{service.mon, service.tue, service.wed, service.thu, service.fri, service.sat, service.sun}
			for day, value := range days {
				if value == 1 {
					schedule.DaysOfWeek[day] = 1
				}
			}
		}
		service_code_by_id[i] = schedule.Code
		schedule_def[schedule.Code] = schedule
	}
	// Keep schedules that have no engine service node (unused, but valid GTFS ids).
	for i := len(engine.services); i < len(service_rows); i++ {
		row := service_rows[i]
		schedule := &MetromanSchedule{
			Code:        v26Field(row, 0),
			Workdays:    v26Field(row, 8) == "1",
			PreHolidays: v26Field(row, 9) == "1",
			Holidays:    v26Field(row, 10) == "1",
		}
		for day := 0; day < 7; day++ {
			if v26Field(row, 1+day) == "1" {
				schedule.DaysOfWeek[day] = 1
			}
		}
		schedule_def[schedule.Code] = schedule
	}

	// Holidays and make-up working days
	holidays := []MetromanDate{}
	workdays := []MetromanDate{}
	calendar_rows, err := readV26CSV(payload_reader, fmt.Sprintf("%s/calendars.csv", zip_prefix))
	if err != nil {
		return nil, err
	}
	for _, row := range calendar_rows {
		date := v26Int(v26Field(row, 0))
		date_value := MetromanDate{Year: date / 10000, Month: (date / 100) % 100, Day: date % 100}
		switch v26Field(row, 1) {
		case "hol", "3":
			holidays = append(holidays, date_value)
		case "wrk", "1":
			workdays = append(workdays, date_value)
		}
	}

	// Patterns
	pattern_rows, err := readV26CSV(payload_reader, fmt.Sprintf("%s/patterns.csv", zip_prefix))
	if err != nil {
		return nil, err
	}
	type v26Pattern struct {
		code        string
		line_id     int
		direction   int
		english     string
		simplified  string
		traditional string
		japanese    string
		stop_ids    []int
	}
	patterns := make([]v26Pattern, len(pattern_rows))
	for i, row := range pattern_rows {
		patterns[i] = v26Pattern{
			code:        v26Field(row, 0),
			line_id:     v26Int(v26Field(row, 1)),
			direction:   v26Int(v26Field(row, 2)),
			english:     v26Field(row, 4),
			simplified:  v26Field(row, 5),
			traditional: v26Field(row, 6),
			japanese:    v26Field(row, 7),
			stop_ids:    v26PipeInts(v26Field(row, 9)),
		}
	}

	// Geometry. geo_paths maps ordered stop pairs to a window in geo_points.
	geo_point_rows, err := readV26CSV(payload_reader, fmt.Sprintf("%s/geo_points.csv", zip_prefix))
	if err != nil {
		return nil, err
	}
	geo_points := make([]common.Coordinate, len(geo_point_rows))
	for i, row := range geo_point_rows {
		coord := common.Coordinate{Lat: v26Float(v26Field(row, 0)), Lng: v26Float(v26Field(row, 1))}
		if !keep_raw_coords {
			coord = s.ChinaHandler.GCJ02ToWGS84(coord)
		}
		geo_points[i] = coord
	}
	geo_path_rows, err := readV26CSV(payload_reader, fmt.Sprintf("%s/geo_paths.csv", zip_prefix))
	if err != nil {
		return nil, err
	}
	geo_paths := make(map[[2]int][]common.Coordinate, len(geo_path_rows))
	for _, row := range geo_path_rows {
		from, to := v26Int(v26Field(row, 0)), v26Int(v26Field(row, 1))
		start, count := v26Int(v26Field(row, 2)), v26Int(v26Field(row, 3))
		if start < 0 || count <= 0 || start+count > len(geo_points) {
			continue
		}
		coords := make([]common.Coordinate, count)
		copy(coords, geo_points[start:start+count])
		geo_paths[[2]int{from, to}] = coords
	}

	// Build one GTFS route per pattern. The engine splits a pattern into
	// short-turn variants (RouteNode); they are merged here so the trip IDs stay
	// unique and each trip keeps its own stop sequence.
	routes := make([]*MetromanRoute, 0, len(patterns))
	route_by_pattern := make(map[int]*MetromanRoute)
	schedule_index_by_route := make(map[*MetromanRoute]map[string]int)

	line_by_id := func(id uint32) *MetromanLine {
		if int(id) < len(lines) {
			return lines[id]
		}
		return nil
	}

	route_stops := func(route v26Route) []uint32 {
		start, end := int(route.routeStopsOffset), int(route.routeStopsOffset+route.routeStopsCount)
		if start < 0 || end > len(engine.routeStops) {
			return nil
		}
		return engine.routeStops[start:end]
	}

	// Convert engine stop IDs to stations, collapsing platforms of one station.
	stops_to_stations := func(stop_ids []uint32) []*MetromanStation {
		result := make([]*MetromanStation, 0, len(stop_ids))
		for _, stop_id := range stop_ids {
			if int(stop_id) >= len(stop_to_station) {
				continue
			}
			station := stop_to_station[stop_id]
			if station == nil {
				continue
			}
			if len(result) > 0 && result[len(result)-1].Code == station.Code {
				continue
			}
			result = append(result, station)
		}
		return result
	}

	for _, engine_route := range engine.routes {
		pattern_id := int(engine_route.patternID)
		if pattern_id < 0 || pattern_id >= len(patterns) {
			continue
		}
		pattern := patterns[pattern_id]

		route := route_by_pattern[pattern_id]
		if route == nil {
			route = &MetromanRoute{
				Code:            pattern.code,
				EnglishName:     pattern.english,
				SimplifiedName:  pattern.simplified,
				TraditionalName: pattern.traditional,
				JapaneseName:    pattern.japanese,
				Line:            line_by_id(engine_route.lineID),
				IdxWithinLine:   pattern.direction,
				Stations:        []*MetromanStation{},
				Schedules:       []*MetromanSchedule{},
				Trips:           [][]MetromanTrip{},
			}
			route_by_pattern[pattern_id] = route
			routes = append(routes, route)
			schedule_index_by_route[route] = map[string]int{}
		}

		// Use the longest variant as the route's canonical stop list. It only
		// drives shapes.txt; stop_times.txt uses each trip's own visit list.
		variant_stations := stops_to_stations(route_stops(engine_route))
		if len(variant_stations) > len(route.Stations) {
			route.Stations = variant_stations
		}

		services_start := int(engine_route.routeServicesOffset)
		services_end := services_start + int(engine_route.routeServicesCount)
		if services_start < 0 || services_end > len(engine.routeServices) {
			continue
		}
		for _, route_service := range engine.routeServices[services_start:services_end] {
			service_id := int(route_service.serviceID)
			if service_id < 0 || service_id >= len(service_code_by_id) {
				continue
			}
			service_code := service_code_by_id[service_id]
			schedule := schedule_def[service_code]
			if schedule == nil {
				continue
			}

			schedule_idx, exists := schedule_index_by_route[route][service_code]
			if !exists {
				schedule_idx = len(route.Schedules)
				schedule_index_by_route[route][service_code] = schedule_idx
				route.Schedules = append(route.Schedules, schedule)
				route.Trips = append(route.Trips, []MetromanTrip{})
			}

			trips_start := int(route_service.tripsOffset)
			trips_end := trips_start + int(route_service.tripsCount)
			if trips_start < 0 || trips_end > len(engine.trips) {
				continue
			}
			for _, trip := range engine.trips[trips_start:trips_end] {
				visits, err := v26TripVisits(trip, route_stops(engine_route), stop_to_station, engine.stopTimes)
				if err != nil {
					return nil, err
				}
				route.Trips[schedule_idx] = append(route.Trips[schedule_idx], MetromanTrip{Visits: visits})
			}
		}
	}

	// Sort trips by departure so trips.txt and stop_times.txt agree on trip IDs.
	for _, route := range routes {
		for _, trips := range route.Trips {
			slices.SortStableFunc(trips, func(a, b MetromanTrip) int {
				if len(a.Visits) == 0 || len(b.Visits) == 0 {
					return len(a.Visits) - len(b.Visits)
				}
				return a.Visits[0].ArrivalAndDepartMinutes - b.Visits[0].ArrivalAndDepartMinutes
			})
		}
	}

	// Line stop lists and shape geometry
	for _, pattern := range patterns {
		if pattern.line_id < 0 || pattern.line_id >= len(lines) {
			continue
		}
		line := lines[pattern.line_id]
		v26AddLineStations(line, pattern.stop_ids, stop_to_station)
		v26AddLineShapes(line, pattern.stop_ids, stop_to_station, geo_paths)
	}
	for _, engine_route := range engine.routes {
		if int(engine_route.lineID) >= len(lines) {
			continue
		}
		stop_ids := make([]int, 0, engine_route.routeStopsCount)
		for _, stop_id := range route_stops(engine_route) {
			stop_ids = append(stop_ids, int(stop_id))
		}
		v26AddLineShapes(lines[engine_route.lineID], stop_ids, stop_to_station, geo_paths)
	}

	// Fares: fares.csv rows reference station IDs and a cash fare matrix.
	fare_matrices, fare_matrix_stations, err := s.loadV26Fares(payload_reader, zip_prefix, stations)
	if err != nil {
		return nil, err
	}

	return &MetromanCity{
		Lines:              lines,
		Routes:             routes,
		Stations:           stations,
		StationsByName:     stations_by_name,
		StationsByCode:     stations_by_code,
		FareMatrices:       fare_matrices,
		FareMatrixStations: fare_matrix_stations,
		Holidays:           holidays,
		Workdays:           workdays,
		AgencyID:           agency_id,
		AgencyName:         agency_name,
		ScheduleDef:        schedule_def,
	}, nil
}

func v26TripVisits(trip v26Trip, stop_ids []uint32, stop_to_station []*MetromanStation, stop_times []uint32) ([]MetromanStationVisit, error) {
	offset := int(trip.stopTimesOffset)
	if offset < 0 || offset+2*len(stop_ids) > len(stop_times) {
		return nil, fmt.Errorf("trip %d has an invalid stop time offset %d", trip.tripID, offset)
	}
	visits := make([]MetromanStationVisit, 0, len(stop_ids))
	for i, stop_id := range stop_ids {
		if int(stop_id) >= len(stop_to_station) || stop_to_station[stop_id] == nil {
			continue
		}
		// The engine stores (arrival, departure) pairs; dwell is always zero.
		seconds := stop_times[offset+2*i]
		visits = append(visits, MetromanStationVisit{
			Station:                 stop_to_station[stop_id],
			ArrivalAndDepartMinutes: (int(seconds) + v26TimeOffsetSeconds) / 60,
		})
	}
	return visits, nil
}

func v26AddLineStations(line *MetromanLine, stop_ids []int, stop_to_station []*MetromanStation) {
	seen := make(map[string]bool)
	for _, stop_id := range stop_ids {
		if stop_id < 0 || stop_id >= len(stop_to_station) || stop_to_station[stop_id] == nil {
			continue
		}
		station := stop_to_station[stop_id]
		if seen[station.Code] {
			continue
		}
		seen[station.Code] = true
		line.Stations = append(line.Stations, station)
	}
}

func v26AddLineShapes(line *MetromanLine, stop_ids []int, stop_to_station []*MetromanStation, geo_paths map[[2]int][]common.Coordinate) {
	for i := 0; i+1 < len(stop_ids); i++ {
		from_id, to_id := stop_ids[i], stop_ids[i+1]
		if from_id < 0 || to_id < 0 || from_id >= len(stop_to_station) || to_id >= len(stop_to_station) {
			continue
		}
		from, to := stop_to_station[from_id], stop_to_station[to_id]
		if from == nil || to == nil || from.Code == to.Code {
			continue
		}
		key := fmt.Sprintf("%s_%s", from.Code, to.Code)
		if _, exists := line.StationPaths[key]; exists {
			continue
		}
		if coords, exists := geo_paths[[2]int{from_id, to_id}]; exists {
			line.StationPaths[key] = coords
		}
	}
}

func (s *MetromanServer) loadV26Fares(payload_reader *zip.Reader, zip_prefix string, stations []*MetromanStation) ([]*[][]int, [][]*MetromanStation, error) {
	fare_rows, err := readV26CSV(payload_reader, fmt.Sprintf("%s/fares.csv", zip_prefix))
	if err != nil {
		return nil, nil, err
	}

	fare_matrices := []*[][]int{}
	fare_matrix_stations := [][]*MetromanStation{}
	for _, row := range fare_rows {
		// id, line ids, station ids, cash matrix, ?, IC matrix, ...
		matrix_file := v26Field(row, 3)
		if matrix_file == "" {
			continue
		}
		station_ids := v26PipeInts(v26Field(row, 2))
		if len(station_ids) == 0 {
			continue
		}

		matrix, err := readV26IntMatrix(payload_reader, fmt.Sprintf("%s/%s", zip_prefix, matrix_file))
		if err != nil {
			return nil, nil, err
		}
		if len(matrix) != len(station_ids) {
			return nil, nil, fmt.Errorf("fare matrix %s has %d rows but %d stations", matrix_file, len(matrix), len(station_ids))
		}

		// Some cities repeat a station in the fare list (e.g. Dongguan lists its
		// interchange twice). Rows/columns are identical, so keep the first one.
		unique_ids := []int{}
		matrix_indexes := []int{}
		seen := make(map[int]bool)
		for i, station_id := range station_ids {
			if station_id < 0 || station_id >= len(stations) {
				return nil, nil, fmt.Errorf("fare matrix %s references unknown station %d", matrix_file, station_id)
			}
			if seen[station_id] {
				continue
			}
			seen[station_id] = true
			unique_ids = append(unique_ids, station_id)
			matrix_indexes = append(matrix_indexes, i)
		}

		reduced := make([][]int, len(unique_ids))
		for y, source_row := range matrix_indexes {
			if len(matrix[source_row]) != len(station_ids) {
				return nil, nil, fmt.Errorf("fare matrix %s is not square", matrix_file)
			}
			reduced[y] = make([]int, len(unique_ids))
			for x, source_col := range matrix_indexes {
				reduced[y][x] = matrix[source_row][source_col]
			}
		}

		fare_stations := make([]*MetromanStation, len(unique_ids))
		for i, station_id := range unique_ids {
			fare_stations[i] = stations[station_id]
		}

		fare_matrices = append(fare_matrices, &reduced)
		fare_matrix_stations = append(fare_matrix_stations, fare_stations)
	}

	return fare_matrices, fare_matrix_stations, nil
}

// readV26CSV reads a CSV from the city package. The new files are headerless and
// some rows have a variable number of trailing fields, so field counts are not
// enforced.
func readV26CSV(payload_reader *zip.Reader, filename string) ([][]string, error) {
	contents, err := common.ReadFileFromZip(payload_reader, filename)
	if err != nil {
		return nil, err
	}
	reader := csv.NewReader(bytes.NewReader(contents))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	return reader.ReadAll()
}

func readV26IntMatrix(payload_reader *zip.Reader, filename string) ([][]int, error) {
	contents, err := common.ReadFileFromZip(payload_reader, filename)
	if err != nil {
		return nil, err
	}
	rows := strings.Split(strings.ReplaceAll(string(contents), "\r\n", "\n"), "\n")
	matrix := [][]int{}
	for _, row := range rows {
		if strings.TrimSpace(row) == "" {
			continue
		}
		fields := strings.Split(row, ",")
		values := make([]int, len(fields))
		for i, field := range fields {
			values[i] = v26Int(field)
		}
		matrix = append(matrix, values)
	}
	return matrix, nil
}

func v26Field(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[index])
}

func v26Int(value string) int {
	parsed, _ := strconv.Atoi(strings.TrimSpace(value))
	return parsed
}

func v26Float(value string) float64 {
	parsed, _ := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return parsed
}

func v26PipeInts(value string) []int {
	if value == "" {
		return nil
	}
	fields := strings.Split(value, "|")
	values := make([]int, 0, len(fields))
	for _, field := range fields {
		values = append(values, v26Int(field))
	}
	return values
}
