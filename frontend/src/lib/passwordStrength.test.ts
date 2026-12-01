import { test } from "node:test";
import assert from "node:assert/strict";
import { passwordStrength } from "./passwordStrength";

test("password feedback distinguishes empty, short and common passwords", () => {
  assert.equal(passwordStrength("").level, 0);
  assert.equal(passwordStrength("abc12").level, 1);
  assert.equal(passwordStrength("abcdef").level, 1);
  assert.equal(passwordStrength("password1234567890").level, 1);
  assert.equal(passwordStrength("abcabcabcabcabcabc").level, 1);
});

test("password feedback encourages longer passwords without requiring character classes", () => {
  assert.equal(passwordStrength("riverstone").level, 2);
  assert.equal(passwordStrength("river stone moon").level, 3);
  assert.equal(passwordStrength("river stone lantern moon").level, 4);
});

test("eight-character minimum and common patterns", () => {
  assert.equal(passwordStrength("abcdefg").level, 1);
  assert.equal(passwordStrength("12345678").level, 1);
});
