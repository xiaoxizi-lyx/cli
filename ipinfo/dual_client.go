package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

type DualClient struct {
	HTTPClient    *http.Client
	IPLarkBaseURL string
	IPLarkToken   string
	LiteBaseURL   string
	LiteToken     string
	UserAgent     string
	Cache         *BoltdbCache
}

type TokenFlags struct {
	Token       string
	IPLarkToken string
	LiteToken   string
	Mode        string
}

func cliUserAgent() string {
	return fmt.Sprintf(
		"IPinfoDualCli/%s (os/%s - arch/%s)",
		version, runtime.GOOS, runtime.GOARCH,
	)
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			prev := via[len(via)-1]
			if !strings.EqualFold(req.URL.Host, prev.URL.Host) {
				req.Header.Del("Authorization")
			}
			return nil
		},
	}
}

func prepareDualClient(tf TokenFlags) (*DualClient, error) {
	iplarkFlag := tf.IPLarkToken
	liteFlag := tf.LiteToken
	if tf.Token != "" {
		switch tf.Mode {
		case modeLite:
			if liteFlag == "" {
				liteFlag = tf.Token
			}
		case modeIPLark:
			if iplarkFlag == "" {
				iplarkFlag = tf.Token
			}
		default:
			if iplarkFlag == "" {
				iplarkFlag = tf.Token
			}
		}
	}

	liteTok, _, err := resolveToken(liteFlag)
	if err != nil {
		return nil, err
	}
	iplarkTok, _ := resolveIPLarkToken(iplarkFlag)

	var cache *BoltdbCache
	if gConfig.CacheEnabled && !fNoCache {
		boltdbCache, err := NewBoltdbCache()
		if err != nil {
			fmt.Fprintf(os.Stderr, "warn: cache will not be used: %v\n", err)
		} else {
			cache = boltdbCache
		}
	}

	return &DualClient{
		HTTPClient:    newHTTPClient(),
		IPLarkBaseURL: resolveIPLarkBaseURL(),
		IPLarkToken:   iplarkTok,
		LiteBaseURL:   resolveLiteBaseURL(),
		LiteToken:     liteTok,
		UserAgent:     cliUserAgent(),
		Cache:         cache,
	}, nil
}

func (c *DualClient) Close() {
	if c != nil && c.Cache != nil {
		_ = c.Cache.Close()
	}
}

func (c *DualClient) doJSON(ctx context.Context, rawURL, token string, out interface{}) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	start := time.Now()
	resp, err := c.HTTPClient.Do(req)
	latencyMs := time.Since(start).Milliseconds()
	if err != nil {
		return latencyMs, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return latencyMs, err
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return latencyMs, formatAPIError(resp.StatusCode, body)
	}

	if err := json.Unmarshal(body, out); err != nil {
		return latencyMs, fmt.Errorf("invalid JSON response: %w", err)
	}
	return latencyMs, nil
}

func formatAPIError(status int, body []byte) error {
	var errObj struct {
		Error interface{} `json:"error"`
		Msg   string      `json:"message"`
	}
	if json.Unmarshal(body, &errObj) == nil {
		switch e := errObj.Error.(type) {
		case string:
			if e != "" {
				return fmt.Errorf("HTTP %d: %s", status, e)
			}
		case map[string]interface{}:
			title, _ := e["title"].(string)
			msg, _ := e["message"].(string)
			if title != "" && msg != "" {
				return fmt.Errorf("HTTP %d: %s: %s", status, title, msg)
			}
			if msg != "" {
				return fmt.Errorf("HTTP %d: %s", status, msg)
			}
			if title != "" {
				return fmt.Errorf("HTTP %d: %s", status, title)
			}
		}
		if errObj.Msg != "" {
			return fmt.Errorf("HTTP %d: %s", status, errObj.Msg)
		}
	}
	snippet := strings.TrimSpace(string(body))
	if len(snippet) > 160 {
		snippet = snippet[:160] + "..."
	}
	if snippet != "" {
		return fmt.Errorf("HTTP %d: %s", status, snippet)
	}
	return fmt.Errorf("HTTP %d", status)
}

