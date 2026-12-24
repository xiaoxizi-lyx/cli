package main

import (
	"fmt"
	"strings"
)

const (
	modeCompare = "compare"
	modeIPLark  = "iplark"
	modeLite    = "lite"

	langBoth = "both"
	langZH   = "zh"
	langEN   = "en"

	layoutAuto  = "auto"
	layoutSide  = "side"
	layoutStack = "stack"

	severityMatch      = "match"
	severityNormalized = "normalized"
	severitySoftDiff   = "soft_diff"
	severityHardDiff   = "hard_diff"
	severitySingle     = "single"
	severityMissing    = "missing"
)

// IPLarkResult matches the JSON payload returned by the iplark Worker API.
type IPLarkResult struct {
	IP                 string             `json:"ip" yaml:"ip"`
	Geo                IPLarkGeo          `json:"geo" yaml:"geo"`
	Privacy            IPLarkPrivacy      `json:"privacy" yaml:"privacy"`
	ThreatIntelligence IPLarkThreat       `json:"threat_intelligence" yaml:"threat_intelligence"`
	ProxyIntelligence  IPLarkProxy        `json:"proxy_intelligence" yaml:"proxy_intelligence"`
}

type IPLarkGeo struct {
	RIR           string `json:"rir" yaml:"rir"`
	Continent     string `json:"continent" yaml:"continent"`
	ContinentEn   string `json:"continent_en" yaml:"continent_en"`
	ContinentCode string `json:"continent_code" yaml:"continent_code"`
	Country       string `json:"country" yaml:"country"`
	CountryEn     string `json:"country_en" yaml:"country_en"`
	CountryCode   string `json:"country_code" yaml:"country_code"`
	Region        string `json:"region" yaml:"region"`
	RegionEn      string `json:"region_en" yaml:"region_en"`
	City          string `json:"city" yaml:"city"`
	CityEn        string `json:"city_en" yaml:"city_en"`
	District      string `json:"district" yaml:"district"`
	DistrictEn    string `json:"district_en" yaml:"district_en"`
	Longitude     string `json:"longitude" yaml:"longitude"`
	Latitude      string `json:"latitude" yaml:"latitude"`
	Timezone      string `json:"timezone" yaml:"timezone"`
	Carrier       string `json:"carrier" yaml:"carrier"`
	Org           string `json:"org" yaml:"org"`
	OrgEn         string `json:"org_en" yaml:"org_en"`
	ISP           string `json:"isp" yaml:"isp"`
	ASN           string `json:"asn" yaml:"asn"`
	Domain        string `json:"domain" yaml:"domain"`
	IsAnycast     bool   `json:"is_anycast" yaml:"is_anycast"`
}

type IPLarkPrivacy struct {
	Type         string `json:"type" yaml:"type"`
	IsDatacenter bool   `json:"is_datacenter" yaml:"is_datacenter"`
	IsAnonymous  bool   `json:"is_anonymous" yaml:"is_anonymous"`
	IsRelay      bool   `json:"is_relay" yaml:"is_relay"`
	IsTor        bool   `json:"is_tor" yaml:"is_tor"`
	IsKnownBot   bool   `json:"is_known_bot" yaml:"is_known_bot"`
}

type IPLarkThreat struct {
	IsThreat bool `json:"is_threat" yaml:"is_threat"`
}

type IPLarkProxy struct {
	IsProxy bool `json:"is_proxy" yaml:"is_proxy"`
}

// IPInfoLiteResult matches the JSON payload returned by api.ipinfo.io/lite/<ip>.
type IPInfoLiteResult struct {
	IP            string `json:"ip" yaml:"ip"`
	ASN           string `json:"asn" yaml:"asn"`
	ASName        string `json:"as_name" yaml:"as_name"`
	ASDomain      string `json:"as_domain" yaml:"as_domain"`
	CountryCode   string `json:"country_code" yaml:"country_code"`
	Country       string `json:"country" yaml:"country"`
	ContinentCode string `json:"continent_code" yaml:"continent_code"`
	Continent     string `json:"continent" yaml:"continent"`
}

