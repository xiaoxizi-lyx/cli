package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/jszwec/csvutil"
	"gopkg.in/yaml.v3"
)

var compareFields = []string{
	"ip",
	"bogon",
	"summary.mode",
	"summary.matched",
	"summary.compared",
	"summary.match",
	"summary.all_match",
	"summary.diff_fields",
	"summary.latency_ms.iplark",
	"summary.latency_ms.lite",
	"summary.errors.iplark",
	"summary.errors.lite",
	"shared.ip",
	"shared.ip.iplark",
	"shared.ip.lite",
	"shared.ip.match",
	"shared.country_code",
	"shared.country_code.iplark",
	"shared.country_code.lite",
	"shared.country_code.match",
	"shared.country",
	"shared.country.iplark",
	"shared.country.lite",
	"shared.country.match",
	"shared.continent_code",
	"shared.continent_code.iplark",
	"shared.continent_code.lite",
	"shared.continent_code.match",
	"shared.continent",
	"shared.continent.iplark",
	"shared.continent.lite",
	"shared.continent.match",
	"shared.asn",
	"shared.asn.iplark",
	"shared.asn.lite",
	"shared.asn.match",
	"shared.as_name",
	"shared.as_name.iplark",
	"shared.as_name.lite",
	"shared.as_name.match",
	"shared.as_domain",
	"shared.as_domain.iplark",
	"shared.as_domain.lite",
	"shared.as_domain.match",
	"iplark_only.geo.rir",
	"iplark_only.geo.continent",
	"iplark_only.geo.country",
	"iplark_only.geo.region",
	"iplark_only.geo.region_en",
	"iplark_only.geo.city",
	"iplark_only.geo.city_en",
	"iplark_only.geo.district",
	"iplark_only.geo.district_en",
	"iplark_only.geo.latitude",
	"iplark_only.geo.longitude",
	"iplark_only.geo.timezone",
	"iplark_only.geo.is_anycast",
	"iplark_only.network.isp",
	"iplark_only.network.org",
	"iplark_only.network.carrier",
	"iplark_only.privacy.type",
	"iplark_only.privacy.is_datacenter",
	"iplark_only.privacy.is_anonymous",
	"iplark_only.privacy.is_relay",
	"iplark_only.privacy.is_tor",
	"iplark_only.privacy.is_known_bot",
	"iplark_only.threat_intelligence.is_threat",
	"iplark_only.proxy_intelligence.is_proxy",
}

var validCompareFieldSet = func() map[string]struct{} {
	m := make(map[string]struct{}, len(compareFields))
	for _, f := range compareFields {
		m[f] = struct{}{}
	}
	return m
}()

type compareCSVRow struct {
	IP                  string `csv:"ip"`
	Bogon               bool   `csv:"bogon"`
	Mode                string `csv:"mode"`
	Match               string `csv:"match"`
	DiffFields          string `csv:"diff_fields"`
	IPLarkCountryCode   string `csv:"iplark_country_code"`
	LiteCountryCode     string `csv:"lite_country_code"`
	IPLarkCountry       string `csv:"iplark_country"`
	LiteCountry         string `csv:"lite_country"`
	IPLarkContinentCode string `csv:"iplark_continent_code"`
	LiteContinentCode   string `csv:"lite_continent_code"`
	IPLarkContinent     string `csv:"iplark_continent"`
	LiteContinent       string `csv:"lite_continent"`
	IPLarkASN           string `csv:"iplark_asn"`
	LiteASN             string `csv:"lite_asn"`
	IPLarkASName        string `csv:"iplark_as_name"`
	LiteASName          string `csv:"lite_as_name"`
	IPLarkASDomain      string `csv:"iplark_as_domain"`
	LiteASDomain        string `csv:"lite_as_domain"`
	RIR                 string `csv:"rir"`
	ContinentZH         string `csv:"continent_zh"`
	CountryZH           string `csv:"country_zh"`
	Region              string `csv:"region"`
	RegionEn            string `csv:"region_en"`
	City                string `csv:"city"`
	CityEn              string `csv:"city_en"`
	District            string `csv:"district"`
	DistrictEn          string `csv:"district_en"`
	Latitude            string `csv:"latitude"`
	Longitude           string `csv:"longitude"`
	Timezone            string `csv:"timezone"`
	IsAnycast           bool   `csv:"is_anycast"`
	ISP                 string `csv:"isp"`
	Org                 string `csv:"org"`
	Carrier             string `csv:"carrier"`
	PrivacyType         string `csv:"privacy_type"`
	IsDatacenter        bool   `csv:"is_datacenter"`
	IsAnonymous         bool   `csv:"is_anonymous"`
	IsRelay             bool   `csv:"is_relay"`
	IsTor               bool   `csv:"is_tor"`
	IsKnownBot          bool   `csv:"is_known_bot"`
	IsThreat            bool   `csv:"is_threat"`
	IsProxy             bool   `csv:"is_proxy"`
	ErrorIPLark         string `csv:"error_iplark"`
	ErrorLite           string `csv:"error_lite"`
}

