package baidu_client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"tgrcode.com/china_gtfs/common"
)

// Define constants for part types
type PartType int

const (
	PART_TYPE_TRANSFER PartType = 0
	PART_TYPE_TRAIN    PartType = 1
	PART_TYPE_METRO    PartType = 3
	PART_TYPE_TAXI     PartType = 4
	PART_TYPE_LONG_BUS PartType = 6
)

// Exported from https://mholt.github.io/json-to-go/
type BaiduTrainPartJSON struct {
	Data struct {
		ClusterPlanNum int   `json:"cluster_plan_num"`
		EmergencyTips  []any `json:"emergency_tips"`
		Line           struct {
			Distance     int    `json:"distance"`
			ExitTime     int    `json:"exit_time"`
			LineType     int    `json:"line_type"`
			Linestations any    `json:"linestations"`
			Name         string `json:"name"`
			PlanType     int    `json:"plan_type"`
			Stations     []struct {
				Geo string `json:"geo"`
			} `json:"stations"`
			Type     int `json:"type"`
			WaitTime int `json:"wait_time"`
		} `json:"line"`
		Off struct {
			AreaUID   int    `json:"area_uid"`
			CityName  string `json:"city_name"`
			CityUID   int    `json:"city_uid"`
			Fuzzy     int    `json:"fuzzy"`
			Geo       string `json:"geo"`
			Name      string `json:"name"`
			StartTime string `json:"start_time"`
			UID       string `json:"uid"`
		} `json:"off"`
		On struct {
			AreaUID   int    `json:"area_uid"`
			CityName  string `json:"city_name"`
			CityUID   int    `json:"city_uid"`
			EstTime   int    `json:"est_time"`
			Geo       string `json:"geo"`
			Name      string `json:"name"`
			StartTime string `json:"start_time"`
			UID       string `json:"uid"`
		} `json:"on"`
		RecommandTips []any  `json:"recommand_tips"`
		SugDepTime    string `json:"sug_dep_time"`
	} `json:"data"`
	Type PartType `json:"type"`
}

type BaiduMetroPartLineJSON struct {
	Distance     int    `json:"distance"`
	EdUID        string `json:"ed_uid"`
	EndTime      string `json:"endTime"`
	Geo          string `json:"geo"`
	Kind         int    `json:"kind"`
	LastStation  string `json:"last_station"`
	Name         string `json:"name"`
	StUID        string `json:"st_uid"`
	StartTime    string `json:"startTime"`
	StationNum   int    `json:"station_num"`
	Time         int    `json:"time"`
	TimetableExt string `json:"timetable_ext"`
	Tip          int    `json:"tip"`
	TotalPrice   int    `json:"totalPrice"`
	Type         int    `json:"type"`
	UID          string `json:"uid"`
	ZonePrice    int    `json:"zonePrice"`
	Timetable    string `json:"timetable,omitempty"`
}

// Exported from https://mholt.github.io/json-to-go/
type BaiduMetroPartJSON struct {
	Code int `json:"code"`
	Data []struct {
		Exts []struct {
			ArriveTime   string `json:"arrive_time"`
			DepartTime   string `json:"depart_time"`
			Distance     int    `json:"distance"`
			Kind         int    `json:"kind"`
			Price        int    `json:"price"`
			SubwayPrice  int    `json:"subway_price"`
			Time         int    `json:"time"`
			Tip          int    `json:"tip"`
			WalkDistance int    `json:"walk_distance"`
			WalkTime     int    `json:"walk_time"`
		} `json:"exts"`
		Lines [][]*json.RawMessage `json:"lines"`
		Stops [][]struct {
			GetOff struct {
				Geo  string `json:"geo"`
				Name string `json:"name"`
				UID  string `json:"uid"`
			} `json:"getOff"`
			GetOn struct {
				Geo  string `json:"geo"`
				Name string `json:"name"`
				UID  string `json:"uid"`
			} `json:"getOn"`
			Walk struct {
				Direction int    `json:"direction"`
				Distance  int    `json:"distance"`
				Ename     string `json:"ename"`
				Fill      int    `json:"fill"`
				Geo       string `json:"geo"`
				Real      int    `json:"real"`
				Sname     string `json:"sname"`
				Time      int    `json:"time"`
				Wfi       string `json:"wfi"`
			} `json:"walk"`
		} `json:"stops"`
	} `json:"data"`
	End struct {
		Pt  string `json:"pt"`
		UID string `json:"uid"`
		Wd  string `json:"wd"`
	} `json:"end"`
	Start struct {
		Pt  string `json:"pt"`
		UID string `json:"uid"`
		Wd  string `json:"wd"`
	} `json:"start"`
	Type int `json:"type"`
}