// SharedField pairs the overlapping value from iplark and IPinfo Lite.
type SharedField struct {
	Field    string `json:"-" yaml:"-"`
	IPLark   string `json:"iplark,omitempty" yaml:"iplark,omitempty"`
	Lite     string `json:"lite,omitempty" yaml:"lite,omitempty"`
	Match    *bool  `json:"match,omitempty" yaml:"match,omitempty"`
	Hard     bool   `json:"-" yaml:"-"`
	Severity string `json:"severity" yaml:"severity"`
}

// SharedComparison holds the 8 fields shared by iplark and IPinfo Lite.
type SharedComparison struct {
	IP            SharedField `json:"ip" yaml:"ip"`
	CountryCode   SharedField `json:"country_code" yaml:"country_code"`
	Country       SharedField `json:"country" yaml:"country"`
	ContinentCode SharedField `json:"continent_code" yaml:"continent_code"`
	Continent     SharedField `json:"continent" yaml:"continent"`
	ASN           SharedField `json:"asn" yaml:"asn"`
	ASName        SharedField `json:"as_name" yaml:"as_name"`
	ASDomain      SharedField `json:"as_domain" yaml:"as_domain"`
}

func (s SharedComparison) List() []SharedField {
	return []SharedField{
		s.IP,
		s.CountryCode,
		s.Country,
		s.ContinentCode,
		s.Continent,
		s.ASN,
		s.ASName,
		s.ASDomain,
	}
}

// IPLarkOnly holds every iplark field not present in IPinfo Lite.
type IPLarkOnly struct {
	Geo                IPLarkOnlyGeo     `json:"geo" yaml:"geo"`
	Network            IPLarkOnlyNetwork `json:"network" yaml:"network"`
	Privacy            IPLarkPrivacy     `json:"privacy" yaml:"privacy"`
	ThreatIntelligence IPLarkThreat      `json:"threat_intelligence" yaml:"threat_intelligence"`
	ProxyIntelligence  IPLarkProxy       `json:"proxy_intelligence" yaml:"proxy_intelligence"`
}

type IPLarkOnlyGeo struct {
	RIR        string `json:"rir" yaml:"rir"`
	Continent  string `json:"continent" yaml:"continent"`
	Country    string `json:"country" yaml:"country"`
	Region     string `json:"region" yaml:"region"`
	RegionEn   string `json:"region_en" yaml:"region_en"`
	City       string `json:"city" yaml:"city"`
	CityEn     string `json:"city_en" yaml:"city_en"`
	District   string `json:"district" yaml:"district"`
	DistrictEn string `json:"district_en" yaml:"district_en"`
	Longitude  string `json:"longitude" yaml:"longitude"`
	Latitude   string `json:"latitude" yaml:"latitude"`
	Timezone   string `json:"timezone" yaml:"timezone"`
	IsAnycast  bool   `json:"is_anycast" yaml:"is_anycast"`
}

type IPLarkOnlyNetwork struct {
	ISP     string `json:"isp" yaml:"isp"`
	Org     string `json:"org" yaml:"org"`
	Carrier string `json:"carrier" yaml:"carrier"`
}

type CompareSummary struct {
	IP         string            `json:"ip" yaml:"ip"`
	Bogon      bool              `json:"bogon,omitempty" yaml:"bogon,omitempty"`
	Mode       string            `json:"mode" yaml:"mode"`
	Matched    int               `json:"matched" yaml:"matched"`
	Compared   int               `json:"compared" yaml:"compared"`
	AllMatch   *bool             `json:"all_match,omitempty" yaml:"all_match,omitempty"`
	DiffFields []string          `json:"diff_fields,omitempty" yaml:"diff_fields,omitempty"`
	LatencyMs  map[string]int64  `json:"latency_ms,omitempty" yaml:"latency_ms,omitempty"`
	Cached     map[string]bool   `json:"cached,omitempty" yaml:"cached,omitempty"`
	Errors     map[string]string `json:"errors,omitempty" yaml:"errors,omitempty"`
}

