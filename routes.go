package china_gtfs

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"tgrcode.com/china_gtfs/common"

	baidu_client "tgrcode.com/baidu_client"
)

type BaiduPartProcessingLine struct {
	LineName    string
	LineNameRaw string
}

type BaiduPartProcessing struct {
	// Lines can indeed basically be the same, for Chelaile we'll allow multiple
	PossibleLineName []BaiduPartProcessingLine
}

type BaiduPart struct {
	ProcessingData BaiduPartProcessing

	Type           string              `json:"type"`
	LineName       string              `json:"line_name"`
	LineNameRaw    string              `json:"line_name_raw"`
	SugDepart      int64               `json:"sug_depart"` // Suggested depart time in Unix milliseconds
	Depart         int64               `json:"depart"`     // Unix milliseconds
	Arrive         int64               `json:"arrive"`     // Unix milliseconds
	Start          string              `json:"start"`
	End            string              `json:"end"`
	StartRaw       string              `json:"start_raw"`
	EndRaw         string              `json:"end_raw"`
	StartUID       string              `json:"start_uid"`
	EndUID         string              `json:"end_uid"`
	RouteCoords    []common.Coordinate `json:"route_coords"`
	RouteCoordsGCJ []common.Coordinate `json:"route_coords_gcj"`
	RouteCoordsRaw []common.Mercator   `json:"route_coords_raw"`
	StartCoords    common.Coordinate   `json:"start_coords"`
	EndCoords      common.Coordinate   `json:"end_coords"`
	StartCoordsGCJ common.Coordinate   `json:"start_coords_gcj"`
	EndCoordsGCJ   common.Coordinate   `json:"end_coords_gcj"`
	StartCoordsRaw common.Mercator     `json:"start_coords_raw"`
	EndCoordsRaw   common.Mercator     `json:"end_coords_raw"`
	Duration       int64               `json:"duration"` // Milliseconds (why not)
	Color          string              `json:"color"`
	StartCityID    int                 `json:"start_city_id"`
	EndCityID      int                 `json:"end_city_id"`
	Live           bool                `json:"live"`
}

type BaiduRoute struct {
	Parts []BaiduPart `json:"parts"`
}

type BaiduResult struct {
	Type         string       `json:"type"`
	Start        string       `json:"start"`
	End          string       `json:"end"`
	StartChinese string       `json:"start_chinese"`
	EndChinese   string       `json:"end_chinese"`
	Routes       []BaiduRoute `json:"routes"`
}

const TIME_BEFORE_TAXI = 60 * 3 * 1000  // 3 minutes
const TIME_AFTER_TAXI = 60 * 3 * 1000   // 3 minutes
const TIME_BEFORE_WALK = 30 * 1000      // 30 seconds
const TIME_AFTER_WALK = 30 * 1000       // 30 seconds
const TIME_BEFORE_METRO = 60 * 1 * 1000 // 1 minute
const TIME_AFTER_METRO = 60 * 1 * 1000  // 1 minute

func (s *ChinaGTFSServer) AddWalkingFromMetro(city_id int, route_geo string, duration int) (BaiduPart, error) {
	// Extract route
	geos := common.DecodeCombinedGeoDiff(route_geo)
	if len(geos) < 3 {
		return BaiduPart{}, fmt.Errorf("could not decode walking route geo")
	}
	route_coords_raw := geos[2].Points

	// Create coordinate list
	route_coords := []common.Coordinate{}
	for _, coord_raw := range route_coords_raw {
		route_coords = append(route_coords, s.MetromanServer.ChinaHandler.GCJ02ToWGS84(common.BD09ToGCJ02(common.BaiduMercatorInverse(coord_raw))))
	}

	// Create coordinate list for GCJ
	route_coords_gcj := []common.Coordinate{}
	for _, coord_raw := range route_coords_raw {
		route_coords_gcj = append(route_coords_gcj, common.BD09ToGCJ02(common.BaiduMercatorInverse(coord_raw)))
	}

	return BaiduPart{
		Type:           "walk",
		LineName:       "N/A",
		LineNameRaw:    "N/A",
		SugDepart:      0,
		Depart:         0,
		Arrive:         0,
		Start:          "",
		End:            "",
		StartRaw:       "",
		EndRaw:         "",
		StartUID:       "",
		EndUID:         "",
		RouteCoords:    route_coords,
		RouteCoordsGCJ: route_coords_gcj,
		RouteCoordsRaw: route_coords_raw,
		StartCoords:    common.Coordinate{},
		EndCoords:      common.Coordinate{},
		StartCoordsGCJ: common.Coordinate{},
		EndCoordsGCJ:   common.Coordinate{},
		StartCoordsRaw: common.Mercator{},
		EndCoordsRaw:   common.Mercator{},
		Duration:       int64(duration * 1000),
		Color:          "#0096FF",
		StartCityID:    city_id,
		EndCityID:      city_id,
		Live:           false,
	}, nil
}

