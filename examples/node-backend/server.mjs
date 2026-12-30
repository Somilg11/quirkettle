// A minimal webhook handler with the three test routes Quirkettle needs.
// No dependencies: MY_TEST_WEBHOOK_SECRET=any-test-value node server.mjs
import { createHmac, timingSafeEqual } from "node:crypto";
import { createServer } from "node:http";

const secret = process.env.MY_TEST_WEBHOOK_SECRET;
if (!secret) throw new Error("set MY_TEST_WEBHOOK_SECRET");
const runs = new Map(); // namespace -> its own orders, payments and events

function signed(raw, signature = "") {
  const want = createHmac("sha256", secret).update(raw).digest();
  const got = Buffer.from(signature, "hex");
  return got.length === want.length && timingSafeEqual(got, want);
}

const rank = { created: 0, failed: 1, authorized: 2, captured: 3 };

// Node runs this without interruption. With a database, use one transaction
// and a unique constraint on the event ID.
function apply(run, id, { event, payload }) {
  if (run.seen.has(id)) return;
  run.seen.add(id);
  const p = payload.payment?.entity;
  const pay = p && (run.payments[p.id] ??= { id: p.id, order_id: p.order_id, status: "created", captured_paise: 0, refunded_paise: 0 });
  const move = (status) => { if (rank[status] > rank[pay.status]) pay.status = status; };
  if (event === "payment.failed") move("failed");
  if (event === "payment.authorized") move("authorized");
  if (event === "payment.captured" || event === "order.paid") {
    move("captured");
    pay.captured_paise = p.amount;
    run.order.status = "paid";
    if (!run.fulfillments.length) run.fulfillments.push({ order_id: run.order.id, trigger_event_id: id });
  } else if (pay && run.order.status === "created") run.order.status = "attempted";
  if (event === "refund.processed" || event === "refund.created") {
    const r = payload.refund.entity;
    if (r.status === "processed" && !run.refunds.has(r.id)) {
      run.refunds.add(r.id);
      pay.refunded_paise += r.amount;
    }
  }
}

createServer(async (req, res) => {
  const reply = (code, body) => res.writeHead(code, { "Content-Type": "application/json" }).end(JSON.stringify(body));
  const [, ns, route] = req.url.match(/^\/test\/([\w-]+)\/(setup|state|webhooks\/razorpay)$/) ?? [];
  const chunks = [];
  for await (const c of req) chunks.push(c);
  const raw = Buffer.concat(chunks);

  if (route === "setup" && req.method === "POST") {
    const o = JSON.parse(raw);
    runs.set(ns, { order: { id: o.order_id, status: "created", amount_paise: o.amount_paise, currency: o.currency },
      payments: {}, fulfillments: [], seen: new Set(), refunds: new Set() });
    return reply(201, {});
  }
  const run = runs.get(ns);
  if (!run) return reply(404, { error: "unknown namespace" });
  if (route === "state" && req.method === "GET")
    return reply(200, { namespace: ns, orders: [run.order], payments: Object.values(run.payments), fulfillments: run.fulfillments });
  if (route === "webhooks/razorpay" && req.method === "POST") {
    if (!signed(raw, req.headers["x-razorpay-signature"])) return reply(400, { error: "bad signature" });
    apply(run, req.headers["x-razorpay-event-id"], JSON.parse(raw));
    return reply(200, {});
  }
  reply(404, { error: "no such route" });
}).listen(4000, "127.0.0.1", () => console.log("listening on http://127.0.0.1:4000"));
