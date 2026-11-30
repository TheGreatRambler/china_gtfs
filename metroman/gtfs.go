package metroman_client

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"slices"
	"time"

	"tgrcode.com/baidu_client"
)

func (s *MetromanServer) GenerateStopsTXT(code string, full bool) (string, error) {
	city, exists := s.Cities[code]
	if !exists {
		return "", fmt.Errorf("city %v not loaded", code)
	}

	var buf bytes.Buffer
	csv_writer := csv.NewWriter(&buf)

	// Header
	if err := csv_writer.Write([]string{
		"stop_id", "stop_code", "stop_name", "tts_stop_name", "stop_desc",
		"stop_lat", "stop_lon", "zone_id", "stop_url", "location_type",
		"parent_station", "stop_timezone", "wheelchair_boarding",
		"level_id", "platform_code", "stop_access",
	}); err != nil {
		return "", err
	}

	for station_code, station := range city.StationsByCode {
		url := ""
		use_autocomplete_fallback := false

		if full {
			autocomplete, err := s.BaiduServer.GetAutocomplete(code, station.SimplifiedName)
			if err != nil {
				use_autocomplete_fallback = true
			} else {
				entry, found := baidu_client.GetAutocompleteStation(autocomplete)
				if !found {
					use_autocomplete_fallback = true
				} else {
					url = fmt.Sprintf(
						"https://map.baidu.com/poi//@0,0?uid=%s&info_merge=1&isBizPoi=false&ugc_type=3&ugc_ver=1&device_ratio=2&compat=1&pcevaname=pc4.1&querytype=detailConInfo&da_src=shareurl", entry.UID)
				}
			}
		}

		if use_autocomplete_fallback {
			//fmt.Printf("Try typing autocomplete fallback for %s\n", station.EnglishName)

			// Try typing autocomplete, uses a heuristic
			autocomplete_typing, err := s.BaiduServer.GetAutocompleteType(station.SimplifiedName)
			if err != nil {
				return "", fmt.Errorf("could not get autocomplete type from baidu for \"%s\": %v", station.SimplifiedName, err)
			}

			station_uid, found := baidu_client.GetAutocompleteTypeStation(autocomplete_typing)
			if !found {
				return "", fmt.Errorf("could not get station from either autocomplete approach for \"%s\"", station.SimplifiedName)
			} else {
				url = fmt.Sprintf(
					"https://map.baidu.com/poi//@0,0?uid=%s&info_merge=1&isBizPoi=false&ugc_type=3&ugc_ver=1&device_ratio=2&compat=1&pcevaname=pc4.1&querytype=detailConInfo&da_src=shareurl", station_uid)
			}
		}

		record := []string{
			station_code,           // stop_id (potentially internal to MetroMan)
			station.SimplifiedName, // stop_code (potentially not true for cities other than Beijing)
			station.EnglishName,    // stop_name
			"",                     // tts_stop_name
			"",                     // stop_desc
			fmt.Sprintf("%f", station.Lat),
			fmt.Sprintf("%f", station.Lng),
			fmt.Sprintf("zone_%s", station_code), // Peculiarity of GTFS: fares cannot be specified by distance, this must be done instead
			url,
			"0",             // location_type
			"",              // parent_station
			"Asia/Shanghai", // stop_timezone
			"0",             // wheelchair_boarding
			"",              // level_id
			"",              // platform_code
			"",              // stop_access
		}

		if err := csv_writer.Write(record); err != nil {
			return "", err
		}
	}

	csv_writer.Flush()
	if err := csv_writer.Error(); err != nil {
		return "", err
	}

	return buf.String(), nil
}