// Exported from https://mholt.github.io/json-to-go/
type BaiduTaxiPartJSON struct {
	Data struct {
		Dis int `json:"dis"`
		Kps []struct {
			A   int    `json:"a"`
			Dr  string `json:"dr"`
			Dw  int    `json:"dw"`
			Ett int    `json:"ett"`
			Ic  string `json:"ic"`
			Iw  int    `json:"iw"`
			Pt  string `json:"pt"`
			Rt  int    `json:"rt"`
			Tt  int    `json:"tt"`
		} `json:"kps"`
		Rss []struct {
			D  int    `json:"d"`
			G  string `json:"g"`
			N  string `json:"n"`
			Rr int    `json:"rr"`
			T  int    `json:"t"`
			Tr int    `json:"tr"`
		} `json:"rss"`
		Taxi struct {
			Detail []struct {
				Desc       string `json:"desc"`
				KmPrice    string `json:"kmPrice"`
				StartPrice string `json:"startPrice"`
				TotalPrice string `json:"totalPrice"`
			} `json:"detail"`
			Dis    int    `json:"dis"`
			Remark string `json:"remark"`
			Time   int    `json:"time"`
		} `json:"taxi"`
		Time int `json:"time"`
		Toll int `json:"toll"`
	} `json:"data"`
	End struct {
		Pt  string `json:"pt"`
		UID string `json:"uid"`
		Wd  string `json:"wd"`
	} `json:"end"`
	EndCity int `json:"end_city"`
	Start   struct {
		Pt  string `json:"pt"`
		UID string `json:"uid"`
		Wd  string `json:"wd"`
	} `json:"start"`
	StartCity int `json:"start_city"`
	Type      int `json:"type"`
}

// Exported from https://mholt.github.io/json-to-go/
type BaiduTransferPartJSON struct {
	Code int `json:"code"`
	End  struct {
		Pt string `json:"pt"`
		Wd string `json:"wd"`
	} `json:"end"`
	Start struct {
		Pt string `json:"pt"`
		Wd string `json:"wd"`
	} `json:"start"`
	Type int `json:"type"`
}

// Used only for determining part types
// Presumably fast, no guarantee
type BaiduRouteDeterminePartTypesJSON struct {
	Content [][]struct {
		Type PartType `json:"type"`
	} `json:"content"`
}

// Exported from https://mholt.github.io/json-to-go/
type BaiduQueryFixSearch struct {
	Content struct {
		Start []struct {
			Addr string `json:"addr"`
			Name string `json:"name"`
			UID  string `json:"uid"`
			X    int    `json:"x"`
			Y    int    `json:"y"`
		} `json:"start"`
		End []struct {
			Addr string `json:"addr"`
			Name string `json:"name"`
			UID  string `json:"uid"`
			X    int    `json:"x"`
			Y    int    `json:"y"`
		} `json:"end"`
	} `json:"content"`
}

type BaiduFixQuery struct {
	Type              string   `json:"type"`
	PossibleStarts    []string `json:"possible_starts"`
	PossibleEnds      []string `json:"possible_ends"`
	PossibleStartsRaw []string `json:"possible_starts_raw"`
	PossibleEndsRaw   []string `json:"possible_ends_raw"`
}

