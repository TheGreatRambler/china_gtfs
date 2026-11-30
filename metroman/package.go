package metroman_client

import (
	"fmt"
	"io"
	"net/http"
	"slices"

	"tgrcode.com/baidu_client"
	"tgrcode.com/china_gtfs/common"
)

// PayloadFormat selects which MetroMan city package format is read.
type PayloadFormat int

const (
	// FormatV26 is the current payload used by the MetroMan app (engine "MM26").
	// Index: app/metroman/v26/version.txt, package: <slug>/<date>.zip
	FormatV26 PayloadFormat = iota

	// FormatLegacy is the frozen pre-v26 payload used by older app versions.
	// Index: app/metromanandroid/v202005/version.txt, package: <code>/<date>.zip
	FormatLegacy
)

const (
	v26BaseURL    = "https://metroman.oss-cn-hangzhou.aliyuncs.com/app/metroman/v26"
	legacyBaseURL = "https://metroman.oss-cn-hangzhou.aliyuncs.com/app/metromanandroid/v202005"
)

// CreateServer creates a server preferring the current v26 payload. Cities
// that only exist in the legacy payload (Heihe, Tangshan, Guangxi) fall back
// to the legacy parser automatically.
func CreateServer() (*MetromanServer, error) {
	return createServer(FormatV26)
}

// CreateLegacyServer creates a server that only reads the legacy payload.
func CreateLegacyServer() (*MetromanServer, error) {
	return createServer(FormatLegacy)
}

func createServer(format PayloadFormat) (*MetromanServer, error) {
	// Create China handler for coordinates
	china_handler, err := common.NewChinaHandler("china.geojson")
	if err != nil {
		return nil, err
	}

	s := &MetromanServer{
		CityZips:       make(map[string][]byte),
		Cities:         make(map[string]*MetromanCity),
		ChinaHandler:   china_handler,
		format:         format,
		legacyVersions: make(map[string]string),
		v26Versions:    make(map[string]string),
	}

	// The legacy index is only needed for fallback, so a failure is not fatal
	// unless the caller explicitly asked for the legacy format.
	legacy_versions, err := loadLegacyVersions()
	if err != nil {
		if format == FormatLegacy {
			return nil, err
		}
	} else {
		s.legacyVersions = legacy_versions
		s.ZipDateLookup = legacy_versions
	}

	v26_versions, err := loadV26Versions()
	if err != nil {
		if format == FormatV26 {
			return nil, err
		}
	} else {
		s.v26Versions = v26_versions
	}

	return s, nil
}

func (s *MetromanServer) SetBaiduServer(baidu_server *baidu_client.BaiduServer) {
	s.BaiduServer = baidu_server
}

// resolve maps a caller supplied city code to the payload key, version date and
// parser. Codes can be legacy MetroMan codes ("bj") or v26 slugs ("beijing").
func (s *MetromanServer) resolve(code string) (string, string, PayloadFormat, error) {
	if s.format != FormatLegacy {
		// The caller may already be using a v26 slug.
		if zip_date, ok := s.v26Versions[code]; ok {
			return code, zip_date, FormatV26, nil
		}
		if slug := v26SlugByLegacyCode[code]; slug != "" {
			if zip_date, ok := s.v26Versions[slug]; ok {
				return slug, zip_date, FormatV26, nil
			}
		}
	}

	if zip_date, ok := s.legacyVersions[code]; ok {
		return code, zip_date, FormatLegacy, nil
	}

	return "", "", 0, fmt.Errorf("city with code '%s' has not been loaded", code)
}

func (s *MetromanServer) GetCityVersion(code string) (string, error) {
	_, zip_date, _, err := s.resolve(code)
	return zip_date, err
}

// AvailableCities lists every city key the configured payload format can load.
// For v26 that is the v26 slug set, plus any legacy code that has no v26 slug
// (none at the moment, but kept for old payload generations).
func (s *MetromanServer) AvailableCities() []string {
	cities := make([]string, 0, len(s.v26Versions)+len(s.legacyVersions))
	if s.format == FormatLegacy {
		for code := range s.legacyVersions {
			cities = append(cities, code)
		}
	} else {
		for slug := range s.v26Versions {
			cities = append(cities, slug)
		}
		for code := range s.legacyVersions {
			if slug, mapped := v26SlugByLegacyCode[code]; mapped {
				if _, exists := s.v26Versions[slug]; exists {
					continue
				}
			}
			cities = append(cities, code)
		}
	}
	slices.Sort(cities)
	return cities
}

func (s *MetromanServer) LoadCity(code string) error {
	zip_key, zip_date, format, err := s.resolve(code)
	if err != nil {
		return err
	}

	var url string
	if format == FormatV26 {
		url = fmt.Sprintf("%s/%s/%s.zip", v26BaseURL, zip_key, zip_date)
	} else {
		url = fmt.Sprintf("%s/%s/%s.zip", legacyBaseURL, zip_key, zip_date)
	}

	// Download zip (without headers)
	zip_resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer zip_resp.Body.Close()

	zip, err := io.ReadAll(zip_resp.Body)
	if err != nil {
		return err
	}

	s.CityZips[code] = zip

	var city *MetromanCity
	if format == FormatV26 {
		city, err = s.loadV26CityInternal(zip_date, zip, zip_key)
	} else {
		city, err = s.loadLegacyCityInternal(zip_date, zip, code)
	}
	if err != nil {
		return err
	}

	s.Cities[code] = city
	return nil
}

func (s *MetromanServer) GetRawZip(code string) ([]byte, error) {
	zip, ok := s.CityZips[code]
	if !ok {
		return []byte{}, fmt.Errorf("city with code '%s' has not been loaded", code)
	}
	return zip, nil
}