func (s *MetromanServer) GenerateFaresTXT(code string, full bool) (string, string, error) {
	city, exists := s.Cities[code]
	if !exists {
		return "", "", fmt.Errorf("city %v not loaded", code)
	}

	// You pay 3 generally if you enter and exit the subway: https://www.reddit.com/r/shanghai/comments/18lrq74/enter_exit_same_metro_station_what_happens/

	// Will be using GTFS fares v1 and generating every station to station pair in one direction
	// TODO only do one direction optimization if the fare matrix is mirrored, for now assuming it

	var rules_buf bytes.Buffer
	var attrs_buf bytes.Buffer
	rules_writer := csv.NewWriter(&rules_buf)
	attrs_writer := csv.NewWriter(&attrs_buf)

	// fare_rules.txt header
	if err := rules_writer.Write([]string{
		"fare_id", "route_id", "origin_id", "destination_id", "contains_id",
	}); err != nil {
		return "", "", err
	}

	// fare_attributes.txt header
	if err := attrs_writer.Write([]string{
		"fare_id", "price", "currency_type", "payment_method", "transfers", "agency_id", "transfer_duration",
	}); err != nil {
		return "", "", err
	}

	for i, fare_matrix_stations := range city.FareMatrixStations {
		for x, start_station := range fare_matrix_stations {
			for y, end_station := range fare_matrix_stations {
				// I am allowing ALL station pairs so transit apps don't choke
				// if end_station.Index >= start_station.Index

				fare_id := fmt.Sprintf("fare_%s_%s",
					city.Stations[start_station.Index].Code,
					city.Stations[end_station.Index].Code,
				)

				// rules
				if err := rules_writer.Write([]string{
					fare_id,
					"", // route_id
					fmt.Sprintf("zone_%s", city.Stations[start_station.Index].Code),
					fmt.Sprintf("zone_%s", city.Stations[end_station.Index].Code),
					"", // contains_id
				}); err != nil {
					return "", "", err
				}

				// attributes
				if err := attrs_writer.Write([]string{
					fare_id,
					fmt.Sprintf("%d", (*city.FareMatrices[i])[x][y]),
					"CNY",
					"1", // payment_method
					"0", // transfers
					"",  // agency_id
					"",  // transfer_duration
				}); err != nil {
					return "", "", err
				}
			}
		}
	}

	rules_writer.Flush()
	attrs_writer.Flush()

	if err := rules_writer.Error(); err != nil {
		return "", "", err
	}
	if err := attrs_writer.Error(); err != nil {
		return "", "", err
	}

	return rules_buf.String(), attrs_buf.String(), nil
}

func (s *MetromanServer) GenerateAgencyTXT(code string) string {
	// v26 packages carry their own agency names. Legacy feeds (and cities without
	// one) keep the old Baidu city name fallback.
	agency_name := ""
	if city, exists := s.Cities[code]; exists {
		agency_name = city.AgencyName
	}
	if agency_name == "" && s.BaiduServer != nil {
		agency_name = fmt.Sprintf("China-GTFS %s", s.BaiduServer.CityUIDMappingsByMetromanCode[code].EnglishName)
	}
	if agency_name == "" {
		agency_name = fmt.Sprintf("China-GTFS %s", code)
	}

	var buf bytes.Buffer
	csv_writer := csv.NewWriter(&buf)

	_ = csv_writer.Write([]string{
		"agency_id", "agency_name", "agency_url", "agency_timezone", "agency_lang", "agency_phone",
	})
	_ = csv_writer.Write([]string{
		code,
		agency_name,
		"https://tgrcode.com/",
		"Asia/Shanghai",
		"zh",
		"",
	})

	csv_writer.Flush()
	return buf.String()
}

func (s *MetromanServer) GenerateRoutesTXT(city_code string) (string, error) {
	city, exists := s.Cities[city_code]
	if !exists {
		return "", fmt.Errorf("city %v not loaded", city_code)
	}

	var buf bytes.Buffer
	csv_writer := csv.NewWriter(&buf)

	if err := csv_writer.Write([]string{
		"agency_id", "route_id", "route_short_name", "route_long_name",
		"route_type", "route_url", "route_color", "route_text_color",
	}); err != nil {
		return "", err
	}

	for _, route := range city.Routes {
		if len(route.Trips) > 0 {
			// No hashtag in color
			color := ""
			if len(route.Line.Color) > 0 {
				color = route.Line.Color[1:]
			}

			if err := csv_writer.Write([]string{
				city_code,
				route.Code,
				route.SimplifiedName,
				route.EnglishName,
				"2", // https://gtfs.org/documentation/schedule/reference/#routestxt
				"",  // No URL YET
				color,
				"000000",
			}); err != nil {
				return "", err
			}
		}
	}

	csv_writer.Flush()
	if err := csv_writer.Error(); err != nil {
		return "", err
	}

	return buf.String(), nil
}

