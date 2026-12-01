// Package fundamentals supplies display-only company metrics. It never supplies
// quotes, margin, execution prices or settlement values.
package fundamentals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Dhiraj10002/Stock-Simulator/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type Metric struct {
	Label string `json:"label"`
	Value string `json:"value"`
}
type Snapshot struct {
	Symbol      string   `json:"symbol"`
	Source      string   `json:"source"`
	Status      string   `json:"status"`
	Message     string   `json:"message,omitempty"`
	RetrievedAt string   `json:"retrieved_at,omitempty"`
	Stale       bool     `json:"stale,omitempty"`
	Metrics     []Metric `json:"metrics"`
}
type Service struct {
	key, endpoint, prefix string
	cache                 *redis.Client
	client                *http.Client
	knownEquity           func(context.Context, string) bool
	budget                BudgetPolicy
}

const (
	freshTTL   = 7 * 24 * time.Hour
	staleTTL   = 30 * 24 * time.Hour
	failureTTL = 5 * time.Minute
)

// CycleID is an operator-managed identifier for a confirmed provider allowance.
// A credential change or calendar month must not silently reset the budget.
type BudgetPolicy struct {
	DailyLimit int
	CycleLimit int
	CycleID    string
}

func defaultBudget(policy BudgetPolicy) BudgetPolicy {
	if policy.DailyLimit == 0 {
		policy.DailyLimit = 14
	}
	if policy.CycleLimit == 0 {
		policy.CycleLimit = 450
	}
	policy.CycleID = strings.TrimSpace(policy.CycleID)
	if policy.CycleID == "" {
		policy.CycleID = "initial"
	}
	return policy
}

// Only official vendor origins are allowed. No user-controlled URL or API key is
// placed in a URL, response, log or client-side bundle.
func New(key, plan string, client *redis.Client, knownEquity func(context.Context, string) bool, policies ...BudgetPolicy) *Service {
	var policy BudgetPolicy
	if len(policies) > 0 {
		policy = policies[0]
	}
	policy = defaultBudget(policy)
	hosts := map[string]string{"free": "stock", "hobby": "stock", "developer": "dev", "analyst": "analyst", "growth analyst": "analyst", "growth-analyst": "analyst", "growth_analyst": "analyst", "pro": "pro"}
	host := hosts[strings.ToLower(strings.TrimSpace(plan))]
	if host == "" {
		host = "stock"
	}
	return &Service{key: strings.TrimSpace(key), endpoint: "https://" + host + ".indianapi.in/stock", prefix: "market:fundamentals:indianapi:", cache: client,
		client: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, knownEquity: knownEquity, budget: policy}
}

func unavailable(symbol, status, message string) Snapshot {
	return Snapshot{Symbol: symbol, Source: "IndianAPI", Status: status, Message: message, Metrics: []Metric{}}
}

