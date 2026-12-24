package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fatih/color"
	"github.com/stretchr/testify/assert"
)

func sampleIPLark8888() *IPLarkResult {
	return &IPLarkResult{
		IP: "8.8.8.8",
		Geo: IPLarkGeo{
			RIR:           "ARIN",
			Continent:     "北美洲",
			ContinentEn:   "North America",
			ContinentCode: "NA",
			Country:       "美国",
			CountryEn:     "United States",
			CountryCode:   "US",
			Region:        "加利福尼亚州",
			RegionEn:      "California",
			City:          "芒廷维尤",
			CityEn:        "Mountain View",
			Longitude:     "-122.118",
			Latitude:      "38.009",
			Timezone:      "America/Los_Angeles",
			Org:           "Google LLC",
			OrgEn:         "Google LLC",
			ISP:           "Google LLC",
			ASN:           "AS15169",
			Domain:        "google.com",
			IsAnycast:     true,
		},
		Privacy: IPLarkPrivacy{
			Type:         "hosting",
			IsDatacenter: true,
		},
	}
}

func sampleLite8888() *IPInfoLiteResult {
	return &IPInfoLiteResult{
		IP:            "8.8.8.8",
		ASN:           "AS15169",
		ASName:        "Google LLC",
		ASDomain:      "google.com",
		CountryCode:   "US",
		Country:       "United States",
		ContinentCode: "NA",
		Continent:     "North America",
	}
}

func TestCompareNormalizationAndDiffs(t *testing.T) {
	a := sampleIPLark8888()
	b := sampleLite8888()

	res := buildCompareResult("8.8.8.8", modeCompare, false, a, b, nil, nil, nil)
	assert.Equal(t, 8, res.Summary.Compared)
	assert.Equal(t, 8, res.Summary.Matched)
	if assert.NotNil(t, res.Summary.AllMatch) {
		assert.True(t, *res.Summary.AllMatch)
	}
	assert.Empty(t, res.Summary.DiffFields)
	assert.Equal(t, severityMatch, res.Shared.Country.Severity)

	// "The Netherlands" vs "Netherlands" should normalize as matched.
	a.Geo.CountryEn = "Netherlands"
	b.Country = "The Netherlands"
	// Soft diff on ASName.
	b.ASName = "Google Inc"
	// Hard diff on CountryCode.
	b.CountryCode = "NL"

	res2 := buildCompareResult("8.8.8.8", modeCompare, false, a, b, nil, nil, nil)
	assert.Equal(t, 6, res2.Summary.Matched)
	assert.Equal(t, 8, res2.Summary.Compared)
	assert.Equal(t, severityNormalized, res2.Shared.Country.Severity)
	assert.Equal(t, severitySoftDiff, res2.Shared.ASName.Severity)
	assert.Equal(t, severityHardDiff, res2.Shared.CountryCode.Severity)
	assert.Equal(t, []string{"country_code", "as_name"}, res2.Summary.DiffFields)
}