func (s *ChinaGTFSServer) CreateTime(start_time time.Time, time_string string, shanghai_time *time.Location) (time.Time, error) {
	// Map time to integers
	time_strings := strings.Split(time_string[1:], ":")
	time_parts := make([]int, len(time_strings))
	for i, time_string := range time_strings {
		num, err := strconv.Atoi(time_string)
		if err != nil {
			return time.Time{}, fmt.Errorf("could not parse time string part as number in create time: %v", err)
		}

		time_parts[i] = num
	}

	// Days are handled by the first digit always
	// This does mean Baidu is incapable of suggesting a route 10 days or longer
	// Which is funny
	day, err := strconv.Atoi(time_string[:1])
	if err != nil {
		return time.Time{}, fmt.Errorf("could not parse day number: %v", err)
	}

	return time.Date(
		start_time.Year(), start_time.Month(),
		start_time.Day()+day,
		time_parts[0], time_parts[1],
		0, 0, shanghai_time,
	), nil
}

func (s *ChinaGTFSServer) CreateTimeNoDay(start_time time.Time, time_string string, shanghai_time *time.Location) (time.Time, error) {
	// Map time to integers
	time_strings := strings.Split(time_string, ":")
	time_parts := make([]int, len(time_strings))
	for i, time_string := range time_strings {
		num, err := strconv.Atoi(time_string)
		if err != nil {
			return time.Time{}, fmt.Errorf("could not parse time string part as number in create time no day: %v", err)
		}

		time_parts[i] = num
	}

	return time.Date(
		start_time.Year(), start_time.Month(),
		start_time.Day(),
		time_parts[0], time_parts[1],
		0, 0, shanghai_time,
	), nil
}