func toCSVRow(res *CompareResult) compareCSVRow {
	row := compareCSVRow{
		IP:                  res.Summary.IP,
		Bogon:               res.Summary.Bogon,
		Mode:                res.Summary.Mode,
		Match:               res.Summary.MatchRatio(),
		DiffFields:          strings.Join(res.Summary.DiffFields, ","),
		IPLarkCountryCode:   res.Shared.CountryCode.IPLark,
		LiteCountryCode:     res.Shared.CountryCode.Lite,
		IPLarkCountry:       res.Shared.Country.IPLark,
		LiteCountry:         res.Shared.Country.Lite,
		IPLarkContinentCode: res.Shared.ContinentCode.IPLark,
		LiteContinentCode:   res.Shared.ContinentCode.Lite,
		IPLarkContinent:     res.Shared.Continent.IPLark,
		LiteContinent:       res.Shared.Continent.Lite,
		IPLarkASN:           res.Shared.ASN.IPLark,
		LiteASN:             res.Shared.ASN.Lite,
		IPLarkASName:        res.Shared.ASName.IPLark,
		LiteASName:          res.Shared.ASName.Lite,
		IPLarkASDomain:      res.Shared.ASDomain.IPLark,
		LiteASDomain:        res.Shared.ASDomain.Lite,
		ErrorIPLark:         res.Summary.Errors[modeIPLark],
		ErrorLite:           res.Summary.Errors[modeLite],
	}
	if res.IPLarkOnly != nil {
		o := res.IPLarkOnly
		row.RIR = o.Geo.RIR
		row.ContinentZH = o.Geo.Continent
		row.CountryZH = o.Geo.Country
		row.Region = o.Geo.Region
		row.RegionEn = o.Geo.RegionEn
		row.City = o.Geo.City
		row.CityEn = o.Geo.CityEn
		row.District = o.Geo.District
		row.DistrictEn = o.Geo.DistrictEn
		row.Latitude = o.Geo.Latitude
		row.Longitude = o.Geo.Longitude
		row.Timezone = o.Geo.Timezone
		row.IsAnycast = o.Geo.IsAnycast
		row.ISP = o.Network.ISP
		row.Org = o.Network.Org
		row.Carrier = o.Network.Carrier
		row.PrivacyType = o.Privacy.Type
		row.IsDatacenter = o.Privacy.IsDatacenter
		row.IsAnonymous = o.Privacy.IsAnonymous
		row.IsRelay = o.Privacy.IsRelay
		row.IsTor = o.Privacy.IsTor
		row.IsKnownBot = o.Privacy.IsKnownBot
		row.IsThreat = o.ThreatIntelligence.IsThreat
		row.IsProxy = o.ProxyIntelligence.IsProxy
	}
	return row
}

func encodeToCsvLine(arr []string) string {
	buf := new(bytes.Buffer)
	w := csv.NewWriter(buf)
	_ = w.Write(arr)
	w.Flush()
	s := buf.String()
	return strings.TrimSuffix(s, "\n")
}

func outputYAML(d interface{}) error {
	yamlEnc := yaml.NewEncoder(os.Stdout)
	return yamlEnc.Encode(d)
}

func outputJSON(d interface{}) error {
	jsonEnc := json.NewEncoder(os.Stdout)
	jsonEnc.SetIndent("", "  ")
	return jsonEnc.Encode(d)
}

func outputCSVCompare(res *CompareResult) error {
	return outputCSVBatchCompare(map[string]*CompareResult{res.Summary.IP: res}, []string{res.Summary.IP})
}

func outputCSVBatchCompare(data map[string]*CompareResult, order []string) error {
	rows := make([]compareCSVRow, 0, len(order))
	for _, ip := range order {
		if res, ok := data[ip]; ok && res != nil {
			rows = append(rows, toCSVRow(res))
		}
	}
	csvWriter := csv.NewWriter(os.Stdout)
	csvEnc := csvutil.NewEncoder(csvWriter)
	if err := csvEnc.Encode(rows); err != nil {
		return err
	}
	csvWriter.Flush()
	return csvWriter.Error()
}

func fmtBoolPtr(p *bool) string {
	if p == nil {
		return ""
	}
	return strconv.FormatBool(*p)
}

func formatSharedDefault(sf SharedField) string {
	if sf.IPLark != "" && sf.Lite != "" {
		if sf.Match != nil && *sf.Match {
			return sf.IPLark
		}
		return sf.IPLark + " | " + sf.Lite
	}
	if sf.IPLark != "" {
		return sf.IPLark
	}
	return sf.Lite
}