func TestDisplayWidthAndSideLayoutAlignment(t *testing.T) {
	prevNoColor := color.NoColor
	color.NoColor = false
	defer func() { color.NoColor = prevNoColor }()

	assert.Equal(t, 4, displayWidth("美国"))
	assert.Equal(t, 6, displayWidth("US美国"))
	assert.Equal(t, 5, displayWidth("\x1b[31mhello\x1b[0m"))
	assert.Equal(t, "美国…", truncatePlain("美国加利福尼亚", 5))

	a := sampleIPLark8888()
	a.ThreatIntelligence.IsThreat = true
	b := sampleLite8888()
	res := buildCompareResult("8.8.8.8", modeCompare, false, a, b,
		map[string]int64{modeIPLark: 120, modeLite: 45}, nil, nil)

	side := renderCompareWithLayout(res, renderOptions{Lang: langBoth, Layout: layoutSide}, layoutSide, 118)
	var dividerCols []int
	for _, line := range strings.Split(strings.TrimSuffix(side, "\n"), "\n") {
		if idx := strings.Index(stripANSI(line), "│"); idx >= 0 {
			prefix := stripANSI(line)[:idx]
			dividerCols = append(dividerCols, displayWidth(prefix))
		}
	}
	if !assert.Greater(t, len(dividerCols), 5) {
		t.FailNow()
	}
	for _, col := range dividerCols {
		assert.Equal(t, dividerCols[0], col, "side-by-side column divider misaligned")
	}

	diffOnlyOut := stripANSI(renderCompareWithLayout(res, renderOptions{Lang: langBoth, Layout: layoutSide, DiffOnly: true}, layoutSide, 118))
	assert.Contains(t, diffOnlyOut, "(all 8 shared fields match)")

	stackOut := stripANSI(renderCompareWithLayout(res, renderOptions{Lang: langBoth, Layout: layoutStack}, layoutStack, 80))
	assert.Contains(t, stackOut, "Shared (iplark vs lite)")
	assert.Contains(t, stackOut, "iplark Only")
	assert.Contains(t, stackOut, "加利福尼亚州 / 芒廷维尤")
}

