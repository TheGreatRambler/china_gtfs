package chelaile_client

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ChelaileRoute struct {
	StartTime  time.Time
	EndTime    time.Time
	IsRealtime bool
	Color      string
}

type ChelaileTimetable struct {
	CurrX           int    `json:"currX"`
	CurrY           int    `json:"currY"`
	DepDesc         string `json:"depDesc"`
	DepTitle        string `json:"depTitle"`
	NearDepTime     string `json:"nearDepTime"`
	State           int    `json:"state"`
	StnDepIntervalM int    `json:"stnDepIntervalM"`
	StnDepTimeList  []any  `json:"stnDepTimeList"`
	TimeTableType   int    `json:"timeTableType"`
	Timetable       []struct {
		DepInterval     int      `json:"depInterval"`
		DepIntervalTips string   `json:"depIntervalTips"`
		ETime           string   `json:"eTime"`
		FTime           string   `json:"fTime"`
		ForecastDesc    string   `json:"forecastDesc,omitempty"`
		StyleCount      int      `json:"styleCount"`
		StyleType       int      `json:"styleType"`
		Times           []string `json:"times"`
		Type            int      `json:"type"`
	} `json:"timetable"`
	Tip  string `json:"tip"`
	Type int    `json:"type"`
}

// Exported from https://mholt.github.io/json-to-go/
type ChelailePreStartTimetable struct {
	Jsonr struct {
		Data struct {
			TimeTableType            int               `json:"timeTableType"`
			Timetable                ChelaileTimetable `json:"timetable"`
			YesterdayTimetable       ChelaileTimetable `json:"yesterdayTimetable"`
			BeforeYesterdayTimetable ChelaileTimetable `json:"beforeYesterdayTimetable"`
			Line                     struct {
				Direction int    `json:"direction"`
				EndSn     string `json:"endSn"`
				LineID    string `json:"lineId"`
				Name      string `json:"name"`
				StartSn   string `json:"startSn"`
			} `json:"line"`
		} `json:"data"`
		Status string `json:"status"`
	} `json:"jsonr"`
}

// Exported from https://mholt.github.io/json-to-go/
type ChelaileIntegrate struct {
	Jsonr struct {
		Data struct {
			StationOffset int `json:"stationOffset"`
			Route         struct {
				Distance    string `json:"distance"`
				Origin      string `json:"origin"`
				Destination string `json:"destination"`
				Transits    []struct {
					Duration        string `json:"duration"`
					WalkingDistance string `json:"walking_distance"`
					Cc              int    `json:"cc"`
					Cost            string `json:"cost"`
					Distance        string `json:"distance"`
					OutOpTime       int    `json:"outOpTime"`
					Tag             string `json:"tag"`
					MappingStatus   string `json:"mapping_status"`
					ShowRefresh     string `json:"showRefresh"`
					ViaNumTotal     int    `json:"via_num_total"`
					Segments        []struct {
						Bus struct {
							Buslines []struct {
								StartStation  string `json:"start_station"`
								Distance      string `json:"distance"`
								Color         string `json:"color"`
								DepartureStop struct {
									Name     string `json:"name"`
									Location string `json:"location"`
									ID       string `json:"id"`
									SID      string `json:"sId"`
								} `json:"departure_stop"`
								LineID   string `json:"lineId"`
								ViaStops []struct {
									Name     string `json:"name"`
									Location string `json:"location"`
									ID       string `json:"id"`
								} `json:"via_stops"`
								Type         string `json:"type"`
								FinalStation string `json:"final_station"`
								Duration     string `json:"duration"`
								Buses        []struct {
									SyncTime                     int    `json:"syncTime"`
									PRate                        int    `json:"pRate"`
									TravelTime                   int    `json:"travelTime"`
									RType                        int    `json:"rType"`
									DistanceToTgt                int    `json:"distanceToTgt"`
									DisplayConfig4TransferDetail string `json:"displayConfig4TransferDetail"`
									BusStatusDesc                any    `json:"busStatusDesc"`
									Delay                        int    `json:"delay"`
									DisplayConfig                string `json:"displayConfig"`
									ArrivalTime                  int64  `json:"arrivalTime"`
									State                        int    `json:"state"`
									Value                        int    `json:"value"`
									Order                        int    `json:"order"`
								} `json:"buses"`
								Bustimetag  string `json:"bustimetag"`
								LineType    int    `json:"lineType"`
								ArrivalStop struct {
									Name     string `json:"name"`
									Location string `json:"location"`
									ID       string `json:"id"`
									SID      string `json:"sId"`
								} `json:"arrival_stop"`
								Name     string `json:"name"`
								ViaNum   string `json:"via_num"`
								ID       string `json:"id"`
								Polyline string `json:"polyline"`
							} `json:"buslines"`
						} `json:"bus,omitempty"`
						Exit struct {
							Name     string `json:"name"`
							Location string `json:"location"`
						} `json:"exit,omitempty"`
						Walking struct {
							Duration    string `json:"duration"`
							Distance    string `json:"distance"`
							Origin      string `json:"origin"`
							Destination string `json:"destination"`
							Steps       []struct {
								Distance        string `json:"distance"`
								Instruction     string `json:"instruction"`
								Action          string `json:"action,omitempty"`
								Polyline        string `json:"polyline"`
								AssistantAction string `json:"assistant_action,omitempty"`
							} `json:"steps"`
						} `json:"walking"`
						Entrance struct {
							Name     string `json:"name"`
							Location string `json:"location"`
						} `json:"entrance,omitempty"`
					} `json:"segments"`
				} `json:"transits"`
			} `json:"route"`
			Count           string `json:"count"`
			UserGpsLimitDis int    `json:"userGpsLimitDis"`
			CityID          string `json:"cityId"`
			Algo            string `json:"algo"`
			Gpstype         string `json:"gpstype"`
		} `json:"data"`
		Errmsg   any    `json:"errmsg"`
		Status   string `json:"status"`
		Sversion any    `json:"sversion"`
	} `json:"jsonr"`
}

