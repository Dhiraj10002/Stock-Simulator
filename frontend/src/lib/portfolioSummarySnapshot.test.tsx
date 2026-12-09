import test from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import PortfolioSummarySnapshot from "../components/dashboard/PortfolioSummarySnapshot";
import type { Portfolio } from "../types";
import { formatPaise } from "./format";

function renderSnapshot(realized: number, unrealized: number, valuationStatus: Portfolio["valuation_status"] = "STALE") {
  const portfolio: Portfolio = {
    invested_value_paise: 89148020,
    current_value_paise: 89148020 + unrealized,
    realized_pnl_paise: realized,
    unrealized_pnl_paise: unrealized,
    valuation_status: valuationStatus,
    positions: [],
  };
  return renderToStaticMarkup(createElement(PortfolioSummarySnapshot, { portfolio }));
}

function assertPnlColor(html: string, tag: "div" | "span", paise: number, expected: "emerald" | "rose") {
  const value = (paise > 0 ? "+" : "") + formatPaise(paise);
  const elements = [...html.matchAll(/<(div|span) class="([^"]+)">([^<]*)<\/\1>/g)];
  const match = elements.find((entry) => entry[1] === tag && entry[3] === value);
  assert.ok(match, `Expected to find ${value} in a ${tag}`);
  const classes = match[2].split(" ");
  const opposite = expected === "emerald" ? "rose" : "emerald";
  assert.ok(classes.includes(`text-${expected}-600`));
  assert.ok(classes.includes(`dark:text-${expected}-400`));
  assert.ok(!classes.includes(`text-${opposite}-600`));
  assert.ok(!classes.includes(`dark:text-${opposite}-400`));
}

test("realized loss stays red when lifetime P&L is positive", () => {
  const html = renderSnapshot(-1929800, 3112850);
  assertPnlColor(html, "div", -1929800, "rose");
  assertPnlColor(html, "div", 3112850, "emerald");
  assertPnlColor(html, "span", 1183050, "emerald");
});

test("realized profit stays green when lifetime P&L is negative", () => {
  const html = renderSnapshot(100000, -300000, "REALTIME");
  assertPnlColor(html, "div", 100000, "emerald");
  assertPnlColor(html, "div", -300000, "rose");
  assertPnlColor(html, "span", -200000, "rose");
});

test("realized loss stays red even when valuation is degraded", () => {
  const html = renderSnapshot(-1929800, 3112850, "DEGRADED");
  assertPnlColor(html, "div", -1929800, "rose");
});

test("zero realized P&L preserves the existing non-negative color", () => {
  const html = renderSnapshot(0, -300000);
  assertPnlColor(html, "div", 0, "emerald");
});
