import { describe, expect, it } from "vitest";
import { asUserSource, changes, filterRows, rows, rupees, span } from "./trace";
import type { Attempt, State, Trace } from "./types";

const attempt = (seq: number, over: Partial<Attempt> = {}): Attempt => ({
  seq, group: 0, delivery: 0, number: 1, concurrent: false, event_id: "event_c", event_type: "payment.captured",
  signature: "valid", started_us: 0, finished_us: 1000, outcome: "response", status: 200, body_sha256: "", payload: {}, ...over,
});
const state = (status: string, shipped: number, refunded = 0): State => ({
  orders: [{ id: "o", status, amount_paise: 1, currency: "INR" }],
  payments: [{ id: "p", status: "captured", captured_paise: 1, refunded_paise: refunded }],
  fulfillments: Array.from({ length: shipped }, () => ({ order_id: "o", trigger_event_id: "e" })),
});

describe("rupees", () => {
  it("keeps every paisa", () => {
    expect(rupees(125000)).toBe("₹1,250.00");
    expect(rupees(5)).toBe("₹0.05");
    expect(rupees(-101)).toBe("-₹1.01");
    expect(rupees(1234567890)).toBe("₹1,23,45,678.90");
  });
});

describe("changes", () => {
  it("lists what moved", () => {
    expect(changes(state("created", 0), state("paid", 2, 500))).toEqual(["order created → paid", "refunded ₹0.00 → ₹5.00", "fulfillments 0 → 2"]);
  });
  it("claims nothing about unreadable state", () => {
    expect(changes(state("paid", 1), null)).toEqual([]);
  });
});

describe("rows", () => {
  const trace: Trace = {
    attempts: [attempt(1), attempt(3, { outcome: "timeout", status: undefined, finished_us: 4000 })],
    snapshots: [
      { seq: 0, group: -1, label: "initial state", at_us: 0, state: state("created", 0) },
      { seq: 2, group: 0, label: "after step 1", at_us: 2000, state: state("paid", 1) },
    ],
  };
  it("orders evidence and filters it", () => {
    const all = rows(trace);
    expect(all.map((r) => r.seq)).toEqual([0, 1, 2, 3]);
    expect(filterRows(all, "deliveries", "").map((r) => r.seq)).toEqual([1, 3]);
    expect(filterRows(all, "problems", "").map((r) => r.seq)).toEqual([3]);
    expect(filterRows(all, "all", "PAID").map((r) => r.seq)).toEqual([2]);
  });
  it("places bars on one axis", () => {
    expect(span(trace, 1000, 3000)).toEqual({ left: 25, width: 50 });
    expect(span({ attempts: [], snapshots: [] }, 0, 0)).toEqual({ left: 0, width: 0 });
  });
});

it("relabels edited scenarios", () => {
  expect(asUserSource("version: 1\nsource: curated\nseed: 1")).toBe("version: 1\nsource: user\nseed: 1");
});