func getCompareFieldValue(res *CompareResult, field string) string {
	if res == nil {
		return ""
	}
	switch field {
	case "ip":
		return res.Summary.IP
	case "bogon":
		return strconv.FormatBool(res.Summary.Bogon)
	case "summary.mode":
		return res.Summary.Mode
	case "summary.matched":
		return strconv.Itoa(res.Summary.Matched)
	case "summary.compared":
		return strconv.Itoa(res.Summary.Compared)
	case "summary.match":
		return res.Summary.MatchRatio()
	case "summary.all_match":
		return fmtBoolPtr(res.Summary.AllMatch)
	case "summary.diff_fields":
		return strings.Join(res.Summary.DiffFields, ",")
	case "summary.latency_ms.iplark":
		if v, ok := res.Summary.LatencyMs[modeIPLark]; ok {
			return strconv.FormatInt(v, 10)
		}
		return ""
	case "summary.latency_ms.lite":
		if v, ok := res.Summary.LatencyMs[modeLite]; ok {
			return strconv.FormatInt(v, 10)
		}
		return ""
	case "summary.errors.iplark":
		return res.Summary.Errors[modeIPLark]
	case "summary.errors.lite":
		return res.Summary.Errors[modeLite]
	}

	// shared.* fields.
	if strings.HasPrefix(field, "shared.") {
		rest := strings.TrimPrefix(field, "shared.")
		parts := strings.SplitN(rest, ".", 2)
		var sf SharedField
		switch parts[0] {
		case "ip":
			sf = res.Shared.IP
		case "country_code":
			sf = res.Shared.CountryCode
		case "country":
			sf = res.Shared.Country
		case "continent_code":
			sf = res.Shared.ContinentCode
		case "continent":
			sf = res.Shared.Continent
		case "asn":
			sf = res.Shared.ASN
		case "as_name":
			sf = res.Shared.ASName
		case "as_domain":
			sf = res.Shared.ASDomain
		}
		if len(parts) == 1 {
			return formatSharedDefault(sf)
		}
		switch parts[1] {
		case "iplark":
			return sf.IPLark
		case "lite":
			return sf.Lite
		case "match":
			return fmtBoolPtr(sf.Match)
		}
		return ""
	}

	// iplark_only.* fields.
	if res.IPLarkOnly == nil {
		return ""
	}
	o := res.IPLarkOnly
	switch field {
	case "iplark_only.geo.rir":
		return o.Geo.RIR
	case "iplark_only.geo.continent":
		return o.Geo.Continent
	case "iplark_only.geo.country":
		return o.Geo.Country
	case "iplark_only.geo.region":
		return o.Geo.Region
	case "iplark_only.geo.region_en":
		return o.Geo.RegionEn
	case "iplark_only.geo.city":
		return o.Geo.City
	case "iplark_only.geo.city_en":
		return o.Geo.CityEn
	case "iplark_only.geo.district":
		return o.Geo.District
	case "iplark_only.geo.district_en":
		return o.Geo.DistrictEn
	case "iplark_only.geo.latitude":
		return o.Geo.Latitude
	case "iplark_only.geo.longitude":
		return o.Geo.Longitude
	case "iplark_only.geo.timezone":
		return o.Geo.Timezone
	case "iplark_only.geo.is_anycast":
		return strconv.FormatBool(o.Geo.IsAnycast)
	case "iplark_only.network.isp":
		return o.Network.ISP
	case "iplark_only.network.org":
		return o.Network.Org
	case "iplark_only.network.carrier":
		return o.Network.Carrier
	case "iplark_only.privacy.type":
		return o.Privacy.Type
	case "iplark_only.privacy.is_datacenter":
		return strconv.FormatBool(o.Privacy.IsDatacenter)
	case "iplark_only.privacy.is_anonymous":
		return strconv.FormatBool(o.Privacy.IsAnonymous)
	case "iplark_only.privacy.is_relay":
		return strconv.FormatBool(o.Privacy.IsRelay)
	case "iplark_only.privacy.is_tor":
		return strconv.FormatBool(o.Privacy.IsTor)
	case "iplark_only.privacy.is_known_bot":
		return strconv.FormatBool(o.Privacy.IsKnownBot)
	case "iplark_only.threat_intelligence.is_threat":
		return strconv.FormatBool(o.ThreatIntelligence.IsThreat)
	case "iplark_only.proxy_intelligence.is_proxy":
		return strconv.FormatBool(o.ProxyIntelligence.IsProxy)
	default:
		return ""
	}
}

func outputFieldBatchCompare(
	data map[string]*CompareResult,
	order []string,
	fields []string,
	header bool,
	inclIP bool,
) error {
	for _, f := range fields {
		if _, ok := validCompareFieldSet[f]; !ok {
			return fmt.Errorf("field '%s' is invalid; allowed:\n  %s", f, strings.Join(compareFields, "\n  "))
		}
	}

	effFields := make([]string, 0, len(fields)+1)
	if header && inclIP {
		hasIP := false
		for _, f := range fields {
			if f == "ip" {
				hasIP = true
				break
			}
		}
		if !hasIP {
			effFields = append(effFields, "ip")
		}
	}
	effFields = append(effFields, fields...)

	if header {
		hdrs := make([]string, len(effFields))
		for i, f := range effFields {
			hdrs[i] = strings.ReplaceAll(f, ".", "_")
		}
		fmt.Println(encodeToCsvLine(hdrs))
	}

	for _, ip := range order {
		res := data[ip]
		vals := make([]string, len(effFields))
		for i, f := range effFields {
			vals[i] = getCompareFieldValue(res, f)
		}
		fmt.Println(encodeToCsvLine(vals))
	}
	return nil
}