// Exported from https://mholt.github.io/json-to-go/
type BaiduRouteJSON struct {
	AntiAuth string `json:"anti_auth"`

	// Filled through part testing
	Content [][]interface{} `json:"content"`

	CurrentCity struct {
		Code            int    `json:"code"`
		Geo             string `json:"geo"`
		Level           int    `json:"level"`
		Name            string `json:"name"`
		Sgeo            []int  `json:"sgeo"`
		Sup             int    `json:"sup"`
		SupBus          int    `json:"sup_bus"`
		SupBusinessArea int    `json:"sup_business_area"`
		SupLukuang      int    `json:"sup_lukuang"`
		SupSubway       int    `json:"sup_subway"`
		Type            int    `json:"type"`
		UpProvinceName  string `json:"up_province_name"`
	} `json:"current_city"`

	HotCity []string `json:"hot_city"`

	LbsForward struct {
		Param []struct {
			Param []struct {
				CloudControlBrowser string `json:"cloud_control_browser"`
				CloudControlCfTag   string `json:"cloud_control_cf_tag"`
				CloudControlParams  string `json:"cloud_control_params"`
				DBrandID            string `json:"d_brand_id"`
				DQueryAttrType      string `json:"d_query_attr_type"`
				DTagInfoList        string `json:"d_tag_info_list"`
				DivideBoundAreaid   int    `json:"divide_bound_areaid"`
				DivideLocAreaid     int    `json:"divide_loc_areaid"`
				DivideResAreaid     int    `json:"divide_res_areaid"`
				DivideType          int    `json:"divide_type"`
				IsBrand             bool   `json:"is_brand"`
				IsViewcityHasResult bool   `json:"is_viewcity_has_result"`
				LowFreqGelType      int    `json:"low_freq_gel_type"`
				QueryShowClickFlag  int    `json:"query_show_click_flag"`
				SampleExperiment    []any  `json:"sample_experiment"`
				SemanticType        int    `json:"semantic_type"`
				ViewCity            int    `json:"view_city"`
			} `json:"param"`
		} `json:"param"`
	} `json:"lbs_forward"`

	Notices       []any `json:"notices"`
	PriceCalendar any   `json:"price_calendar"`

	RecommendCards []struct {
		Payload  string `json:"payload"`
		Priority int    `json:"priority"`
		Type     int    `json:"type"`
	} `json:"recommend_cards"`

	Result struct {
		Airlines        any `json:"airlines"`
		AreaFlag        int `json:"area_flag"`
		CarBetter       int `json:"car_better"`
		Csy             int `json:"csy"`
		Cty             int `json:"cty"`
		Db              int `json:"db"`
		DigArrRangeText any `json:"dig_arr_range_text"`
		Dimensions      any `json:"dimensions"`
		End             struct {
			HistoryAddress string `json:"history_address"`
			Pano           int    `json:"pano"`
			Pt             string `json:"pt"`
			StationList    []struct {
				CityID      int    `json:"city_id"`
				Fuzzy       bool   `json:"fuzzy"`
				StationName string `json:"station_name"`
				StationPt   string `json:"station_pt"`
				StationUID  string `json:"station_uid"`
				Type        int    `json:"type"`
			} `json:"station_list"`
			UID string `json:"uid"`
			Wd  string `json:"wd"`
		} `json:"end"`
		EndCity struct {
			Cname string `json:"cname"`
			Code  int    `json:"code"`
		} `json:"end_city"`
		Error          int    `json:"error"`
		Fy             int    `json:"fy"`
		IcAccess       int    `json:"ic_access"`
		Illegal        int    `json:"illegal"`
		International  int    `json:"international"`
		Models         any    `json:"models"`
		Pn             int    `json:"pn"`
		PredictPosText any    `json:"predict_pos_text"`
		Qid            string `json:"qid"`
		Rn             int    `json:"rn"`
		RtbusFlag      int    `json:"rtbus_flag"`
		RtbusNotices   any    `json:"rtbus_notices"`
		SearchTimes    int    `json:"search_times"`
		Seats          any    `json:"seats"`
		Start          struct {
			HistoryAddress string `json:"history_address"`
			Pt             string `json:"pt"`
			StationList    []struct {
				CityID      int    `json:"city_id"`
				Fuzzy       bool   `json:"fuzzy"`
				StationName string `json:"station_name"`
				StationPt   string `json:"station_pt"`
				StationUID  string `json:"station_uid"`
				Type        int    `json:"type"`
			} `json:"station_list"`
			UID string `json:"uid"`
			Wd  string `json:"wd"`
		} `json:"start"`
		StartCity struct {
			Cname string `json:"cname"`
			Code  int    `json:"code"`
		} `json:"start_city"`
		StartTimes []string `json:"start_times"`
		SubTitle   int      `json:"sub_title"`
		Sy         int      `json:"sy"`
		Tab        int      `json:"tab"`
		Time       int      `json:"time"`
		Total      int      `json:"total"`
		Type       int      `json:"type"`
		TypeTotal  []int    `json:"type_total"`
		Urls       struct {
			TrainNeedLogin int    `json:"train_need_login"`
			TrainURL       string `json:"train_url"`
		} `json:"urls"`
		WeakRealPosText any    `json:"weak_real_pos_text"`
		UiiType         string `json:"uii_type"`
		Region          string `json:"region"`
		UiiQt           string `json:"uii_qt"`
		LoginDebug      int    `json:"login_debug"`
		LbsForward      struct {
			Param []struct {
				Param []struct {
					CloudControlBrowser string `json:"cloud_control_browser"`
					CloudControlCfTag   string `json:"cloud_control_cf_tag"`
					CloudControlParams  string `json:"cloud_control_params"`
					DBrandID            string `json:"d_brand_id"`
					DQueryAttrType      string `json:"d_query_attr_type"`
					DTagInfoList        string `json:"d_tag_info_list"`
					DivideBoundAreaid   int    `json:"divide_bound_areaid"`
					DivideLocAreaid     int    `json:"divide_loc_areaid"`
					DivideResAreaid     int    `json:"divide_res_areaid"`
					DivideType          int    `json:"divide_type"`
					IsBrand             bool   `json:"is_brand"`
					IsViewcityHasResult bool   `json:"is_viewcity_has_result"`
					LowFreqGelType      int    `json:"low_freq_gel_type"`
					QueryShowClickFlag  int    `json:"query_show_click_flag"`
					SampleExperiment    []any  `json:"sample_experiment"`
					SemanticType        int    `json:"semantic_type"`
					ViewCity            int    `json:"view_city"`
				} `json:"param"`
			} `json:"param"`
		} `json:"lbs_forward"`
		Auth   string `json:"auth"`
		SQuery string `json:"s_query"`
		EQuery string `json:"e_query"`
	} `json:"result"`

	Session struct {
		CacheID   string `json:"cache_id"`
		Expire    int    `json:"expire"`
		SessionID string `json:"session_id"`
	} `json:"session"`
}

