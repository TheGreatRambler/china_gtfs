package metroman_client

import (
	"fmt"
	"strings"
	"time"
)

// MetromanRouteResult describes a single scheduled trip segment between two
// stations of a line, with concrete departure and arrival times.
type MetromanRouteResult struct {
	StartTime time.Time
	EndTime   time.Time
	Color     string
}

// CleanLineName normalizes a Baidu line name so it matches the MetroMan line
// naming scheme (e.g. "地铁2号线(东西线)" -> "2号线").
func (s *MetromanServer) CleanLineName(input_line_name string) string {
	// Have to remove redundant "地铁"
	input_line_name = strings.ReplaceAll(input_line_name, "地铁", "")

	// Have to remove redundant "轨道交通"
	input_line_name = strings.ReplaceAll(input_line_name, "轨道交通", "")

	// if I find this ("line" in Chinese), just use it
	line_index := strings.Index(input_line_name, "号线")
	if line_index == -1 {
		// Need to clean line name for MetroMan, usually just means exclude everything after "("
		parenthese_index := strings.Index(input_line_name, "(")
		if parenthese_index == -1 {
			return input_line_name
		} else {
			return input_line_name[:parenthese_index]
		}
	} else {
		// Include the "号线"
		return input_line_name[:line_index+len([]byte("号线"))]
	}
}

// city loads a city, downloading it first if necessary.
func (s *MetromanServer) city(code string) (*MetromanCity, error) {
	city, ok := s.Cities[code]
	if !ok {
		if err := s.LoadCity(code); err != nil {
			return nil, err
		}

		// Now get the city
		city = s.Cities[code]
	}

	return city, nil
}

// HasLine reports whether the given city contains a line with the given name.
func (s *MetromanServer) HasLine(city_code string, line_name string) (bool, error) {
	city, err := s.city(city_code)
	if err != nil {
		return false, err
	}

	// Iterate through the lines and see if there's a line with our name
	for _, line := range city.Lines {
		if line.SimplifiedName == line_name {
			return true, nil
		}
	}

	return false, nil
}

func (s *MetromanServer) GetRouteByNameDownload(city_code string, departure time.Time, line_name string, start string, end string) (MetromanRouteResult, error) {
	city, err := s.city(city_code)
	if err != nil {
		return MetromanRouteResult{}, err
	}

	return city.GetRouteByName(start, end, departure, line_name)
}

func (s *MetromanServer) GetRouteByNameDownloadArrival(city_code string, arrive time.Time, line_name string, start string, end string) (MetromanRouteResult, error) {
	city, err := s.city(city_code)
	if err != nil {
		return MetromanRouteResult{}, err
	}

	return city.GetRouteByNameArrival(start, end, arrive, line_name)
}

// routeScheduleIndices returns the indices into a route's trips that belong to
// a schedule running on the given (Shanghai) date. If no schedule matches the
// weekday, all schedules are searched instead.
func routeScheduleIndices(route *MetromanRoute, date time.Time) []int {
	weekday := (int(date.Weekday()) + 6) % 7 // Monday == 0

	matched := []int{}
	for i, schedule := range route.Schedules {
		if i >= len(route.Trips) {
			break
		}
		if schedule != nil && schedule.DaysOfWeek[weekday] == 1 {
			matched = append(matched, i)
		}
	}

	if len(matched) == 0 {
		for i := range route.Trips {
			matched = append(matched, i)
		}
	}

	return matched
}

// tripVisitPositions returns the visit positions of the start and end stations
// within a trip, and whether the trip visits the start before the end.
func tripVisitPositions(trip MetromanTrip, start_code string, end_code string) (int, int, bool) {
	start_pos := -1
	end_pos := -1

	for i, visit := range trip.Visits {
		if visit.Station == nil {
			continue
		}
		if visit.Station.Code == start_code && start_pos == -1 {
			start_pos = i
		}
		if visit.Station.Code == end_code && end_pos == -1 {
			end_pos = i
		}
	}

	if start_pos == -1 || end_pos == -1 || start_pos >= end_pos {
		return -1, -1, false
	}

	return start_pos, end_pos, true
}