func (c *DualClient) FetchIPLark(ctx context.Context, ipStr string) (*IPLarkResult, int64, bool, error) {
	if ipStr == "" {
		return nil, 0, false, errors.New("iplark requires an IP address")
	}

	cacheKey := "iplark:" + ipStr
	if c.Cache != nil {
		if v, err := c.Cache.Get(cacheKey); err == nil {
			if res, ok := v.(*IPLarkResult); ok && res != nil {
				return res, 0, true, nil
			}
		}
	}

	if strings.TrimSpace(c.IPLarkBaseURL) == "" {
		return nil, 0, false, fmt.Errorf("missing %s (or config iplark_base_url)", iplarkBaseURLEnvVar)
	}
	u, err := url.Parse(c.IPLarkBaseURL)
	if err != nil {
		return nil, 0, false, fmt.Errorf("invalid iplark base URL: %w", err)
	}
	q := u.Query()
	q.Set("ip", ipStr)
	u.RawQuery = q.Encode()

	if c.IPLarkToken == "" {
		return nil, 0, false, fmt.Errorf("missing %s (or --iplark-token / config)", iplarkKeyEnvVar)
	}

	res := new(IPLarkResult)
	latency, err := c.doJSON(ctx, u.String(), c.IPLarkToken, res)
	if err != nil {
		return nil, latency, false, err
	}
	if res.IP == "" {
		res.IP = ipStr
	}

	if c.Cache != nil {
		_ = c.Cache.Set(cacheKey, res)
	}
	return res, latency, false, nil
}

func (c *DualClient) FetchLite(ctx context.Context, ipStr string) (*IPInfoLiteResult, int64, bool, error) {
	isMe := ipStr == ""
	cacheKey := "lite:" + ipStr
	if !isMe && c.Cache != nil {
		if v, err := c.Cache.Get(cacheKey); err == nil {
			if res, ok := v.(*IPInfoLiteResult); ok && res != nil {
				return res, 0, true, nil
			}
		}
	}

	target := "me"
	if !isMe {
		target = url.PathEscape(ipStr)
	}
	rawURL := strings.TrimRight(c.LiteBaseURL, "/") + "/lite/" + target

	if c.LiteToken == "" {
		return nil, 0, false, fmt.Errorf("missing %s / %s (or --ipinfo-token / config)", ipinfoKeyEnvVar, tokenEnvVar)
	}

	res := new(IPInfoLiteResult)
	latency, err := c.doJSON(ctx, rawURL, c.LiteToken, res)
	if err != nil {
		return nil, latency, false, err
	}
	if res.IP == "" && !isMe {
		res.IP = ipStr
	}

	if c.Cache != nil && res.IP != "" {
		_ = c.Cache.Set("lite:"+res.IP, res)
	}
	return res, latency, false, nil
}

func (c *DualClient) LookupIP(ctx context.Context, ip net.IP, mode string) (*CompareResult, *RawCompareResult) {
	ipStr := ""
	if ip != nil {
		ipStr = ip.String()
	}

	if isBogon(ip) {
		cmp := buildCompareResult(ipStr, mode, true, nil, nil, nil, nil, nil)
		raw := &RawCompareResult{IP: ipStr, Bogon: true, Mode: mode}
		return cmp, raw
	}

	wantIPLark := mode == modeCompare || mode == modeIPLark
	wantLite := mode == modeCompare || mode == modeLite

	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		iplarkRes *IPLarkResult
		liteRes   *IPInfoLiteResult
		latencies = make(map[string]int64, 2)
		cached    = make(map[string]bool, 2)
		errs      = make(map[string]string, 2)
	)

	if wantIPLark {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, lat, hit, err := c.FetchIPLark(ctx, ipStr)
			mu.Lock()
			defer mu.Unlock()
			latencies[modeIPLark] = lat
			if hit {
				cached[modeIPLark] = true
			}
			if err != nil {
				errs[modeIPLark] = err.Error()
			} else {
				iplarkRes = res
			}
		}()
	}

	if wantLite {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, lat, hit, err := c.FetchLite(ctx, ipStr)
			mu.Lock()
			defer mu.Unlock()
			latencies[modeLite] = lat
			if hit {
				cached[modeLite] = true
			}
			if err != nil {
				errs[modeLite] = err.Error()
			} else {
				liteRes = res
			}
		}()
	}

	wg.Wait()

	cmp := buildCompareResult(ipStr, mode, false, iplarkRes, liteRes, latencies, cached, errs)
	raw := &RawCompareResult{
		IP:        ipStr,
		Mode:      mode,
		IPLark:    iplarkRes,
		Lite:      liteRes,
		LatencyMs: copyInt64Map(latencies),
		Cached:    copyBoolMap(cached),
		Errors:    copyStringMap(errs),
	}
	return cmp, raw
}