type CompareResult struct {
	Summary    CompareSummary   `json:"summary" yaml:"summary"`
	Shared     SharedComparison `json:"shared" yaml:"shared"`
	IPLarkOnly *IPLarkOnly      `json:"iplark_only,omitempty" yaml:"iplark_only,omitempty"`
}

type RawCompareResult struct {
	IP        string            `json:"ip" yaml:"ip"`
	Bogon     bool              `json:"bogon,omitempty" yaml:"bogon,omitempty"`
	Mode      string            `json:"mode" yaml:"mode"`
	IPLark    *IPLarkResult     `json:"iplark,omitempty" yaml:"iplark,omitempty"`
	Lite      *IPInfoLiteResult `json:"lite,omitempty" yaml:"lite,omitempty"`
	LatencyMs map[string]int64  `json:"latency_ms,omitempty" yaml:"latency_ms,omitempty"`
	Cached    map[string]bool   `json:"cached,omitempty" yaml:"cached,omitempty"`
	Errors    map[string]string `json:"errors,omitempty" yaml:"errors,omitempty"`
}

func (s CompareSummary) MatchRatio() string {
	if s.Compared == 0 {
		return "-"
	}
	return fmt.Sprintf("%d/%d", s.Matched, s.Compared)
}

func boolPtr(v bool) *bool {
	return &v
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func normalizeSharedValue(field, val string) string {
	v := collapseSpaces(strings.TrimSpace(val))
	if v == "" {
		return ""
	}
	switch field {
	case "ip":
		return strings.ToLower(v)
	case "country_code", "continent_code":
		return strings.ToUpper(v)
	case "asn":
		upper := strings.ToUpper(v)
		if isDigits(upper) {
			return "AS" + upper
		}
		return upper
	case "as_domain":
		return strings.TrimSuffix(strings.ToLower(v), ".")
	case "country":
		low := strings.ToLower(v)
		low = strings.TrimPrefix(low, "the ")
		return low
	case "continent":
		return strings.ToLower(v)
	case "as_name":
		low := strings.ToLower(v)
		low = strings.TrimRight(low, ".,")
		return collapseSpaces(low)
	default:
		return strings.ToLower(v)
	}
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func compareField(name, iplarkVal, liteVal string, haveIPLark, haveLite, hard bool) SharedField {
	sf := SharedField{
		Field:  name,
		IPLark: strings.TrimSpace(iplarkVal),
		Lite:   strings.TrimSpace(liteVal),
		Hard:   hard,
	}

	switch {
	case haveIPLark && haveLite:
		if sf.IPLark == "" && sf.Lite == "" {
			sf.Match = boolPtr(true)
			sf.Severity = severityMatch
			return sf
		}
		if sf.IPLark == sf.Lite {
			sf.Match = boolPtr(true)
			sf.Severity = severityMatch
			return sf
		}
		normA := normalizeSharedValue(name, sf.IPLark)
		normB := normalizeSharedValue(name, sf.Lite)
		if normA == normB {
			sf.Match = boolPtr(true)
			sf.Severity = severityNormalized
			return sf
		}
		sf.Match = boolPtr(false)
		if hard {
			sf.Severity = severityHardDiff
		} else {
			sf.Severity = severitySoftDiff
		}
	case haveIPLark || haveLite:
		sf.Severity = severitySingle
	default:
		sf.Severity = severityMissing
	}
	return sf
}

func buildCompareResult(
	ip string,
	mode string,
	bogon bool,
	iplark *IPLarkResult,
	lite *IPInfoLiteResult,
	latencies map[string]int64,
	cached map[string]bool,
	errs map[string]string,
) *CompareResult {
	haveIPLark := iplark != nil
	haveLite := lite != nil

	var (
		ipA, ccA, countryA, contCodeA, contA, asnA, asNameA, asDomA string
		ipB, ccB, countryB, contCodeB, contB, asnB, asNameB, asDomB string
	)
	if haveIPLark {
		ipA = iplark.IP
		ccA = iplark.Geo.CountryCode
		countryA = iplark.Geo.CountryEn
		contCodeA = iplark.Geo.ContinentCode
		contA = iplark.Geo.ContinentEn
		asnA = iplark.Geo.ASN
		asNameA = iplark.Geo.OrgEn
		asDomA = iplark.Geo.Domain
	}
	if haveLite {
		ipB = lite.IP
		ccB = lite.CountryCode
		countryB = lite.Country
		contCodeB = lite.ContinentCode
		contB = lite.Continent
		asnB = lite.ASN
		asNameB = lite.ASName
		asDomB = lite.ASDomain
	}

	shared := SharedComparison{
		IP:            compareField("ip", ipA, ipB, haveIPLark, haveLite, true),
		CountryCode:   compareField("country_code", ccA, ccB, haveIPLark, haveLite, true),
		Country:       compareField("country", countryA, countryB, haveIPLark, haveLite, false),
		ContinentCode: compareField("continent_code", contCodeA, contCodeB, haveIPLark, haveLite, true),
		Continent:     compareField("continent", contA, contB, haveIPLark, haveLite, false),
		ASN:           compareField("asn", asnA, asnB, haveIPLark, haveLite, true),
		ASName:        compareField("as_name", asNameA, asNameB, haveIPLark, haveLite, false),
		ASDomain:      compareField("as_domain", asDomA, asDomB, haveIPLark, haveLite, false),
	}

	summary := CompareSummary{
		IP:        ip,
		Bogon:     bogon,
		Mode:      mode,
		LatencyMs: copyInt64Map(latencies),
		Cached:    copyBoolMap(cached),
		Errors:    copyStringMap(errs),
	}

	if haveIPLark && haveLite {
		for _, f := range shared.List() {
			if f.Match == nil {
				continue
			}
			summary.Compared++
			if *f.Match {
				summary.Matched++
			} else {
				summary.DiffFields = append(summary.DiffFields, f.Field)
			}
		}
		summary.AllMatch = boolPtr(summary.Matched == summary.Compared)
	}

	var only *IPLarkOnly
	if haveIPLark {
		only = &IPLarkOnly{
			Geo: IPLarkOnlyGeo{
				RIR:        iplark.Geo.RIR,
				Continent:  iplark.Geo.Continent,
				Country:    iplark.Geo.Country,
				Region:     iplark.Geo.Region,
				RegionEn:   iplark.Geo.RegionEn,
				City:       iplark.Geo.City,
				CityEn:     iplark.Geo.CityEn,
				District:   iplark.Geo.District,
				DistrictEn: iplark.Geo.DistrictEn,
				Longitude:  iplark.Geo.Longitude,
				Latitude:   iplark.Geo.Latitude,
				Timezone:   iplark.Geo.Timezone,
				IsAnycast:  iplark.Geo.IsAnycast,
			},
			Network: IPLarkOnlyNetwork{
				ISP:     iplark.Geo.ISP,
				Org:     iplark.Geo.Org,
				Carrier: iplark.Geo.Carrier,
			},
			Privacy:            iplark.Privacy,
			ThreatIntelligence: iplark.ThreatIntelligence,
			ProxyIntelligence:  iplark.ProxyIntelligence,
		}
	}

	return &CompareResult{
		Summary:    summary,
		Shared:     shared,
		IPLarkOnly: only,
	}
}

func copyInt64Map(in map[string]int64) map[string]int64 {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]int64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func copyBoolMap(in map[string]bool) map[string]bool {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func copyStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