func (s *ChinaGTFSServer) FinalizeRoutes(start_time time.Time, routes []BaiduRoute) ([]BaiduRoute, error) {
	// Load Shanghai time
	shanghai_time, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return []BaiduRoute{}, fmt.Errorf("could not find shanghai time: %v", err)
	}

	for route_num, route := range routes {
		// First, go backwards from first train
		first_train := -1
		for part_num, part := range route.Parts {
			if part.Type == "train" {
				first_train = part_num
				break
			}
		}

		start_part_num := 0
		if first_train != -1 {
			// Work backwards from known time to get first few times
			for part_num := first_train - 1; part_num >= 0; part_num-- {
				part := route.Parts[part_num]
				if part.Type == "taxi" {
					routes[route_num].Parts[part_num].SugDepart =
						route.Parts[part_num+1].SugDepart - TIME_AFTER_TAXI - part.Duration - TIME_BEFORE_TAXI
					routes[route_num].Parts[part_num].Depart =
						route.Parts[part_num+1].SugDepart - TIME_AFTER_TAXI - part.Duration
					routes[route_num].Parts[part_num].Arrive =
						route.Parts[part_num+1].SugDepart - TIME_AFTER_TAXI
				}

				if part.Type == "walk" {
					routes[route_num].Parts[part_num].SugDepart =
						route.Parts[part_num+1].SugDepart - TIME_AFTER_WALK - part.Duration - TIME_BEFORE_WALK
					routes[route_num].Parts[part_num].Depart =
						route.Parts[part_num+1].SugDepart - TIME_AFTER_WALK - part.Duration
					routes[route_num].Parts[part_num].Arrive =
						route.Parts[part_num+1].SugDepart - TIME_AFTER_WALK
				}

				if part.Type == "metro" {
					// Get intended metro arrival time
					metro_arrive_time := time.Unix(0, (route.Parts[part_num+1].SugDepart-
						TIME_AFTER_METRO)*int64(time.Millisecond)).In(shanghai_time)

					// Check if MetroMan supports this
					// (very little or no overlap between MetroMan and
					// Chelaile so don't feel bad starting with MetroMan)
					mapping, ok := s.BaiduServer.CityUIDMappingsByBaiduID[part.StartCityID]
					if !ok {
						return []BaiduRoute{}, fmt.Errorf("could not find city with Baidu UID %d", part.StartCityID)
					}

					use_metroman, err := s.MetromanServer.HasLine(mapping.MetromanCode,
						s.MetromanServer.CleanLineName(part.LineNameRaw))
					if err != nil {
						return []BaiduRoute{}, fmt.Errorf("could not find line in metroman: %v", err)
					}

					if use_metroman {
						// Use MetroMan for metros
						route, err := s.MetromanServer.GetRouteByNameDownloadArrival(mapping.MetromanCode,
							metro_arrive_time, s.MetromanServer.CleanLineName(part.LineNameRaw), part.StartRaw, part.EndRaw)
						if err != nil {
							return []BaiduRoute{}, fmt.Errorf("could not get metroman route: %v", err)
						}

						// Generate the departure and arrival and color
						routes[route_num].Parts[part_num].SugDepart = route.StartTime.UnixMilli()
						routes[route_num].Parts[part_num].Depart = route.StartTime.UnixMilli()
						routes[route_num].Parts[part_num].Arrive = route.EndTime.UnixMilli()
						routes[route_num].Parts[part_num].Duration =
							route.EndTime.UnixMilli() - route.StartTime.UnixMilli()
						routes[route_num].Parts[part_num].Color = route.Color
					} else {
						// Use Chelaile for buses
						// Chelaile is finicky, so give it our multiple lines
						// TODO may need to use this multiple line system for MetroMan too
						found_possible_line := false
						var result_err error
						for _, possible_line := range part.ProcessingData.PossibleLineName {
							route, err := s.ChelaileServer.GetRoute(mapping.ChelaileCode,
								metro_arrive_time, false, s.ChelaileServer.CleanLineName(possible_line.LineNameRaw),
								part.StartRaw, part.EndRaw, part.StartCoordsGCJ.Lat,
								part.StartCoordsGCJ.Lng, part.EndCoordsGCJ.Lat, part.EndCoordsGCJ.Lng)
							if err == nil {
								// Generate the departure and arrival and color
								routes[route_num].Parts[part_num].SugDepart = route.StartTime.UnixMilli()
								routes[route_num].Parts[part_num].Depart = route.StartTime.UnixMilli()
								routes[route_num].Parts[part_num].Arrive = route.EndTime.UnixMilli()
								routes[route_num].Parts[part_num].Duration =
									route.EndTime.UnixMilli() - route.StartTime.UnixMilli()
								routes[route_num].Parts[part_num].Color = route.Color
								routes[route_num].Parts[part_num].Live = route.IsRealtime

								routes[route_num].Parts[part_num].LineName = possible_line.LineName
								routes[route_num].Parts[part_num].LineNameRaw = possible_line.LineNameRaw

								found_possible_line = true
							} else {
								result_err = err
							}
						}

						if !found_possible_line {
							return []BaiduRoute{}, fmt.Errorf("could not get chelaile route: %v", result_err)
						}
					}
				}
			}

			// Start after this
			start_part_num = first_train + 1
		}

		// Work forwards now
		// Either at 0 or after first train
		for part_num := start_part_num; part_num < len(route.Parts); part_num++ {
			part := route.Parts[part_num]
			if part.Type == "taxi" {
				// If no anchor time
				if part_num == 0 {
					routes[route_num].Parts[part_num].SugDepart =
						start_time.UnixMilli()
					routes[route_num].Parts[part_num].Depart =
						start_time.UnixMilli() + TIME_BEFORE_TAXI
					routes[route_num].Parts[part_num].Arrive =
						start_time.UnixMilli() + TIME_BEFORE_TAXI + part.Duration
				} else {
					routes[route_num].Parts[part_num].SugDepart =
						route.Parts[part_num-1].Arrive
					routes[route_num].Parts[part_num].Depart =
						route.Parts[part_num-1].Arrive + TIME_BEFORE_TAXI
					routes[route_num].Parts[part_num].Arrive =
						route.Parts[part_num-1].Arrive + TIME_BEFORE_TAXI + part.Duration
				}
			}

			if part.Type == "walk" {
				// If no anchor time
				if part_num == 0 {
					routes[route_num].Parts[part_num].SugDepart =
						start_time.UnixMilli()
					routes[route_num].Parts[part_num].Depart =
						start_time.UnixMilli() + TIME_BEFORE_WALK
					routes[route_num].Parts[part_num].Arrive =
						start_time.UnixMilli() + TIME_BEFORE_WALK + part.Duration
				} else {
					routes[route_num].Parts[part_num].SugDepart =
						route.Parts[part_num-1].Arrive
					routes[route_num].Parts[part_num].Depart =
						route.Parts[part_num-1].Arrive + TIME_BEFORE_WALK
					routes[route_num].Parts[part_num].Arrive =
						route.Parts[part_num-1].Arrive + TIME_BEFORE_WALK + part.Duration
				}
			}

			if part.Type == "metro" {
				// Get intended metro departure time
				var metro_departure_time time.Time
				if part_num == 0 {
					metro_departure_time = start_time.Add(time.Millisecond * time.Duration(TIME_BEFORE_METRO))
				} else {
					metro_departure_time = time.Unix(0, (route.Parts[part_num-1].Arrive+
						TIME_BEFORE_METRO)*int64(time.Millisecond)).In(shanghai_time)
				}

				// Check if MetroMan supports this
				// (very little or no overlap between MetroMan and
				// Chelaile so don't feel bad starting with MetroMan)
				mapping, ok := s.BaiduServer.CityUIDMappingsByBaiduID[part.StartCityID]
				if !ok {
					return []BaiduRoute{}, fmt.Errorf("could not find city with Baidu UID %d", part.StartCityID)
				}

				use_metroman, err := s.MetromanServer.HasLine(mapping.MetromanCode,
					s.MetromanServer.CleanLineName(part.LineNameRaw))
				if err != nil {
					return []BaiduRoute{}, fmt.Errorf("could not find line in metroman: %v", err)
				}

				if use_metroman {
					// Use MetroMan for metros
					route, err := s.MetromanServer.GetRouteByNameDownload(mapping.MetromanCode,
						metro_departure_time, s.MetromanServer.CleanLineName(part.LineNameRaw), part.StartRaw, part.EndRaw)
					if err != nil {
						return []BaiduRoute{}, fmt.Errorf("could not get metroman route: %v", err)
					}

					// Generate the departure and arrival and color
					routes[route_num].Parts[part_num].SugDepart = route.StartTime.UnixMilli()
					routes[route_num].Parts[part_num].Depart = route.StartTime.UnixMilli()
					routes[route_num].Parts[part_num].Arrive = route.EndTime.UnixMilli()
					routes[route_num].Parts[part_num].Duration =
						route.EndTime.UnixMilli() - route.StartTime.UnixMilli()
					routes[route_num].Parts[part_num].Color = route.Color
				} else {
					// Use Chelaile for buses
					// Chelaile is finicky, so give it our multiple lines
					// TODO may need to use this multiple line system for MetroMan too
					found_possible_line := false
					var result_err error
					for _, possible_line := range part.ProcessingData.PossibleLineName {
						route, err := s.ChelaileServer.GetRoute(mapping.ChelaileCode,
							metro_departure_time, true, s.ChelaileServer.CleanLineName(possible_line.LineNameRaw),
							part.StartRaw, part.EndRaw, part.StartCoordsGCJ.Lat,
							part.StartCoordsGCJ.Lng, part.EndCoordsGCJ.Lat, part.EndCoordsGCJ.Lng)
						if err == nil {
							// Generate the departure and arrival and color
							routes[route_num].Parts[part_num].SugDepart = route.StartTime.UnixMilli()
							routes[route_num].Parts[part_num].Depart = route.StartTime.UnixMilli()
							routes[route_num].Parts[part_num].Arrive = route.EndTime.UnixMilli()
							routes[route_num].Parts[part_num].Duration =
								route.EndTime.UnixMilli() - route.StartTime.UnixMilli()
							routes[route_num].Parts[part_num].Color = route.Color
							routes[route_num].Parts[part_num].Live = route.IsRealtime

							routes[route_num].Parts[part_num].LineName = possible_line.LineName
							routes[route_num].Parts[part_num].LineNameRaw = possible_line.LineNameRaw

							found_possible_line = true
						} else {
							result_err = err
						}
					}

					if !found_possible_line {
						return []BaiduRoute{}, fmt.Errorf("could not get chelaile route: %v", result_err)
					}
				}
			}
		}
	}

	return routes, nil
}