type ChelaileServer struct {
}

func CreateServer() (*ChelaileServer, error) {
	return &ChelaileServer{}, nil
}

func (s *ChelaileServer) GetRouteIntegrate(city_id string, start string, end string, start_lat_gcj float64, start_lng_gcj float64, end_lat_gcj float64, end_lng_gcj float64) (ChelaileIntegrate, error) {
	// Download route from integrate
	integrate_resp, err := http.Get(fmt.Sprintf("https://api.chelaile.net.cn/transfer/transit!integrate.action?cityId=%s&origin_lat=%f&origin_lng=%f&dest_lat=%f&dest_lng=%f&origin_stn=%s&dest_stn=%s&s=android&v=4.56.2&sign=&departure_time=1728527161341&vc=370&gpstype=gcj",
		city_id, start_lat_gcj, start_lng_gcj, end_lat_gcj, end_lng_gcj, url.QueryEscape(start), url.QueryEscape(end)))
	if err != nil {
		return ChelaileIntegrate{}, err
	}
	defer integrate_resp.Body.Close()

	integrate_res_raw, err := io.ReadAll(integrate_resp.Body)
	if err != nil {
		return ChelaileIntegrate{}, err
	}

	// JSON parse integrate response, removing first and last 6 chars
	var integrate_res ChelaileIntegrate
	err = json.Unmarshal([]byte(string(integrate_res_raw)[6:len(integrate_res_raw)-6]), &integrate_res)
	if err != nil {
		return ChelaileIntegrate{}, fmt.Errorf("could not unmarshal integrate JSON: %v", err)
	}

	// For station IDs: 0592-126-1
	// 126 is the line number, 1 is the direction

	return integrate_res, nil
}

func (s *ChelaileServer) GetTimetable(city_id string, line_no string, direction int, start_station_id string) (ChelailePreStartTimetable, error) {
	// Create a new request
	req, err := http.NewRequest("GET", fmt.Sprintf("https://web.chelaile.net.cn/api/bus/line!preStartTimetable.action?cityId=%s&lineNo=%s&direction=%d&stationId=%s&sign=&vc=370&s=android&v=4.56.2",
		city_id, line_no, direction, start_station_id), nil)
	if err != nil {
		return ChelailePreStartTimetable{}, err
	}

	// Set the Referer header (required for this request)
	req.Header.Set("Referer", "https://web.chelaile.net.cn")

	// Perform the request
	client := &http.Client{}
	timetable_resp, err := client.Do(req)
	if err != nil {
		return ChelailePreStartTimetable{}, err
	}
	defer timetable_resp.Body.Close()

	timetable_res_raw, err := io.ReadAll(timetable_resp.Body)
	if err != nil {
		return ChelailePreStartTimetable{}, err
	}

	// JSON parse timetable response, removing first and last 6 chars
	var timetable_res ChelailePreStartTimetable
	err = json.Unmarshal([]byte(string(timetable_res_raw)[6:len(timetable_res_raw)-6]), &timetable_res)
	if err != nil {
		return ChelailePreStartTimetable{}, fmt.Errorf("could not unmarshal timetable JSON: %v", err)
	}

	return timetable_res, nil
}