func (s *Service) Get(ctx context.Context, symbol string) Snapshot {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	symbol = strings.TrimSuffix(strings.ToUpper(strings.TrimSpace(symbol)), "-EQ")
	if len(symbol) == 0 || len(symbol) > 40 || s.knownEquity == nil || !s.knownEquity(ctx, symbol) {
		return unavailable(symbol, "UNAVAILABLE", "Company is not a current NSE equity in the instrument master.")
	}
	if s.cache == nil {
		if s.key == "" {
			return unavailable(symbol, "NOT_CONFIGURED", "A company fundamentals provider is not configured.")
		}
		return unavailable(symbol, "UNAVAILABLE", "Fundamentals cache unavailable.")
	}
	// v2 excludes legacy snapshots that used weaker exchange identity checks.
	cacheKey := s.prefix + "v2:" + symbol
	failureKey := cacheKey + ":failure"
	var last Snapshot
	if raw, err := s.cache.Get(ctx, cacheKey).Result(); err == nil {
		var snapshot Snapshot
		if json.Unmarshal([]byte(raw), &snapshot) == nil && snapshot.Symbol == symbol &&
			snapshot.Source == "IndianAPI" && snapshot.Status == "AVAILABLE" && len(snapshot.Metrics) > 0 {
			if retrieved, err := time.Parse(time.RFC3339, snapshot.RetrievedAt); err == nil {
				age := time.Since(retrieved)
				if age >= 0 && age < staleTTL {
					last = snapshot
					if age < freshTTL {
						return snapshot
					}
				}
			}
		}
	} else if !errors.Is(err, redis.Nil) {
		return unavailable(symbol, "UNAVAILABLE", "Fundamentals cache unavailable.")
	}
	fallback := func(failure Snapshot) Snapshot {
		if last.Status == "AVAILABLE" {
			last.Stale = true
			last.Message = "Showing previously retrieved fundamentals. " + failure.Message
			return last
		}
		return failure
	}
	if s.key == "" {
		return fallback(unavailable(symbol, "NOT_CONFIGURED", "A company fundamentals provider is not configured."))
	}
	if raw, err := s.cache.Get(ctx, failureKey).Result(); err == nil {
		var failure Snapshot
		if json.Unmarshal([]byte(raw), &failure) == nil && failure.Symbol == symbol && failure.Status != "AVAILABLE" {
			return fallback(failure)
		}
	} else if !errors.Is(err, redis.Nil) {
		return fallback(unavailable(symbol, "UNAVAILABLE", "Fundamentals cache unavailable."))
	}
	lockToken := uuid.NewString()
	lockKey := cacheKey + ":lock"
	locked, err := s.cache.SetNX(ctx, lockKey, lockToken, 20*time.Second).Result()
	if err != nil || !locked {
		return fallback(unavailable(symbol, "UPDATING", "Company fundamentals are being refreshed. Try again shortly."))
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = s.cache.Eval(cleanup, `if redis.call('GET',KEYS[1])==ARGV[1] then return redis.call('DEL',KEYS[1]) end return 0`, []string{lockKey}, lockToken).Err()
	}()
	// Atomic shared accounting: every upstream attempt counts, including failures.
	// Cycle counters deliberately do not expire; only a verified renewal permits
	// the operator to change the configured cycle identifier.
	budgetKey := s.prefix + "budget:" + time.Now().UTC().Format("2006-01-02")
	cycleKey := s.prefix + "cycle:" + s.budget.CycleID
	cooldownKey := s.prefix + "cooldown"
	allowed, err := s.cache.Eval(ctx, `
if redis.call('EXISTS',KEYS[4]) == 1 then return -1 end
local daily=tonumber(redis.call('GET',KEYS[1]) or '0')
local cycle=tonumber(redis.call('GET',KEYS[2]) or '0')
if daily>=tonumber(ARGV[1]) or cycle>=tonumber(ARGV[2]) then return 0 end
if not redis.call('SET',KEYS[3],'1','NX','EX',1) then return 0 end
redis.call('INCR',KEYS[1])
redis.call('EXPIRE',KEYS[1],172800)
redis.call('INCR',KEYS[2])
return 1
`, []string{budgetKey, cycleKey, s.prefix + "burst", cooldownKey}, s.budget.DailyLimit, s.budget.CycleLimit).Int()
	if err != nil {
		return fallback(unavailable(symbol, "UNAVAILABLE", "Fundamentals quota storage unavailable."))
	}
	if allowed == -1 {
		return fallback(unavailable(symbol, "RATE_LIMITED", "Company fundamentals provider is temporarily paused after an access or quota error."))
	}
	if allowed != 1 {
		return fallback(unavailable(symbol, "RATE_LIMITED", "Fundamentals refresh budget reached. Cached company data remains available."))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.endpoint+"?symbol="+url.QueryEscape(symbol), nil)
	if err != nil {
		return fallback(unavailable(symbol, "UNAVAILABLE", "Fundamentals request unavailable."))
	}
	req.Header.Set("X-API-Key", s.key)
	req.Header.Set("Accept", "application/json")
	result := unavailable(symbol, "UNAVAILABLE", "Company fundamentals provider is unavailable.")
	var cooldown time.Duration
	resp, err := s.client.Do(req)
	if err != nil {
		var netErr net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
			result.Message = "Company fundamentals provider timed out."
		} else {
			result.Message = "Company fundamentals provider connection failed."
		}
		slog.Warn("company fundamentals request failed", "symbol", symbol, "reason", result.Message)
	} else {
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			result = providerHTTPFailure(symbol, resp.StatusCode)
			cooldown = providerCooldown(resp.StatusCode, resp.Header.Get("Retry-After"))
			slog.Warn("company fundamentals HTTP failure", "symbol", symbol, "status", resp.StatusCode)
		} else {
			raw, readErr := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
			if readErr != nil || len(raw) > 2<<20 {
				result.Message = "Company fundamentals provider response could not be read."
			} else if parsed, parseErr := normalize(raw, symbol); parseErr == nil {
				result = parsed
			} else {
				result.Message = "Provider company identity or metric format could not be verified."
			}
			if result.Status != "AVAILABLE" {
				slog.Warn("company fundamentals response rejected", "symbol", symbol, "reason", result.Message)
			}
		}
	}
	// A canceled browser request must not prevent recording a provider quota
	// response. Keep this detached cache write strictly bounded.
	persist, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	if cooldown > 0 {
		// Never shorten an existing provider-wide pause with a later response.
		if err := s.cache.Eval(persist, `local ttl=redis.call('PTTL',KEYS[1]); if ttl < tonumber(ARGV[1]) then redis.call('SET',KEYS[1],'1','PX',ARGV[1]) end return 1`, []string{cooldownKey}, cooldown.Milliseconds()).Err(); err != nil {
			slog.Warn("company fundamentals cooldown persistence failed")
		}
	}
	if raw, err := json.Marshal(result); err == nil {
		if result.Status == "AVAILABLE" {
			_ = s.cache.Set(persist, cacheKey, raw, staleTTL).Err()
			_ = s.cache.Del(persist, failureKey).Err()
		} else {
			_ = s.cache.Set(persist, failureKey, raw, failureTTL).Err()
		}
	}
	if result.Status != "AVAILABLE" {
		return fallback(result)
	}
	return result
}