func (s *BaiduServer) GetRoutesRaw(start string, end string, start_time time.Time) (string, error) {
	var url_buf bytes.Buffer
	err := s.TextTemplates.ExecuteTemplate(&url_buf, "transit_request.gotxt",
		map[string]interface{}{
			"StartLoc":              url.QueryEscape(start),
			"EndLoc":                url.QueryEscape(end),
			"DateString":            url.QueryEscape(start_time.Format("2006-01-02 15:04")),
			"Auth":                  s.Auth,
			"ShanghaiLatBD":         13522584,
			"ShanghaiLongBD":        3640043,
			"BottomLeftStartLatBD":  12937236,
			"BottomLeftStartLongBD": 4801366,
			"TopRightStartLatBD":    12981204,
			"TopRightStartLongBD":   4849302,
			"TimeMilli":             time.Now().UnixMilli(),
		})
	if err != nil {
		return "", fmt.Errorf("could not parse transit request template: %v", err)
	}

	url := strings.NewReplacer("\t", "", "\n", "", "\r\n", "").Replace(url_buf.String())

	// Create a new request to Baidu Maps
	// Remove just tabs and newlines
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", fmt.Errorf("could not create route request: %v", err)
	}

	// Add standard Baidu Maps headers
	for name, header := range s.Headers {
		req.Header.Add(name, header)
	}

	// Forward the request to Baidu Maps
	client := &http.Client{
		Timeout: 30 * time.Second,
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not perform route request: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("could not read route request: %v", err)
	}

	return string(body), nil
}

func (s *BaiduServer) GetRoutesRawUID(start_uid string, end_uid string, start_time time.Time) (string, error) {
	var url_buf bytes.Buffer
	err := s.TextTemplates.ExecuteTemplate(&url_buf, "transit_request_uid.gotxt",
		map[string]interface{}{
			"StartUID":              start_uid,
			"EndUID":                end_uid,
			"DateString":            url.QueryEscape(start_time.Format("2006-01-02 15:04")),
			"Auth":                  s.Auth,
			"ShanghaiLatBD":         13522584,
			"ShanghaiLongBD":        3640043,
			"BottomLeftStartLatBD":  12937236,
			"BottomLeftStartLongBD": 4801366,
			"TopRightStartLatBD":    12981204,
			"TopRightStartLongBD":   4849302,
			"TimeMilli":             time.Now().UnixMilli(),
		})
	if err != nil {
		return "", fmt.Errorf("could not parse transit request template: %v", err)
	}

	url := strings.NewReplacer("\t", "", "\n", "", "\r\n", "").Replace(url_buf.String())

	// Create a new request to Baidu Maps
	// Remove just tabs and newlines
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", fmt.Errorf("could not create route request: %v", err)
	}

	// Add standard Baidu Maps headers
	for name, header := range s.Headers {
		req.Header.Add(name, header)
	}

	// Forward the request to Baidu Maps
	client := &http.Client{
		Timeout: 30 * time.Second,
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not perform route request: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("could not read route request: %v", err)
	}

	return string(body), nil
}

