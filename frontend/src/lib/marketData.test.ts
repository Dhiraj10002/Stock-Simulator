import test from "node:test";
import assert from "node:assert/strict";
import { aggregateCandles, historyRequest, quoteLabel, hasFreshMarketPreview, isRecentOrderPreview } from "./marketData";

test("missing stream is not proof of synthetic history", () => {
  assert.equal(quoteLabel(undefined), "UNAVAILABLE");
  const quote = { symbol: "TEST", price_paise: 100, source: "angelone_live", updated_at: new Date(0).toISOString() };
  assert.equal(quoteLabel(quote, 130000), "LAST AVAILABLE");
  assert.equal(quoteLabel({ ...quote, source: "synthetic_gbm" }, 1000), "SIMULATED");
  assert.equal(quoteLabel({ ...quote, source: "synthetic_gbm" }, 130000), "LAST AVAILABLE");
  assert.equal(quoteLabel({ ...quote, updated_at: "invalid" }), "UNAVAILABLE");
});
test("history request always uses standard 1-minute interval for native aggregation", () => {
  assert.equal(historyRequest("1m").interval, "ONE_MINUTE");
  assert.equal(historyRequest("5m").interval, "ONE_MINUTE");
  assert.equal(historyRequest("15m").interval, "ONE_MINUTE");
});
test("five-minute aggregation respects session anchor and preserves OHLC and volume", () => {
  const open = Date.parse("2026-09-16T09:15:00+05:30") / 1000;
  const bars = [0, 1, 5].map((offset, i) => ({ timestamp: open + offset * 60, open_paise: 100 + i, high_paise: 110 + i, low_paise: 90 + i, close_paise: 105 + i, volume: 10 }));
  const result = aggregateCandles(bars, "5m");
  assert.equal(result.length, 2);
  assert.equal(result[0].timestamp, open);
  assert.equal(result[0].high_paise, 111);
  assert.equal(result[0].close_paise, 106);
  assert.equal(result[0].volume, 20);
});

test("market preview requires a positive real quote with a valid exchange timestamp", () => {
  const now = Date.parse("2026-12-11T07:20:00Z");
  const preview = { quote_source: "angelone_live", quote_updated_at: new Date(now - 1000).toISOString(), estimated_price_paise: 21681 };
  assert.equal(hasFreshMarketPreview(preview, now), true);
  assert.equal(hasFreshMarketPreview(undefined, now), false);
  assert.equal(hasFreshMarketPreview({ ...preview, quote_source: "synthetic_gbm" }, now), false);
  assert.equal(hasFreshMarketPreview({ ...preview, quote_updated_at: undefined }, now), false);
  assert.equal(hasFreshMarketPreview({ ...preview, quote_updated_at: "invalid" }, now), false);
  assert.equal(hasFreshMarketPreview({ ...preview, quote_updated_at: new Date(now - 120001).toISOString() }, now), false);
  assert.equal(hasFreshMarketPreview({ ...preview, quote_updated_at: new Date(now + 5001).toISOString() }, now), false);
  for (const estimated_price_paise of [0, -1, NaN, Infinity, 1.5])
    assert.equal(hasFreshMarketPreview({ ...preview, estimated_price_paise }, now), false);
});
test("successful preview remains usable during polling only for a bounded period", () => {
  const now = 200000;
  assert.equal(isRecentOrderPreview(now - 5000, now), true);
  assert.equal(isRecentOrderPreview(now - 15001, now), false);
  assert.equal(isRecentOrderPreview(0, now), false);
  assert.equal(isRecentOrderPreview(now + 5001, now), false);
});