func providerCooldown(status int, retryAfter string) time.Duration {
	var pause time.Duration
	switch status {
	case http.StatusPaymentRequired, http.StatusTooManyRequests:
		pause = 24 * time.Hour
	case http.StatusUnauthorized, http.StatusForbidden:
		pause = time.Hour
	default:
		return 0
	}
	// Honor a longer valid Retry-After, capped at seven days.
	if seconds, err := strconv.ParseInt(retryAfter, 10, 64); err == nil && seconds > 0 {
		if seconds > 7*24*3600 {
			seconds = 7 * 24 * 3600
		}
		pause = max(pause, time.Duration(seconds)*time.Second)
	} else if until, err := http.ParseTime(retryAfter); err == nil {
		pause = max(pause, min(time.Until(until), 7*24*time.Hour))
	}
	return pause
}

// Do not expose vendor response bodies or credentials to clients or logs.
func providerHTTPFailure(symbol string, status int) Snapshot {
	switch status {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return unavailable(symbol, "UNAVAILABLE", "Company fundamentals provider access failed. Check the API key, subscription and plan host.")
	case http.StatusPaymentRequired, http.StatusTooManyRequests:
		return unavailable(symbol, "RATE_LIMITED", "Company fundamentals provider rate limit or quota reached.")
	default:
		return unavailable(symbol, "UNAVAILABLE", "Company fundamentals provider returned an unexpected HTTP status.")
	}
}

type keyMetricItem struct {
	DisplayName string `json:"displayName"`
	Key         string `json:"key"`
	Value       any    `json:"value"`
}

func findMetricValue(sections map[string][]keyMetricItem, section string, keys ...string) string {
	items, ok := sections[section]
	if !ok {
		return ""
	}
	for _, targetKey := range keys {
		for _, item := range items {
			if strings.EqualFold(item.Key, targetKey) {
				if item.Value == nil {
					continue
				}
				s := fmt.Sprint(item.Value)
				s = strings.TrimSpace(s)
				if s != "" && s != "-" && !strings.EqualFold(s, "null") && !strings.EqualFold(s, "none") && !strings.EqualFold(s, "nan") {
					return s
				}
			}
		}
	}
	return ""
}