func (s *MetromanCity) GetRouteByName(start string, end string, departure time.Time, line_name string) (MetromanRouteResult, error) {
	if start == end {
		return MetromanRouteResult{}, fmt.Errorf("stations cannot be the same")
	}

	// Load Shanghai time
	shanghai_time, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return MetromanRouteResult{}, err
	}

	// Convert departure time to minute number that MetroMan internally uses
	departure_shanghai := departure.In(shanghai_time)
	depart := departure_shanghai.Hour()*60 + departure_shanghai.Minute()

	// Construct base time, used later
	midnight_shanghai := time.Date(departure_shanghai.Year(),
		departure_shanghai.Month(),
		departure_shanghai.Day(), 0, 0, 0, 0, shanghai_time)

	start_entry, ok := s.StationsByName[start]
	if !ok {
		return MetromanRouteResult{}, fmt.Errorf("station with name '%s' could not be found", start)
	}

	end_entry, ok := s.StationsByName[end]
	if !ok {
		return MetromanRouteResult{}, fmt.Errorf("station with name '%s' could not be found", end)
	}

	// Find the first trip on the line that departs the start station at or
	// after the requested departure time
	found := false
	best_start_minutes := -1
	var result MetromanRouteResult
	for _, route := range s.Routes {
		if route.Line == nil || route.Line.SimplifiedName != line_name {
			continue
		}

		for _, schedule_idx := range routeScheduleIndices(route, departure_shanghai) {
			for _, trip := range route.Trips[schedule_idx] {
				start_pos, end_pos, ok := tripVisitPositions(trip, start_entry.Code, end_entry.Code)
				if !ok {
					continue
				}

				start_minutes := trip.Visits[start_pos].ArrivalAndDepartMinutes
				end_minutes := trip.Visits[end_pos].ArrivalAndDepartMinutes
				if start_minutes >= depart && (!found || start_minutes < best_start_minutes) {
					found = true
					best_start_minutes = start_minutes
					result = MetromanRouteResult{
						StartTime: midnight_shanghai.Add(time.Duration(start_minutes) * time.Minute),
						EndTime:   midnight_shanghai.Add(time.Duration(end_minutes) * time.Minute),
						Color:     route.Line.Color,
					}
				}
			}
		}
	}

	if !found {
		return MetromanRouteResult{}, fmt.Errorf("no line found")
	}

	return result, nil
}

func (s *MetromanCity) GetRouteByNameArrival(start string, end string, arrival time.Time, line_name string) (MetromanRouteResult, error) {
	if start == end {
		return MetromanRouteResult{}, fmt.Errorf("stations cannot be the same")
	}

	// Load Shanghai time
	shanghai_time, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return MetromanRouteResult{}, err
	}

	// Convert arrival time to minute number that MetroMan internally uses
	arrival_shanghai := arrival.In(shanghai_time)
	arrive := arrival_shanghai.Hour()*60 + arrival_shanghai.Minute()

	// Construct base time, used later
	midnight_shanghai := time.Date(arrival_shanghai.Year(),
		arrival_shanghai.Month(),
		arrival_shanghai.Day(), 0, 0, 0, 0, shanghai_time)

	start_entry, ok := s.StationsByName[start]
	if !ok {
		return MetromanRouteResult{}, fmt.Errorf("station with name '%s' could not be found", start)
	}

	end_entry, ok := s.StationsByName[end]
	if !ok {
		return MetromanRouteResult{}, fmt.Errorf("station with name '%s' could not be found", end)
	}

	// Find the last trip on the line that arrives at the end station before
	// the requested arrival time
	found := false
	best_end_minutes := -1
	var result MetromanRouteResult
	for _, route := range s.Routes {
		if route.Line == nil || route.Line.SimplifiedName != line_name {
			continue
		}

		for _, schedule_idx := range routeScheduleIndices(route, arrival_shanghai) {
			for _, trip := range route.Trips[schedule_idx] {
				start_pos, end_pos, ok := tripVisitPositions(trip, start_entry.Code, end_entry.Code)
				if !ok {
					continue
				}

				start_minutes := trip.Visits[start_pos].ArrivalAndDepartMinutes
				end_minutes := trip.Visits[end_pos].ArrivalAndDepartMinutes
				if end_minutes < arrive && (!found || end_minutes > best_end_minutes) {
					found = true
					best_end_minutes = end_minutes
					result = MetromanRouteResult{
						StartTime: midnight_shanghai.Add(time.Duration(start_minutes) * time.Minute),
						EndTime:   midnight_shanghai.Add(time.Duration(end_minutes) * time.Minute),
						Color:     route.Line.Color,
					}
				}
			}
		}
	}

	// Time is before the first available train, just search by departure instead
	if !found {
		return s.GetRouteByName(start, end, arrival, line_name)
	}

	return result, nil
}