func (s *ChelaileServer) CleanLineName(input_line_name string) string {
	// Need to clean line name for Chelaile, usually just means exclude everything after "("
	parenthese_index := strings.Index(input_line_name, "(")
	if parenthese_index == -1 {
		return input_line_name
	} else {
		return input_line_name[:parenthese_index]
	}
}

func (s *ChelaileServer) GetRoute(city_id string, search_time time.Time, is_departure bool, line_name string, start string, end string, start_lat_gcj float64, start_lng_gcj float64, end_lat_gcj float64, end_lng_gcj float64) (ChelaileRoute, error) {
	// Load Shanghai time
	shanghai_time, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return ChelaileRoute{}, err
	}

	// Firstly, make raw initial request
	integrate, err := s.GetRouteIntegrate(city_id, start, end, start_lat_gcj, start_lng_gcj, end_lat_gcj, end_lng_gcj)
	if err != nil {
		return ChelaileRoute{}, err
	}

	found := false
	var route ChelaileRoute
	var duration int64
	var line_no string
	var line_color string
	var direction int
	var start_station_id string

	// Iterate through returned lines, looking for ours
	for _, transit := range integrate.Jsonr.Data.Route.Transits {
		if found {
			break
		}

		// First sweep to guarantee this transit route has only one segment, ie direct
		num_segments := 0
		for _, segment := range transit.Segments {
			if len(segment.Bus.Buslines) > 0 {
				num_segments++
			}
		}

		if num_segments > 1 {
			continue
		}

		// If here, this is direct
		for _, segment := range transit.Segments {
			if found {
				break
			}

			for _, line := range segment.Bus.Buslines {
				if found {
					break
				}

				// Make sure line name is cleaned before this
				if line.Name == line_name {
					// Line ID contains parts: city identifier, line number, direction
					// Extract those parts
					// Can't use sscanf unfort cause of the string in the middle
					parts := strings.Split(line.LineID, "-")
					if len(parts) != 3 {
						return ChelaileRoute{}, fmt.Errorf("could not parse line ID: insufficient number of segments")
					}
					line_no = parts[1]
					line_color = line.Color
					direction, err = strconv.Atoi(parts[2])
					if err != nil {
						return ChelaileRoute{}, fmt.Errorf("could not parse line ID: %v", err)
					}

					// Get duration in int64
					duration, err = strconv.ParseInt(line.Duration, 10, 64)
					if err != nil {
						return ChelaileRoute{}, err
					}

					// Get the start station ID
					start_station_id = line.DepartureStop.SID

					// Get buses sorted by most recent
					arrival_times := []int64{}
					for _, bus := range line.Buses {
						if bus.ArrivalTime != 0 {
							arrival_times = append(arrival_times, bus.ArrivalTime)
						}
					}

					// If time is departure, search ascending
					// if time is arrival, search descending
					if is_departure {
						sort.SliceStable(arrival_times, func(i, j int) bool {
							return arrival_times[i] < arrival_times[j]
						})
					} else {
						sort.SliceStable(arrival_times, func(i, j int) bool {
							return arrival_times[i] > arrival_times[j]
						})
					}

					// Check arrival times, if there's a bus at or after our departure use it
					for _, arrival_time := range arrival_times {
						if found {
							break
						}

						// Handle both departure and arrival times
						if (is_departure && arrival_time >= search_time.UnixMilli()) || (!is_departure && arrival_time+duration*1000 < search_time.UnixMilli()) {
							// Construct the route
							route = ChelaileRoute{
								StartTime:  time.UnixMilli(arrival_time),
								EndTime:    time.UnixMilli(arrival_time).Add(time.Second * time.Duration(duration)),
								IsRealtime: true,
								Color:      line.Color,
							}

							// Route has been found with realtime, quit
							found = true
						}
					}
				}
			}
		}
	}

	// Have found realtime route, end now
	if found {
		return route, nil
	}

	// If at this point, must find scheduled route using timetable
	timetable, err := s.GetTimetable(city_id, line_no, direction, start_station_id)
	if err != nil {
		return ChelaileRoute{}, err
	}

	// Get minutes and seconds of departure time
	// NOTE this technique does not care whether the departure date is technically a holiday
	search_hour := search_time.In(shanghai_time).Hour()
	search_minute := search_time.In(shanghai_time).Minute()

	// Prefer timetables in order of recency
	// "today" is usually scheduled, the last 2 are usually live recorded data
	// Sometimes "today" is not valid
	for _, timetable := range []ChelaileTimetable{timetable.Jsonr.Data.Timetable, timetable.Jsonr.Data.YesterdayTimetable, timetable.Jsonr.Data.BeforeYesterdayTimetable} {
		if found {
			break
		}

		if len(timetable.Timetable) > 0 {
			for _, entry := range timetable.Timetable {
				if found {
					break
				}

				// If search by arrival is used
				var last_hour int
				var last_minute int

				for _, time_str := range entry.Times {
					if found {
						break
					}

					// Find first time equal to or greater than departure, like before
					var hour int
					var minute int
					_, err := fmt.Sscanf(time_str, "%d:%d", &hour, &minute)
					if err != nil {
						return ChelaileRoute{}, fmt.Errorf("could not parse timetable: %v", err)
					}

					// Handle both arrival and departure
					if (is_departure && hour*60+minute >= search_hour*60+search_minute) || (!is_departure && hour*60+minute+int(duration/60) >= search_hour*60+search_minute) {
						// If arrival, use the last departure time instead
						if !is_departure {
							hour = last_hour
							minute = last_minute
						}

						// Construct the found departure time on our departure date
						time_shanghai := search_time.In(shanghai_time)
						found_departure := time.Date(time_shanghai.Year(),
							time_shanghai.Month(),
							time_shanghai.Day(),
							hour, minute, 0, 0, shanghai_time)

						// If successful, break out and construct the route
						route = ChelaileRoute{
							StartTime:  found_departure,
							EndTime:    found_departure.Add(time.Second * time.Duration(duration)),
							IsRealtime: false,
							Color:      line_color,
						}

						// Route has been found with scheduled, quit
						found = true
					}

					last_hour = hour
					last_minute = minute
				}
			}

			// If not found, likely means we are looking for a time after the last bus
			// Just get the first one on the following day
			// If instead not found with arrival we just need to use the last time of the day
			// Baidu Maps likes to give basically impossible routes sometimes
			if !found {
				var hour int
				var minute int

				if is_departure {
					_, err := fmt.Sscanf(timetable.Timetable[0].Times[0], "%d:%d", &hour, &minute)
					if err != nil {
						return ChelaileRoute{}, fmt.Errorf("could not parse timetable: %v", err)
					}
				} else {
					_, err := fmt.Sscanf(timetable.Timetable[len(timetable.Timetable)-1].Times[len(timetable.Timetable[len(timetable.Timetable)-1].Times)-1],
						"%d:%d", &hour, &minute)
					if err != nil {
						return ChelaileRoute{}, fmt.Errorf("could not parse timetable: %v", err)
					}
				}

				// Construct the found departure time on our departure date
				// NOTE there is a +1 on the day there
				departure_shanghai := search_time.In(shanghai_time)
				var found_departure time.Time

				// If it's arrival use the current day, otherwise the next day
				if is_departure {
					found_departure = time.Date(departure_shanghai.Year(),
						departure_shanghai.Month(),
						departure_shanghai.Day()+1,
						hour, minute, 0, 0, shanghai_time)
				} else {
					found_departure = time.Date(departure_shanghai.Year(),
						departure_shanghai.Month(),
						departure_shanghai.Day(),
						hour, minute, 0, 0, shanghai_time)
				}

				// If successful, break out and construct the route
				route = ChelaileRoute{
					StartTime:  found_departure,
					EndTime:    found_departure.Add(time.Second * time.Duration(duration)),
					IsRealtime: false,
					Color:      line_color,
				}

				// Route has been found with scheduled, quit
				found = true
			}
		}
	}

	// If not found this time error
	if !found {
		return ChelaileRoute{}, fmt.Errorf("could not find route")
	}

	return route, nil
}

/*
func main() {
	server, err := CreateServer()

	route, err := server.GetRoute("036", time.Now(), "954路", "塘边", "文化宫", 24.507231813677823, 118.12155441400434, 24.492742025843633, 118.11101469947528)
	if err != nil {
		panic(err)
	}

	spew.Dump(route.StartTime.UnixMilli())
	spew.Dump(route.EndTime.UnixMilli())
	spew.Dump(route.IsRealtime)
}
*/