func TestDualClientMockQueriesCachingAndFallback(t *testing.T) {
	var iplarkHits int32
	var liteHits int32
	var failIPLark int32

	iplarkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer test-iplark", r.Header.Get("Authorization"))
		atomic.AddInt32(&iplarkHits, 1)
		if atomic.LoadInt32(&failIPLark) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"worker boom"}`))
			return
		}
		res := sampleIPLark8888()
		res.IP = r.URL.Query().Get("ip")
		_ = json.NewEncoder(w).Encode(res)
	}))
	defer iplarkSrv.Close()

	liteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer test-lite", r.Header.Get("Authorization"))
		atomic.AddInt32(&liteHits, 1)
		res := sampleLite8888()
		if r.URL.Path == "/lite/me" {
			res.IP = "1.1.1.1"
		} else {
			res.IP = strings.TrimPrefix(r.URL.Path, "/lite/")
		}
		_ = json.NewEncoder(w).Encode(res)
	}))
	defer liteSrv.Close()

	confDir := isolateConfigDir(t)
	cache, err := NewBoltdbCache()
	if err != nil {
		t.Fatalf("NewBoltdbCache: %v", err)
	}
	defer cache.Close()
	assert.FileExists(t, filepath.Join(confDir, "cache.boltdb"))

	client := &DualClient{
		HTTPClient:    iplarkSrv.Client(),
		IPLarkBaseURL: iplarkSrv.URL,
		IPLarkToken:   "test-iplark",
		LiteBaseURL:   liteSrv.URL,
		LiteToken:     "test-lite",
		Cache:         cache,
	}

	// Bogon skips HTTP completely.
	bogonRes, _ := client.LookupIP(context.Background(), net.ParseIP("192.168.1.1"), modeCompare)
	assert.True(t, bogonRes.Summary.Bogon)
	assert.Equal(t, int32(0), atomic.LoadInt32(&iplarkHits))
	assert.Equal(t, int32(0), atomic.LoadInt32(&liteHits))

	// First live lookup hits both servers.
	cmp1, raw1 := client.LookupIP(context.Background(), net.ParseIP("8.8.8.8"), modeCompare)
	assert.Equal(t, 8, cmp1.Summary.Matched)
	assert.NotNil(t, raw1.IPLark)
	assert.NotNil(t, raw1.Lite)
	assert.Equal(t, int32(1), atomic.LoadInt32(&iplarkHits))
	assert.Equal(t, int32(1), atomic.LoadInt32(&liteHits))

	// Second lookup comes from cache.
	cmp2, _ := client.LookupIP(context.Background(), net.ParseIP("8.8.8.8"), modeCompare)
	assert.True(t, cmp2.Summary.Cached[modeIPLark])
	assert.True(t, cmp2.Summary.Cached[modeLite])
	assert.Equal(t, int32(1), atomic.LoadInt32(&iplarkHits))
	assert.Equal(t, int32(1), atomic.LoadInt32(&liteHits))

	// Partial failure on uncached IP preserves working source.
	atomic.StoreInt32(&failIPLark, 1)
	cmpPartial, _ := client.LookupIP(context.Background(), net.ParseIP("8.8.4.4"), modeCompare)
	assert.Nil(t, cmpPartial.IPLarkOnly)
	assert.Contains(t, cmpPartial.Summary.Errors[modeIPLark], "worker boom")
	assert.Equal(t, "US", cmpPartial.Shared.CountryCode.Lite)
	assert.False(t, allRequestedFailed(cmpPartial))

	// LookupMyIP calls /lite/me once and enriches with iplark.
	atomic.StoreInt32(&failIPLark, 0)
	liteBefore := atomic.LoadInt32(&liteHits)
	myCmp, _, err := client.LookupMyIP(context.Background(), modeCompare)
	if err != nil {
		t.Fatalf("LookupMyIP: %v", err)
	}
	assert.Equal(t, "1.1.1.1", myCmp.Summary.IP)
	assert.Equal(t, 8, myCmp.Summary.Matched)
	assert.Equal(t, liteBefore+1, atomic.LoadInt32(&liteHits))

	// LookupBulk deduplicates repeated IPs.
	iplarkBefore := atomic.LoadInt32(&iplarkHits)
	cmpMap, _, order := client.LookupBulk(
		context.Background(),
		[]net.IP{net.ParseIP("9.9.9.9"), net.ParseIP("9.9.9.9")},
		modeCompare,
		2,
	)
	assert.Equal(t, []string{"9.9.9.9"}, order)
	assert.Contains(t, cmpMap, "9.9.9.9")
	assert.Equal(t, iplarkBefore+1, atomic.LoadInt32(&iplarkHits))
}

func TestFieldExtractionAndTokenPrecedence(t *testing.T) {
	a := sampleIPLark8888()
	a.ThreatIntelligence.IsThreat = true
	b := sampleLite8888()
	cmp := buildCompareResult("8.8.8.8", modeCompare, false, a, b, nil, nil, nil)

	assert.Equal(t, "US", getCompareFieldValue(cmp, "shared.country_code.iplark"))
	assert.Equal(t, "true", getCompareFieldValue(cmp, "shared.country_code.match"))
	assert.Equal(t, "芒廷维尤", getCompareFieldValue(cmp, "iplark_only.geo.city"))
	assert.Equal(t, "true", getCompareFieldValue(cmp, "iplark_only.threat_intelligence.is_threat"))
	assert.Equal(t, "8/8", getCompareFieldValue(cmp, "summary.match"))

	setupCredentials(t)
	t.Setenv(tokenEnvVar, "fallback-tok")
	t.Setenv(ipinfoKeyEnvVar, "preferred-key")
	tok, src, err := resolveToken("")
	assert.NoError(t, err)
	assert.Equal(t, "preferred-key", tok)
	assert.Equal(t, tokenSourceIPInfoKey, src)

	t.Setenv(iplarkKeyEnvVar, "lark-key")
	ltok, lsrc := resolveIPLarkToken("")
	assert.Equal(t, "lark-key", ltok)
	assert.Equal(t, tokenSourceIPLarkKey, lsrc)

	t.Setenv(iplarkBaseURLEnvVar, "")
	gConfig.IPLarkBaseURL = ""
	assert.Equal(t, "", resolveIPLarkBaseURL())
	emptyClient := &DualClient{IPLarkToken: "lark-key"}
	_, _, _, err = emptyClient.FetchIPLark(context.Background(), "8.8.8.8")
	if assert.Error(t, err) {
		assert.Contains(t, err.Error(), iplarkBaseURLEnvVar)
	}
}