// Converts a string into a vibrant color (hex format)
func StringToVibrantColor(str string) string {
	// Generate a hash from the string
	hash := 0
	for _, char := range str {
		hash = int(char) + ((hash << 5) - hash)
	}

	// Map the hash value to an HSL color
	hue := hash % 360 // Get a hue value from 0 to 360
	saturation := 90  // High saturation for vibrant colors
	lightness := 40   // Moderate lightness

	// Convert HSL to RGB
	r, g, b := HslToRgb(float64(hue), float64(saturation), float64(lightness))

	// Convert RGB to hex
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

// Converts HSL to RGB
func HslToRgb(h, s, l float64) (int, int, int) {
	s /= 100
	l /= 100
	k := func(n float64) float64 {
		return math.Mod(n+h/30, 12)
	}
	a := s * math.Min(l, 1-l)
	f := func(n float64) float64 {
		return l - a*math.Max(math.Min(k(n)-3, math.Min(9-k(n), 1)), -1)
	}
	r := int(math.Round(f(0) * 255))
	g := int(math.Round(f(8) * 255))
	b := int(math.Round(f(4) * 255))
	return r, g, b
}

func (s *ChinaGTFSServer) GetRoutes(route_string string, start_time time.Time) ([]BaiduRoute, error) {
	// Return our proper JSON
	route_raw, err := s.BaiduServer.RouteStringToRoute(route_string)
	if err != nil {
		return []BaiduRoute{}, fmt.Errorf("could not unmarshal route request: %v", err)
	}

	// Load Shanghai time
	shanghai_time, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return []BaiduRoute{}, err
	}

	routes := []BaiduRoute{}
	for _, route_raw := range route_raw.Content {
		route := BaiduRoute{
			Parts: []BaiduPart{},
		}
		for _, part_raw := range route_raw {
			switch part := part_raw.(type) {
			case *baidu_client.BaiduTrainPartJSON:
				translated_texts, err := common.Translate([]string{part.Data.On.Name, part.Data.Off.Name, part.Data.Line.Name}, "zh", "en")
				if err != nil {
					return []BaiduRoute{}, err
				}

				// Decode start and stop geo coords from compressed version
				geo_on := common.DecodeGeoDiff(part.Data.On.Geo).Points[0]
				geo_off := common.DecodeGeoDiff(part.Data.Off.Geo).Points[0]

				// Coords in WGS84
				// REMEMBER Google Maps is accurate to WGS84 in China on SATELLITE only
				// This is good, since the end goal is just to use satellite view anyway
				// If not, just stop at GCJ02

				// Extract route
				route_coords_raw, err := s.BaiduServer.ExtractTrainRoute(*part)
				if err != nil {
					return []BaiduRoute{}, err
				}

				// Create coordinate list
				route_coords := []common.Coordinate{}
				for _, coord_raw := range route_coords_raw {
					route_coords = append(route_coords, s.MetromanServer.ChinaHandler.GCJ02ToWGS84(common.BD09ToGCJ02(common.BaiduMercatorInverse(coord_raw))))
				}

				// Create coordinate list for GCJ
				route_coords_gcj := []common.Coordinate{}
				for _, coord_raw := range route_coords_raw {
					route_coords_gcj = append(route_coords_gcj, common.BD09ToGCJ02(common.BaiduMercatorInverse(coord_raw)))
				}

				// Construct depart and arrive times
				depart, err := s.CreateTime(start_time, part.Data.On.StartTime, shanghai_time)
				if err != nil {
					return []BaiduRoute{}, err
				}
				arrive, err := s.CreateTime(start_time, part.Data.Off.StartTime, shanghai_time)
				if err != nil {
					return []BaiduRoute{}, err
				}

				// If not present (sometimes, when it is the second high speed train in a transfer)
				// Just default to depart anyway
				var sug_depart time.Time
				if len(part.Data.SugDepTime) == 0 {
					sug_depart = depart
				} else {
					sug_depart, err = s.CreateTimeNoDay(start_time, part.Data.SugDepTime, shanghai_time)
					if err != nil {
						return []BaiduRoute{}, err
					}
				}

				// Both trains and long buses can have this type
				var output_type string
				if part.Type == baidu_client.PART_TYPE_TRAIN {
					output_type = "train"
				} else if part.Type == baidu_client.PART_TYPE_LONG_BUS {
					output_type = "long_bus"
				}

				route.Parts = append(route.Parts, BaiduPart{
					Type:           output_type,
					LineName:       translated_texts[2],
					LineNameRaw:    part.Data.Line.Name,
					SugDepart:      sug_depart.UnixMilli(),
					Depart:         depart.UnixMilli(),
					Arrive:         arrive.UnixMilli(),
					Start:          translated_texts[0],
					End:            translated_texts[1],
					StartRaw:       part.Data.On.Name,
					EndRaw:         part.Data.Off.Name,
					StartUID:       part.Data.On.UID,
					EndUID:         part.Data.Off.UID,
					RouteCoords:    route_coords,
					RouteCoordsGCJ: route_coords_gcj,
					RouteCoordsRaw: route_coords_raw,
					StartCoords:    s.MetromanServer.ChinaHandler.GCJ02ToWGS84(common.BD09ToGCJ02(common.BaiduMercatorInverse(geo_on))),
					EndCoords:      s.MetromanServer.ChinaHandler.GCJ02ToWGS84(common.BD09ToGCJ02(common.BaiduMercatorInverse(geo_off))),
					StartCoordsGCJ: common.BD09ToGCJ02(common.BaiduMercatorInverse(geo_on)),
					EndCoordsGCJ:   common.BD09ToGCJ02(common.BaiduMercatorInverse(geo_off)),
					StartCoordsRaw: geo_on,
					EndCoordsRaw:   geo_off,
					Duration:       arrive.UnixMilli() - depart.UnixMilli(),
					Color:          StringToVibrantColor(part.Data.Line.Name), // For now, no alternate way of obtaining a good color (since we haven't REed the app)
					StartCityID:    part.Data.On.CityUID,
					EndCityID:      part.Data.Off.CityUID,
					Live:           false,
				})

			case *baidu_client.BaiduMetroPartJSON:
				translate_texts := []string{}
				translated_texts_map := map[string]string{}

				// 2d array, first dimension is identical lines, second dimension is the parts of each of those
				lines := [][]baidu_client.BaiduMetroPartLineJSON{}

				// This array contains some erroneous numbers :(, have to filter them out
				// Extract lines information
				for _, line := range part.Data[0].Lines {
					metro_parts := []baidu_client.BaiduMetroPartLineJSON{}

					for _, line_bytes := range line {
						// Try to parse this element into a struct, if it fails ignore
						line := baidu_client.BaiduMetroPartLineJSON{}
						err = json.Unmarshal(*line_bytes, &line)
						if err != nil {
							continue
						}

						// Add this verified line
						metro_parts = append(metro_parts, line)
						translate_texts = append(translate_texts, line.Name)
					}

					lines = append(lines, metro_parts)
				}

				start_index_translated_stops := len(translate_texts)

				// Extract stop/coordinate information
				stop_geos := []common.Mercator{}
				stop_uids := []string{}
				for _, stop := range part.Data[0].Stops[0] {
					if stop.GetOff.UID != "0" {
						// Stop you're getting off at
						translate_texts = append(translate_texts, stop.GetOff.Name)
						stop_geos = append(stop_geos, common.DecodeGeoDiff(stop.GetOff.Geo).Points[0])
						stop_uids = append(stop_uids, stop.GetOff.UID)
					}
					if stop.GetOn.UID != "0" {
						// Stop you're getting on
						translate_texts = append(translate_texts, stop.GetOn.Name)
						stop_geos = append(stop_geos, common.DecodeGeoDiff(stop.GetOn.Geo).Points[0])
						stop_uids = append(stop_uids, stop.GetOn.UID)
					}
				}

				// Translate everything so far
				translated_texts, err := common.Translate(translate_texts, "zh", "en")
				if err != nil {
					return []BaiduRoute{}, err
				}

				for i, translated_text := range translated_texts {
					translated_texts_map[translate_texts[i]] = translated_text
				}

				// The first listed line has most of the info
				base_line := lines[0]
				num_line_sections := len(base_line)
				for i, line_section := range base_line {
					// Get coordinates
					start_coord_raw := stop_geos[i*2]
					end_coord_raw := stop_geos[i*2+1]

					// Depart, arrive times are actually unknown, exts only stores the first depart and last arrive
					// These times are COMPLETELY inaccurate
					// Get actual millis of depart and arrive times
					depart_time_timestamp := int64(0)
					arrive_time_timestamp := int64(0)

					// Extract route
					route_coords_raw := common.DecodeCombinedGeoDiff(line_section.Geo)[2].Points

					// Create coordinate list
					route_coords := []common.Coordinate{}
					for _, coord_raw := range route_coords_raw {
						route_coords = append(route_coords, s.MetromanServer.ChinaHandler.GCJ02ToWGS84(common.BD09ToGCJ02(common.BaiduMercatorInverse(coord_raw))))
					}

					// Create coordinate list for GCJ
					route_coords_gcj := []common.Coordinate{}
					for _, coord_raw := range route_coords_raw {
						route_coords_gcj = append(route_coords_gcj, common.BD09ToGCJ02(common.BaiduMercatorInverse(coord_raw)))
					}

					// Add before walking part always
					walk_part_before, err := s.AddWalkingFromMetro(part.Code, part.Data[0].Stops[0][i].Walk.Geo,
						part.Data[0].Stops[0][i].Walk.Time)
					if err != nil {
						return []BaiduRoute{}, err
					}
					route.Parts = append(route.Parts, walk_part_before)

					processing_data := BaiduPartProcessing{
						PossibleLineName: []BaiduPartProcessingLine{},
					}
					// Get the full list of possible parts AT THIS INDEX
					for _, line_sections := range lines {
						processing_data.PossibleLineName =
							append(processing_data.PossibleLineName, BaiduPartProcessingLine{
								LineName:    translated_texts_map[line_sections[i].Name],
								LineNameRaw: line_sections[i].Name,
							})
					}

					// Add primary metro part
					route.Parts = append(route.Parts, BaiduPart{
						ProcessingData: processing_data,

						Type:           "metro",
						LineName:       translated_texts_map[line_section.Name],
						LineNameRaw:    line_section.Name,
						SugDepart:      depart_time_timestamp,
						Depart:         depart_time_timestamp,
						Arrive:         arrive_time_timestamp,
						Start:          translated_texts[i*2+start_index_translated_stops],   // TODO use MetroMan and Chelaile instead
						End:            translated_texts[i*2+start_index_translated_stops+1], // TODO use MetroMan and Chelaile instead
						StartRaw:       translate_texts[i*2+start_index_translated_stops],
						EndRaw:         translate_texts[i*2+start_index_translated_stops+1],
						StartUID:       stop_uids[i*2],
						EndUID:         stop_uids[i*2+1],
						RouteCoords:    route_coords,
						RouteCoordsGCJ: route_coords_gcj,
						RouteCoordsRaw: route_coords_raw,
						StartCoords:    s.MetromanServer.ChinaHandler.GCJ02ToWGS84(common.BD09ToGCJ02(common.BaiduMercatorInverse(start_coord_raw))),
						EndCoords:      s.MetromanServer.ChinaHandler.GCJ02ToWGS84(common.BD09ToGCJ02(common.BaiduMercatorInverse(end_coord_raw))),
						StartCoordsGCJ: common.BD09ToGCJ02(common.BaiduMercatorInverse(start_coord_raw)),
						EndCoordsGCJ:   common.BD09ToGCJ02(common.BaiduMercatorInverse(end_coord_raw)),
						StartCoordsRaw: start_coord_raw,
						EndCoordsRaw:   end_coord_raw,
						Duration:       0,
						Color:          "",
						StartCityID:    part.Code,
						EndCityID:      part.Code,
						Live:           false,
					})

					// Add after walking part only if last metro part
					if i == num_line_sections-1 {
						walk_part_after, err := s.AddWalkingFromMetro(part.Code, part.Data[0].Stops[0][i+1].Walk.Geo,
							part.Data[0].Stops[0][i+1].Walk.Time)
						if err != nil {
							return []BaiduRoute{}, err
						}
						route.Parts = append(route.Parts, walk_part_after)
					}
				}

			case *baidu_client.BaiduTaxiPartJSON:
				translated_texts, err := common.Translate([]string{part.Start.Wd, part.End.Wd}, "zh", "en")
				if err != nil {
					return []BaiduRoute{}, err
				}

				// Extract start and stop
				geo_on, err := s.BaiduServer.ExtractMercatorString(part.Start.Pt)
				if err != nil {
					return []BaiduRoute{}, err
				}
				geo_off, err := s.BaiduServer.ExtractMercatorString(part.End.Pt)
				if err != nil {
					return []BaiduRoute{}, err
				}

				// Get GPS routes
				route_coords_raw := []common.Mercator{}
				route_coords := []common.Coordinate{}
				route_coords_gcj := []common.Coordinate{}
				for _, rss_part := range part.Data.Rss {
					if len(rss_part.G) != 0 {
						for _, coord_raw := range common.DecodeCombinedGeoDiff(rss_part.G)[2].Points {
							route_coords_raw = append(route_coords_raw, coord_raw)
							route_coords = append(route_coords, s.MetromanServer.ChinaHandler.GCJ02ToWGS84(common.BD09ToGCJ02(common.BaiduMercatorInverse(coord_raw))))
							route_coords_gcj = append(route_coords_gcj, common.BD09ToGCJ02(common.BaiduMercatorInverse(coord_raw)))
						}
					}
				}

				route.Parts = append(route.Parts, BaiduPart{
					Type:           "taxi",
					LineName:       "N/A",
					LineNameRaw:    "N/A",
					SugDepart:      0, // TODO
					Depart:         0, // TODO
					Arrive:         0, // TODO
					Start:          translated_texts[0],
					End:            translated_texts[1],
					StartRaw:       part.Start.Wd,
					EndRaw:         part.End.Wd,
					StartUID:       part.Start.UID,
					EndUID:         part.End.UID,
					RouteCoords:    route_coords,
					RouteCoordsGCJ: route_coords_gcj,
					RouteCoordsRaw: route_coords_raw,
					StartCoords:    s.MetromanServer.ChinaHandler.GCJ02ToWGS84(common.BD09ToGCJ02(common.BaiduMercatorInverse(geo_on))),
					EndCoords:      s.MetromanServer.ChinaHandler.GCJ02ToWGS84(common.BD09ToGCJ02(common.BaiduMercatorInverse(geo_off))),
					StartCoordsGCJ: common.BD09ToGCJ02(common.BaiduMercatorInverse(geo_on)),
					EndCoordsGCJ:   common.BD09ToGCJ02(common.BaiduMercatorInverse(geo_off)),
					StartCoordsRaw: geo_on,
					EndCoordsRaw:   geo_off,
					Duration:       int64(part.Data.Time * 1000),
					Color:          "#EE4B2B",
					StartCityID:    part.StartCity,
					EndCityID:      part.EndCity,
					Live:           false,
				})

			case *baidu_client.BaiduTransferPartJSON:
				// Ignore for now
				// TODO indicate to UI

			default:
				return []BaiduRoute{}, fmt.Errorf("raw baidu output contained unexpected type %T", part)
			}
		}

		routes = append(routes, route)
	}

	return routes, nil
}