func extractCuratedMetrics(raw []byte) []Metric {
	var payload struct {
		Industry string `json:"industry"`
		Reusable struct {
			MarketCap string `json:"marketCap"`
			PE        string `json:"pPerEBasicExcludingExtraordinaryItemsTTM"`
		} `json:"stockDetailsReusableData"`
		KeyMetrics map[string][]keyMetricItem `json:"keyMetrics"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil
	}

	var metrics []Metric

	if ind := strings.TrimSpace(payload.Industry); ind != "" && !strings.EqualFold(ind, "null") {
		metrics = append(metrics, Metric{Label: "Industry / Sector", Value: ind})
	}

	mc := findMetricValue(payload.KeyMetrics, "priceandVolume", "marketCap")
	if mc == "" {
		mc = strings.TrimSpace(payload.Reusable.MarketCap)
	}
	if mc != "" {
		if f, err := strconv.ParseFloat(mc, 64); err == nil && f > 0 {
			metrics = append(metrics, Metric{Label: "Market Cap", Value: fmt.Sprintf("₹%.2f Cr", f)})
		} else {
			metrics = append(metrics, Metric{Label: "Market Cap", Value: "₹" + mc + " Cr"})
		}
	}

	pe := findMetricValue(payload.KeyMetrics, "valuation", "pPerEBasicExcludingExtraordinaryItemsTTM", "pPerEIncludingExtraordinaryItemsTTM", "pPerENormalizedMostRecentFiscalYear")
	if pe == "" {
		pe = strings.TrimSpace(payload.Reusable.PE)
	}
	if pe != "" {
		metrics = append(metrics, Metric{Label: "P/E Ratio (TTM)", Value: pe})
	}

	if pb := findMetricValue(payload.KeyMetrics, "valuation", "priceToTangibleBookMostFiscalYear", "priceToBookMostRecentQuarter", "priceToBookValueRatio"); pb != "" {
		metrics = append(metrics, Metric{Label: "P/B Ratio", Value: pb})
	}

	if eps := findMetricValue(payload.KeyMetrics, "persharedata", "ePSIncludingExtraOrdinaryItemsTrailing12Month", "ePSBasicExcludingExtraordinaryItemsItrailing12Month", "ePSBasicExcludingExtraordinaryItemsMostRecentFiscalYear"); eps != "" {
		metrics = append(metrics, Metric{Label: "EPS (TTM)", Value: "₹" + eps})
	}

	if div := findMetricValue(payload.KeyMetrics, "valuation", "dividendYieldIndicatedAnnualDividendDividedByClosingprice", "dividendYield5YearAverage", "currentDividendYieldCommonStockPrimaryIssueLTM"); div != "" {
		metrics = append(metrics, Metric{Label: "Dividend Yield", Value: div + "%"})
	}

	if bv := findMetricValue(payload.KeyMetrics, "persharedata", "bookValuePerShare MostRecentFiscalYear", "bookValueTangibleperSharemostRecentQuarter"); bv != "" {
		metrics = append(metrics, Metric{Label: "Book Value / Share", Value: "₹" + bv})
	}

	if roe := findMetricValue(payload.KeyMetrics, "mgmtEffectiveness", "returnOnAverageEquityMostRecentFiscalYear", "returnOnAverageEquity5YearAverage"); roe != "" {
		metrics = append(metrics, Metric{Label: "Return on Equity (ROE)", Value: roe + "%"})
	}

	if roi := findMetricValue(payload.KeyMetrics, "mgmtEffectiveness", "returnOnInvestmentMostRecentFiscalYear", "returnOnInvestment5YearAverage"); roi != "" {
		metrics = append(metrics, Metric{Label: "ROCE / ROI", Value: roi + "%"})
	}

	if opm := findMetricValue(payload.KeyMetrics, "margins", "operatingMarginTrailing12Month", "operatingMargin5YearAverage"); opm != "" {
		metrics = append(metrics, Metric{Label: "Operating Margin", Value: opm + "%"})
	}

	if npm := findMetricValue(payload.KeyMetrics, "margins", "netProfitMarginPercentTrailing12Month", "netProfitMargin5YearAverage"); npm != "" {
		metrics = append(metrics, Metric{Label: "Net Profit Margin", Value: npm + "%"})
	}

	if de := findMetricValue(payload.KeyMetrics, "financialstrength", "totalDebtPerTotalEquityMostRecentFiscalYear", "ltDebtPerEquityMostRecentFiscalYear"); de != "" {
		metrics = append(metrics, Metric{Label: "Debt to Equity", Value: de})
	}

	if beta := findMetricValue(payload.KeyMetrics, "priceandVolume", "beta"); beta != "" {
		metrics = append(metrics, Metric{Label: "Beta (1Y Volatility)", Value: beta})
	}

	return metrics
}

// Preserve provider labels, units and reporting periods. Do not invent a P/E,
// EPS, currency, market-cap scale or 'as of' date from an undocumented field.
func normalize(raw []byte, symbol string) (Snapshot, error) {
	var payload struct {
		Ticker         string `json:"tickerId"`
		CompanyProfile struct {
			ExchangeCodeNse string `json:"exchangeCodeNse"`
			ExchangeCodeBse string `json:"exchangeCodeBse"`
		} `json:"companyProfile"`
		Metrics json.RawMessage `json:"keyMetrics"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return Snapshot{}, errors.New("malformed response")
	}
	// The vendor tickerId can be its internal identifier rather than an NSE
	// exchange symbol. Prefer the explicit NSE code when provided; never
	// substitute a BSE-only code for an NSE identity.
	identity := strings.TrimSpace(payload.CompanyProfile.ExchangeCodeNse)
	if identity == "" {
		identity = strings.TrimSpace(payload.Ticker)
	}
	if !strings.EqualFold(strings.TrimSuffix(strings.ToUpper(identity), "-EQ"), symbol) {
		return Snapshot{}, errors.New("identity unverified")
	}
	curated := extractCuratedMetrics(raw)
	if len(curated) >= 2 {
		return Snapshot{
			Symbol:      symbol,
			Source:      "IndianAPI",
			Status:      "AVAILABLE",
			RetrievedAt: time.Now().UTC().Format(time.RFC3339),
			Metrics:     curated,
		}, nil
	}
	var metrics any
	d := json.NewDecoder(strings.NewReader(string(payload.Metrics)))
	d.UseNumber()
	if err := d.Decode(&metrics); err != nil {
		return Snapshot{}, err
	}
	result := Snapshot{Symbol: symbol, Source: "IndianAPI", Status: "AVAILABLE", RetrievedAt: time.Now().UTC().Format(time.RFC3339), Metrics: []Metric{}}
	var walk func(any, string, int)
	walk = func(value any, label string, depth int) {
		if depth > 4 || len(result.Metrics) >= 40 || len(label) > 180 {
			return
		}
		switch v := value.(type) {
		case map[string]any:
			keys := make([]string, 0, len(v))
			for k := range v {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, key := range keys {
				next := key
				if label != "" {
					next = label + " · " + key
				}
				walk(v[key], next, depth+1)
			}
		case []any:
			// Labeled rows retain a supplied period/unit; unknown array shapes are omitted.
			for _, row := range v {
				if obj, ok := row.(map[string]any); ok {
					name, _ := obj["displayName"].(string)
					if name == "" {
						name, _ = obj["label"].(string)
					}
					if name == "" {
						name, _ = obj["name"].(string)
					}
					name = strings.TrimSpace(name)
					if name == "" {
						continue
					}
					for _, k := range []string{"period", "unit"} {
						if suffix, ok := obj[k].(string); ok && suffix != "" {
							name += " (" + suffix + ")"
						}
					}
					if name != "" {
						walk(obj["value"], name, depth+1)
					}
				}
			}
		case json.Number:
			if label != "" {
				result.Metrics = append(result.Metrics, Metric{Label: label, Value: v.String()})
			}
		case string:
			v = strings.TrimSpace(v)
			if label != "" && v != "" && len(v) <= 100 && len(label) <= 180 && v != "-" && !strings.EqualFold(v, "null") && !strings.EqualFold(v, "nan") {
				result.Metrics = append(result.Metrics, Metric{Label: label, Value: v})
			}
		}
	}
	walk(metrics, "", 0)
	if len(result.Metrics) == 0 {
		return Snapshot{}, errors.New("no verified metrics")
	}
	return result, nil
}

func (s *Service) Handler(c *gin.Context) {
	response.Success(c, http.StatusOK, "Company fundamentals", s.Get(c.Request.Context(), c.Param("symbol")))
}