func (c *DualClient) LookupMyIP(ctx context.Context, mode string) (*CompareResult, *RawCompareResult, error) {
	liteRes, liteLat, liteHit, err := c.FetchLite(ctx, "")
	if err != nil {
		return nil, nil, fmt.Errorf("failed to detect public IP via IPinfo Lite /lite/me: %w", err)
	}
	ipStr := strings.TrimSpace(liteRes.IP)
	if ipStr == "" {
		return nil, nil, errors.New("IPinfo Lite /lite/me returned an empty IP")
	}

	latencies := make(map[string]int64, 2)
	cached := make(map[string]bool, 2)
	errs := make(map[string]string, 2)

	var (
		finalLite   *IPInfoLiteResult
		finalIPLark *IPLarkResult
	)

	if mode == modeCompare || mode == modeLite {
		finalLite = liteRes
		latencies[modeLite] = liteLat
		if liteHit {
			cached[modeLite] = true
		}
	}

	if mode == modeCompare || mode == modeIPLark {
		ipRes, ipLat, ipHit, ipErr := c.FetchIPLark(ctx, ipStr)
		latencies[modeIPLark] = ipLat
		if ipHit {
			cached[modeIPLark] = true
		}
		if ipErr != nil {
			errs[modeIPLark] = ipErr.Error()
		} else {
			finalIPLark = ipRes
		}
	}

	cmp := buildCompareResult(ipStr, mode, false, finalIPLark, finalLite, latencies, cached, errs)
	raw := &RawCompareResult{
		IP:        ipStr,
		Mode:      mode,
		IPLark:    finalIPLark,
		Lite:      finalLite,
		LatencyMs: copyInt64Map(latencies),
		Cached:    copyBoolMap(cached),
		Errors:    copyStringMap(errs),
	}
	return cmp, raw, nil
}

func allRequestedFailed(res *CompareResult) bool {
	if res == nil || res.Summary.Bogon {
		return false
	}
	switch res.Summary.Mode {
	case modeIPLark:
		return res.IPLarkOnly == nil && len(res.Summary.Errors) > 0
	case modeLite:
		return res.Summary.Errors[modeLite] != ""
	default:
		return res.IPLarkOnly == nil && res.Summary.Errors[modeLite] != "" && res.Summary.Errors[modeIPLark] != ""
	}
}

func (c *DualClient) LookupBulk(
	ctx context.Context,
	ips []net.IP,
	mode string,
	concurrency int,
) (map[string]*CompareResult, map[string]*RawCompareResult, []string) {
	if concurrency < 1 {
		concurrency = defaultConcurrency
	}

	seen := make(map[string]struct{}, len(ips))
	order := make([]string, 0, len(ips))
	uniq := make([]net.IP, 0, len(ips))
	for _, ip := range ips {
		if ip == nil {
			continue
		}
		s := ip.String()
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		order = append(order, s)
		uniq = append(uniq, ip)
	}

	cmpMap := make(map[string]*CompareResult, len(uniq))
	rawMap := make(map[string]*RawCompareResult, len(uniq))
	sem := make(chan struct{}, concurrency)

	var (
		wg sync.WaitGroup
		mu sync.Mutex
	)

	for _, ip := range uniq {
		ipCopy := ip
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			cmp, raw := c.LookupIP(ctx, ipCopy, mode)
			mu.Lock()
			cmpMap[ipCopy.String()] = cmp
			rawMap[ipCopy.String()] = raw
			mu.Unlock()
		}()
	}
	wg.Wait()

	return cmpMap, rawMap, order
}