func (s *BaiduServer) RouteStringToSearchFix(route_string string) (*BaiduFixQuery, error) {
	// Attempt to marshal into a fix search query, if possible user needs to fix their query
	// No errors, it either works or it doesn't
	fix_query_res := BaiduQueryFixSearch{}
	err := json.Unmarshal([]byte(route_string), &fix_query_res)

	if err == nil {
		// Iterate over query and construct one for client
		possible_starts_raw := []string{}
		possible_ends_raw := []string{}
		for _, possible_start := range fix_query_res.Content.Start {
			possible_starts_raw = append(possible_starts_raw, possible_start.Name)
		}
		for _, possible_end := range fix_query_res.Content.End {
			possible_ends_raw = append(possible_ends_raw, possible_end.Name)
		}

		// Translate these texts for client
		possible_starts, err := common.Translate(possible_starts_raw, "zh", "en")
		if err != nil {
			return nil, err
		}
		possible_ends, err := common.Translate(possible_ends_raw, "zh", "en")
		if err != nil {
			return nil, err
		}

		return &BaiduFixQuery{
			Type:              "fix_query",
			PossibleStarts:    possible_starts,
			PossibleEnds:      possible_ends,
			PossibleStartsRaw: possible_starts_raw,
			PossibleEndsRaw:   possible_ends_raw,
		}, nil
	} else {
		return nil, nil
	}
}

func (s *BaiduServer) RouteStringToRoute(route_string string) (BaiduRouteJSON, error) {
	// Unmarshal first to get parts
	determine_part_types_res := BaiduRouteDeterminePartTypesJSON{}
	err := json.Unmarshal([]byte(route_string), &determine_part_types_res)
	if err != nil {
		return BaiduRouteJSON{}, fmt.Errorf("could not get part types: %v", err)
	}

	// Create our final route
	baidu_json := BaiduRouteJSON{}

	// Create the structs we're choosing
	// Don't want map[string]interface{}
	baidu_json.Content = [][]interface{}{}
	for _, route := range determine_part_types_res.Content {
		resulting_parts := []interface{}{}
		for _, part := range route {
			switch t := part.Type; t {
			case PART_TYPE_TRANSFER:
				resulting_parts = append(resulting_parts, &BaiduTransferPartJSON{})
			case PART_TYPE_TRAIN:
				resulting_parts = append(resulting_parts, &BaiduTrainPartJSON{})
			case PART_TYPE_METRO:
				resulting_parts = append(resulting_parts, &BaiduMetroPartJSON{})
			case PART_TYPE_TAXI:
				resulting_parts = append(resulting_parts, &BaiduTaxiPartJSON{})
			case PART_TYPE_LONG_BUS:
				// Identical datatype, just check for "type" == 6
				resulting_parts = append(resulting_parts, &BaiduTrainPartJSON{})
			default:
				return BaiduRouteJSON{}, fmt.Errorf("baidu returned unsupported type %d", t)
			}
		}
		baidu_json.Content = append(baidu_json.Content, resulting_parts)
	}

	err = json.Unmarshal([]byte(route_string), &baidu_json)
	if err != nil {
		return BaiduRouteJSON{}, fmt.Errorf("could not unmarshal route json: %v", err)
	}

	return baidu_json, nil
}

func (s *BaiduServer) ExtractMercatorString(coord string) (common.Mercator, error) {
	// Extract the x and y
	coord_parts := strings.Split(coord, ",")
	x, err := strconv.ParseFloat(coord_parts[0], 64)
	if err != nil {
		return common.Mercator{}, err
	}
	y, err := strconv.ParseFloat(coord_parts[1], 64)
	if err != nil {
		return common.Mercator{}, err
	}

	return common.Mercator{
		X: x,
		Y: y,
	}, nil
}

func (s *BaiduServer) ExtractTrainRoute(train_part BaiduTrainPartJSON) ([]common.Mercator, error) {
	// Unlike other forms of transport, trains report their routes without compressed coordinates
	/*
			"stations": [
		        {
		            "geo": "12616208,2633896;12647455,2632001"
		        },
		        {
		            "geo": "12647455,2632001;12850265,2593176"
		        },
		        ...
	*/
	coords_raw := []common.Mercator{}
	for i, coord_raw := range train_part.Data.Line.Stations {
		line_segment := strings.Split(coord_raw.Geo, ";")

		// Always include first point
		first_point, err := s.ExtractMercatorString(line_segment[0])
		if err != nil {
			return []common.Mercator{}, err
		}

		coords_raw = append(coords_raw, first_point)

		// Include both points for the last
		if i == len(train_part.Data.Line.Stations)-1 {
			second_point, err := s.ExtractMercatorString(line_segment[1])
			if err != nil {
				return []common.Mercator{}, err
			}

			coords_raw = append(coords_raw, second_point)
		}
	}

	return coords_raw, nil
}