func (s *MetromanServer) GenerateCalendarTXT(city_code string) (string, string, error) {
	city, exists := s.Cities[city_code]
	if !exists {
		return "", "", fmt.Errorf("city %v not loaded", city_code)
	}

	var cal_buf bytes.Buffer
	var dates_buf bytes.Buffer
	cal_writer := csv.NewWriter(&cal_buf)
	dates_writer := csv.NewWriter(&dates_buf)

	if err := cal_writer.Write([]string{
		"service_id", "monday", "tuesday", "wednesday", "thursday",
		"friday", "saturday", "sunday", "start_date", "end_date",
	}); err != nil {
		return "", "", err
	}
	if err := dates_writer.Write([]string{
		"service_id", "date", "exception_type",
	}); err != nil {
		return "", "", err
	}

	// v26 also flags make-up working weekends and the day before a holiday. The
	// legacy payload has neither, so these lists stay empty there and its
	// calendar output is unchanged.
	pre_holidays := []MetromanDate{}
	has_pre_holiday := false
	for _, schedule := range city.ScheduleDef {
		if schedule.PreHolidays {
			has_pre_holiday = true
			break
		}
	}
	if has_pre_holiday && len(city.Holidays) > 0 {
		// The day before a holiday period starts, not before every single day of
		// a multi day holiday.
		known := make(map[[3]int]bool, len(city.Holidays)+len(city.Workdays))
		for _, day := range city.Holidays {
			known[[3]int{day.Year, day.Month, day.Day}] = true
		}
		for _, day := range city.Workdays {
			known[[3]int{day.Year, day.Month, day.Day}] = true
		}
		for _, day := range city.Holidays {
			prev := time.Date(day.Year, time.Month(day.Month), day.Day, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
			key := [3]int{prev.Year(), int(prev.Month()), prev.Day()}
			if known[key] {
				continue
			}
			known[key] = true
			pre_holidays = append(pre_holidays, MetromanDate{Year: key[0], Month: key[1], Day: key[2]})
		}
	}

	for _, schedule := range city.ScheduleDef {
		// Every schedule is written even if it has no regular days of week. Trips can
		// reference a schedule that only runs on holidays (or only before holidays),
		// and calendar_dates.txt must never reference a service missing from calendar.txt
		if err := cal_writer.Write([]string{
			schedule.Code,
			fmt.Sprintf("%d", schedule.DaysOfWeek[0]),
			fmt.Sprintf("%d", schedule.DaysOfWeek[1]),
			fmt.Sprintf("%d", schedule.DaysOfWeek[2]),
			fmt.Sprintf("%d", schedule.DaysOfWeek[3]),
			fmt.Sprintf("%d", schedule.DaysOfWeek[4]),
			fmt.Sprintf("%d", schedule.DaysOfWeek[5]),
			fmt.Sprintf("%d", schedule.DaysOfWeek[6]),
			fmt.Sprintf("%04d%02d%02d", 2000, 1, 1),   // Day in the past
			fmt.Sprintf("%04d%02d%02d", 9999, 12, 31), // Day in the future
		}); err != nil {
			return "", "", err
		}

		write_exceptions := func(days []MetromanDate, runs bool) error {
			date_action := 2 // Remove the date
			if runs {
				date_action = 1 // Add the date
			}
			for _, day := range days {
				if err := dates_writer.Write([]string{
					schedule.Code,
					fmt.Sprintf("%04d%02d%02d", day.Year, day.Month, day.Day),
					fmt.Sprintf("%d", date_action),
				}); err != nil {
					return err
				}
			}
			return nil
		}

		if err := write_exceptions(city.Holidays, schedule.Holidays); err != nil {
			return "", "", err
		}
		if len(city.Workdays) > 0 {
			if err := write_exceptions(city.Workdays, schedule.Workdays); err != nil {
				return "", "", err
			}
		}
		if len(pre_holidays) > 0 {
			if err := write_exceptions(pre_holidays, schedule.PreHolidays); err != nil {
				return "", "", err
			}
		}
	}

	cal_writer.Flush()
	dates_writer.Flush()

	if err := cal_writer.Error(); err != nil {
		return "", "", err
	}
	if err := dates_writer.Error(); err != nil {
		return "", "", err
	}

	return cal_buf.String(), dates_buf.String(), nil
}

func (s *MetromanServer) GenerateTripsTXT(city_code string) (string, error) {
	city, exists := s.Cities[city_code]
	if !exists {
		return "", fmt.Errorf("city %v not loaded", city_code)
	}

	var buf bytes.Buffer
	csv_writer := csv.NewWriter(&buf)

	if err := csv_writer.Write([]string{
		"route_id", "service_id", "trip_id", "trip_headsign", "direction_id", "shape_id",
	}); err != nil {
		return "", err
	}

	for _, route := range city.Routes {
		if len(route.Trips) > 0 {
			for schedule_idx, trips := range route.Trips {
				for trip_idx := range trips {
					trip_id := fmt.Sprintf("%s_trip_%s_%d",
						route.Code,
						route.Schedules[schedule_idx].Code,
						trip_idx,
					)

					if err := csv_writer.Write([]string{
						route.Code,
						route.Schedules[schedule_idx].Code,
						trip_id,
						route.EnglishName,
						fmt.Sprintf("%d", route.IdxWithinLine%2), // 0 or 1
						fmt.Sprintf("shape_%s", route.Code),
					}); err != nil {
						return "", err
					}
				}
			}
		}
	}

	csv_writer.Flush()
	if err := csv_writer.Error(); err != nil {
		return "", err
	}

	return buf.String(), nil
}

func (s *MetromanServer) GenerateShapesTXT(city_code string) (string, error) {
	city, exists := s.Cities[city_code]
	if !exists {
		return "", fmt.Errorf("city %v not loaded", city_code)
	}

	var buf bytes.Buffer
	csv_writer := csv.NewWriter(&buf)

	if err := csv_writer.Write([]string{
		"shape_id", "shape_pt_lat", "shape_pt_lon", "shape_pt_sequence", "shape_dist_traveled",
	}); err != nil {
		return "", err
	}

	for _, route := range city.Routes {
		if len(route.Trips) > 0 {
			counter := 0
			for station_idx := range len(route.Stations) - 1 {
				coords, exists := route.Line.StationPaths[fmt.Sprintf("%s_%s", route.Stations[station_idx].Code, route.Stations[station_idx+1].Code)]
				if exists {
					// Go forwards
					for i := 0; i < len(coords); i++ {
						if err := csv_writer.Write([]string{
							fmt.Sprintf("shape_%s", route.Code),
							fmt.Sprintf("%f", coords[i].Lat),
							fmt.Sprintf("%f", coords[i].Lng),
							fmt.Sprintf("%d", counter),
							"",
						}); err != nil {
							return "", err
						}
						counter++
					}
				} else {
					coords := route.Line.StationPaths[fmt.Sprintf("%s_%s", route.Stations[station_idx+1].Code, route.Stations[station_idx].Code)]
					// Go backwards
					for i := len(coords) - 1; i >= 0; i-- {
						if err := csv_writer.Write([]string{
							fmt.Sprintf("shape_%s", route.Code),
							fmt.Sprintf("%f", coords[i].Lat),
							fmt.Sprintf("%f", coords[i].Lng),
							fmt.Sprintf("%d", counter),
							"",
						}); err != nil {
							return "", err
						}
						counter++
					}
				}
			}
		}
	}

	csv_writer.Flush()
	if err := csv_writer.Error(); err != nil {
		return "", err
	}

	return buf.String(), nil
}

func (s *MetromanServer) GenerateStopTimesTXT(city_code string) (string, error) {
	city, exists := s.Cities[city_code]
	if !exists {
		return "", fmt.Errorf("city %v not loaded", city_code)
	}

	var buf bytes.Buffer
	csv_writer := csv.NewWriter(&buf)

	if err := csv_writer.Write([]string{
		"trip_id", "arrival_time", "departure_time", "stop_id", "stop_sequence", "timepoint",
	}); err != nil {
		return "", err
	}

	for _, route := range city.Routes {
		for schedule_idx, trips := range route.Trips {
			// Sort trips
			sorted_trips := make([]MetromanTrip, len(trips))
			copy(sorted_trips, trips)
			slices.SortFunc(sorted_trips, func(a MetromanTrip, b MetromanTrip) int {
				return a.Visits[0].ArrivalAndDepartMinutes - b.Visits[0].ArrivalAndDepartMinutes
			})

			for trip_idx, trip := range sorted_trips {
				for i, station_visit := range trip.Visits {
					// We only care about this
					depart_hour := station_visit.ArrivalAndDepartMinutes / 60
					depart_min := station_visit.ArrivalAndDepartMinutes % 60

					trip_id := fmt.Sprintf("%s_trip_%s_%d",
						route.Code,
						route.Schedules[schedule_idx].Code,
						trip_idx,
					)
					time_str := fmt.Sprintf("%02d:%02d:00", depart_hour, depart_min)

					if err := csv_writer.Write([]string{
						trip_id,
						time_str,
						time_str,
						station_visit.Station.Code,
						fmt.Sprintf("%d", i),
						"1", // Timepoints are considered exact
					}); err != nil {
						return "", err
					}
				}
			}
		}
	}

	csv_writer.Flush()
	if err := csv_writer.Error(); err != nil {
		return "", err
	}

	return buf.String(), nil
}
