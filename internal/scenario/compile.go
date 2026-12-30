package scenario

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"

	"quirkettle/internal/catalog"
)

// Delivery is one fully resolved delivery.
type Delivery struct {
	Index          int           `json:"index"`
	Event          catalog.Event `json:"event"`
	DelayMS        int           `json:"delay_ms"`
	Fault          Fault         `json:"fault,omitempty"`
	FaultAttempts  int           `json:"fault_attempts,omitempty"`
	Retries        int           `json:"retries"`
	RetryBackoffMS int           `json:"retry_backoff_ms"`
	// Applies is the model's view: a correct merchant eventually applies it.
	Applies bool `json:"applies"`
}

// Group is a set of deliveries. Concurrent groups are released together.
type Group struct {
	Index      int        `json:"index"`
	Concurrent bool       `json:"concurrent"`
	Deliveries []Delivery `json:"deliveries"`
}

// Plan is the normalized, bounded, executable form of a scenario.
type Plan struct {
	FormatVersion  int         `json:"format_version"`
	CatalogVersion string      `json:"catalog_version"`
	Name           string      `json:"name"`
	Description    string      `json:"description,omitempty"`
	Source         Source      `json:"source"`
	Seed           int64       `json:"seed"`
	TimeoutMS      int         `json:"timeout_ms"`
	Fixture        Fixture     `json:"fixture"`
	Groups         []Group     `json:"groups"`
	Assertions     []Assertion `json:"assertions"`
}

var (
	nameRE    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	orderRE   = regexp.MustCompile(`^order_demo_[a-z0-9_]{1,32}$`)
	paymentRE = regexp.MustCompile(`^pay_demo_[a-z0-9_]{1,32}$`)
	refundRE  = regexp.MustCompile(`^rfnd_demo_[a-z0-9_]{1,32}$`)
	eventRE   = regexp.MustCompile(`^event_[a-z0-9_]{1,48}$`)
)

type compiler struct {
	s        *Scenario
	rng      *rand.Rand
	plan     *Plan
	events   map[string]catalog.Event
	count    int
	runtime  int
	bytes    int
	problems []string
}

func (c *compiler) bad(format string, a ...any) {
	c.problems = append(c.problems, fmt.Sprintf(format, a...))
}

// Compile validates the scenario and resolves every seeded choice. The same
// scenario and seed always produce the same plan.
func (s *Scenario) Compile() (*Plan, error) {
	c := &compiler{
		s:      s,
		rng:    rand.New(rand.NewPCG(uint64(s.Seed), 0x71756972)), //nolint:gosec // reproducibility, not secrecy
		events: map[string]catalog.Event{},
	}
	c.header()
	for i, st := range s.Steps {
		c.group(fmt.Sprintf("steps[%d]", i), st)
		if c.count > MaxDeliveries {
			c.bad("more than %d deliveries", MaxDeliveries)
			break
		}
	}
	if len(s.Steps) == 0 {
		c.bad("steps: at least one step is required")
	}
	if c.runtime > MaxRuntimeMS {
		c.bad("worst-case runtime is %d ms; limit is %d", c.runtime, MaxRuntimeMS)
	}
	if c.bytes > MaxPayloadBytes {
		c.bad("total payload is %d bytes; limit is %d", c.bytes, MaxPayloadBytes)
	}
	c.transitions()
	if len(c.problems) == 0 {
		c.assertions()
	}
	if len(c.problems) > 0 {
		return nil, &Error{Problems: c.problems}
	}
	return c.plan, nil
}

func (c *compiler) header() {
	s := c.s
	if s.Version != FormatVersion {
		c.bad("version: must be %d", FormatVersion)
	}
	if len(s.Name) > MaxNameLen || !nameRE.MatchString(s.Name) {
		c.bad("name: must be kebab-case, at most %d characters", MaxNameLen)
	}
	if len(s.Description) > MaxDescription {
		c.bad("description: at most %d characters", MaxDescription)
	}
	src := s.Source
	switch src {
	case "":
		src = SourceUser
	case SourceCurated, SourceUser, SourceAI, SourceOffline:
	default:
		c.bad("source: unknown value %q", src)
	}
	timeout := s.TimeoutMS
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	if timeout < MinTimeoutMS || timeout > MaxTimeoutMS {
		c.bad("timeout_ms: must be between %d and %d", MinTimeoutMS, MaxTimeoutMS)
	}
	f := s.Fixture
	if !orderRE.MatchString(f.OrderID) {
		c.bad("fixture.order_id: must be synthetic, like order_demo_01")
	}
	if !paymentRE.MatchString(f.PaymentID) {
		c.bad("fixture.payment_id: must be synthetic, like pay_demo_01")
	}
	if f.AmountPaise < 100 || f.AmountPaise > MaxAmountPaise {
		c.bad("fixture.amount_paise: must be between 100 and %d", MaxAmountPaise)
	}
	if f.Currency != "INR" {
		c.bad("fixture.currency: only INR is supported")
	}
	c.plan = &Plan{
		FormatVersion: FormatVersion, CatalogVersion: catalog.Version, Name: s.Name,
		Description: s.Description, Source: src, Seed: s.Seed, TimeoutMS: timeout, Fixture: f,
	}
}

func (c *compiler) group(path string, st Step) {
	if len(st.Parallel) == 0 && len(st.Shuffle) == 0 {
		g := Group{Index: len(c.plan.Groups)}
		if d, cost, ok := c.delivery(path, st); ok {
			g.Deliveries = []Delivery{d}
			c.plan.Groups = append(c.plan.Groups, g)
			c.runtime += cost
		}
		return
	}
	kind, items := "parallel", st.Parallel
	if len(st.Shuffle) > 0 {
		kind, items = "shuffle", st.Shuffle
	}
	bare := st
	bare.Parallel, bare.Shuffle = nil, nil
	if (len(st.Parallel) > 0 && len(st.Shuffle) > 0) || !bare.empty() {
		c.bad("%s: a group may contain only %s", path, kind)
		return
	}
	if len(items) < 2 {
		c.bad("%s.%s: needs at least two deliveries", path, kind)
		return
	}
	if kind == "parallel" && len(items) > MaxConcurrency {
		c.bad("%s.parallel: at most %d deliveries", path, MaxConcurrency)
		return
	}
	if len(items) > MaxDeliveries {
		c.bad("%s.%s: at most %d deliveries", path, kind, MaxDeliveries)
		return
	}
	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	if kind == "shuffle" {
		c.rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	}
	var ds []Delivery
	longest := 0
	for _, i := range order {
		p := fmt.Sprintf("%s.%s[%d]", path, kind, i)
		if len(items[i].Parallel) > 0 || len(items[i].Shuffle) > 0 {
			c.bad("%s: groups cannot be nested", p)
			continue
		}
		d, cost, ok := c.delivery(p, items[i])
		if !ok {
			continue
		}
		ds = append(ds, d)
		if kind == "shuffle" {
			longest += cost
		} else {
			longest = max(longest, cost)
		}
	}
	c.runtime += longest
	if kind == "parallel" {
		for _, d := range ds {
			if d.Fault.Unauthentic() != ds[0].Fault.Unauthentic() {
				c.bad("%s.parallel: unauthentic deliveries cannot be mixed with authentic ones", path)
				break
			}
		}
		c.plan.Groups = append(c.plan.Groups, Group{Index: len(c.plan.Groups), Concurrent: true, Deliveries: ds})
		return
	}
	for _, d := range ds {
		c.plan.Groups = append(c.plan.Groups, Group{Index: len(c.plan.Groups), Deliveries: []Delivery{d}})
	}
}

func (s Step) empty() bool {
	return s.Event == "" && s.ID == "" && s.PaymentID == "" && s.RefundID == "" &&
		s.RefundAmountPaise == 0 && s.OccurredOffsetS == nil && s.DelayMS == 0 && s.JitterMS == 0 &&
		s.Fault == "" && s.FaultAttempts == 0 && s.Retries == 0 && s.RetryBackoffMS == 0
}

func (c *compiler) delivery(path string, st Step) (Delivery, int, bool) {
	before := len(c.problems)
	index := c.count
	c.count++
	meta, ok := catalog.Lookup(st.Event)
	if !ok {
		c.bad("%s.event: %q is not in the catalog", path, st.Event)
		return Delivery{}, 0, false
	}
	ev := catalog.Event{
		ID: st.ID, Type: st.Event, OrderID: c.s.Fixture.OrderID, PaymentID: st.PaymentID,
		RefundID: st.RefundID, AmountPaise: c.s.Fixture.AmountPaise,
		RefundAmountPaise: st.RefundAmountPaise, Currency: c.s.Fixture.Currency,
		OccurredAt: catalog.BaseTime + 60 + meta.Rank,
	}
	if ev.ID == "" {
		ev.ID = fmt.Sprintf("event_auto_%08x_%d", c.rng.Uint32(), index)
	}
	if ev.PaymentID == "" {
		ev.PaymentID = c.s.Fixture.PaymentID
	}
	if st.OccurredOffsetS != nil {
		if *st.OccurredOffsetS < 0 || *st.OccurredOffsetS > 86400 {
			c.bad("%s.occurred_offset_s: must be between 0 and 86400", path)
		}
		ev.OccurredAt = catalog.BaseTime + *st.OccurredOffsetS
	}
	if !eventRE.MatchString(ev.ID) {
		c.bad("%s.id: must look like event_cap_01", path)
	}
	if !paymentRE.MatchString(ev.PaymentID) {
		c.bad("%s.payment_id: must be synthetic, like pay_demo_01", path)
	}
	if meta.Refund {
		if !refundRE.MatchString(ev.RefundID) {
			c.bad("%s.refund_id: refund events need an id like rfnd_demo_01", path)
		}
		if ev.RefundAmountPaise <= 0 || ev.RefundAmountPaise > ev.AmountPaise {
			c.bad("%s.refund_amount_paise: must be between 1 and the captured amount", path)
		}
	} else if ev.RefundID != "" || ev.RefundAmountPaise != 0 {
		c.bad("%s: refund fields are only allowed on refund events", path)
	}
	if prev, seen := c.events[ev.ID]; seen && prev != ev {
		c.bad("%s.id: %s is reused for a different event; duplicates must be identical", path, ev.ID)
	}
	c.events[ev.ID] = ev

	bounded := func(field string, v, hi int) {
		if v < 0 || v > hi {
			c.bad("%s.%s: must be between 0 and %d", path, field, hi)
		}
	}
	bounded("delay_ms", st.DelayMS, MaxDelayMS)
	bounded("jitter_ms", st.JitterMS, MaxDelayMS)
	bounded("retries", st.Retries, MaxRetries)
	bounded("retry_backoff_ms", st.RetryBackoffMS, MaxBackoffMS)
	bounded("fault_attempts", st.FaultAttempts, MaxRetries+1)
	known := st.Fault == FaultNone
	for _, f := range Faults() {
		known = known || f == st.Fault
	}
	if !known {
		c.bad("%s.fault: unknown fault %q", path, st.Fault)
	}
	if st.Fault == FaultNone && st.FaultAttempts != 0 {
		c.bad("%s.fault_attempts: requires a fault", path)
	}
	if len(c.problems) > before {
		return Delivery{}, 0, false
	}

	d := Delivery{
		Index: index, Event: ev, DelayMS: st.DelayMS, Fault: st.Fault, FaultAttempts: st.FaultAttempts,
		Retries: st.Retries, RetryBackoffMS: st.RetryBackoffMS,
	}
	if st.JitterMS > 0 {
		d.DelayMS = min(d.DelayMS+c.rng.IntN(st.JitterMS+1), MaxDelayMS)
	}
	if d.Fault != FaultNone && d.FaultAttempts == 0 {
		d.FaultAttempts = 1
	}
	if d.FaultAttempts > d.Retries+1 {
		c.bad("%s.fault_attempts: exceeds the %d attempts available", path, d.Retries+1)
		return Delivery{}, 0, false
	}
	d.Applies = meta.Effect && reachesCommit(d)

	body, err := ev.Body()
	if err != nil {
		c.bad("%s: %v", path, err)
		return Delivery{}, 0, false
	}
	c.bytes += len(body) * (d.Retries + 1)
	cost := d.DelayMS + (d.Retries+1)*c.plan.TimeoutMS + d.Retries*d.RetryBackoffMS
	return d, cost, true
}

// reachesCommit says whether at least one attempt can be applied by a correct
// merchant that refuses to acknowledge failed writes.
func reachesCommit(d Delivery) bool {
	switch d.Fault {
	case FaultNone, FaultResponseLost, FaultTimeoutAfterCommit:
		return true
	default:
		return d.Retries+1 > d.FaultAttempts
	}
}

// transitions rejects impossible lifecycles while allowing any delivery order.
func (c *compiler) transitions() {
	captured := map[string]bool{}
	for _, e := range c.events {
		if e.Type == catalog.PaymentCaptured || e.Type == catalog.OrderPaid {
			captured[e.PaymentID] = true
		}
	}
	refunds := map[string]catalog.Event{}
	totals := map[string]int64{}
	for _, g := range c.plan.Groups {
		for _, d := range g.Deliveries {
			e := d.Event
			if m, _ := catalog.Lookup(e.Type); !m.Refund {
				continue
			}
			if !captured[e.PaymentID] {
				c.bad("refund %s: payment %s is never captured in this scenario", e.RefundID, e.PaymentID)
			}
			if prev, ok := refunds[e.RefundID]; ok {
				if prev.PaymentID != e.PaymentID || prev.RefundAmountPaise != e.RefundAmountPaise {
					c.bad("refund %s: payment and amount must match across events", e.RefundID)
				}
				continue
			}
			refunds[e.RefundID] = e
			totals[e.PaymentID] += e.RefundAmountPaise
			if totals[e.PaymentID] > e.AmountPaise {
				c.bad("refunds on %s exceed the captured amount", e.PaymentID)
			}
		}
	}
}

func (c *compiler) assertions() {
	if len(c.s.Assert) == 0 {
		c.bad("assert: at least one invariant is required")
		return
	}
	if len(c.s.Assert) > MaxAssertions {
		c.bad("assert: at most %d invariants", MaxAssertions)
		return
	}
	model := Expect(c.plan)
	seen := map[string]bool{}
	for i, a := range c.s.Assert {
		path := fmt.Sprintf("assert[%d]", i)
		kind := invariantKind(a.Invariant)
		if kind == "" {
			c.bad("%s.invariant: unknown invariant %q", path, a.Invariant)
			continue
		}
		if a.Invariant == PaymentStatus {
			if a.PaymentID == "" {
				a.PaymentID = c.plan.Fixture.PaymentID
			}
		} else if a.PaymentID != "" {
			c.bad("%s.payment_id: only valid for payment_status", path)
			continue
		}
		key := string(a.Invariant) + "/" + a.PaymentID
		if seen[key] {
			c.bad("%s: duplicate assertion", path)
			continue
		}
		seen[key] = true
		if a.Invariant == RejectedNoMutation && !c.plan.has(Fault.Unauthentic) {
			c.bad("%s: rejected_without_mutation needs a tampered or unsigned delivery", path)
			continue
		}
		if a.Invariant == NoFalseAck && !c.plan.has(func(f Fault) bool { return f == FaultStorageUnavailable }) {
			c.bad("%s: no_false_acknowledgment needs a storage_unavailable delivery", path)
			continue
		}
		want, ok := model.Value(a.Invariant, a.PaymentID)
		if !ok {
			c.bad("%s: payment %s does not appear in the scenario", path, a.PaymentID)
			continue
		}
		if a.Expected != nil {
			got, err := normalize(kind, a.Expected)
			if err != nil {
				c.bad("%s.expected: %v", path, err)
				continue
			}
			if got != want {
				c.bad("%s.expected: %v contradicts the reference model, which derives %v", path, got, want)
				continue
			}
		}
		a.Expected = want
		c.plan.Assertions = append(c.plan.Assertions, a)
	}
}

func (p *Plan) has(match func(Fault) bool) bool {
	for _, d := range p.Deliveries() {
		if match(d.Fault) {
			return true
		}
	}
	return false
}

func normalize(kind string, v any) (any, error) {
	switch x := v.(type) {
	case string:
		if kind == "string" {
			return x, nil
		}
	case bool:
		if kind == "boolean" {
			return x, nil
		}
	case int:
		if kind == "integer" {
			return int64(x), nil
		}
	case int64:
		if kind == "integer" {
			return x, nil
		}
	}
	return nil, fmt.Errorf("must be %s", map[string]string{
		"string": "a string", "integer": "an integer", "boolean": "a boolean"}[kind])
}

// Deliveries flattens the plan.
func (p *Plan) Deliveries() []Delivery {
	var ds []Delivery
	for _, g := range p.Groups {
		ds = append(ds, g.Deliveries...)
	}
	return ds
}

// Hash identifies the plan content.
func (p *Plan) Hash() string {
	b, err := json.Marshal(p)
	if err != nil { // Plan holds only marshalable fields.
		panic(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Without returns an explicit scenario with the given delivery indexes removed.
// Expected values are dropped so the model derives them again. It returns nil
// when nothing would be left.
func (p *Plan) Without(drop map[int]bool) *Scenario {
	s := &Scenario{
		Version: p.FormatVersion, Name: p.Name, Description: p.Description, Source: p.Source,
		Seed: p.Seed, TimeoutMS: p.TimeoutMS, Fixture: p.Fixture,
	}
	for _, g := range p.Groups {
		var steps []Step
		for _, d := range g.Deliveries {
			if drop[d.Index] {
				continue
			}
			off := d.Event.OccurredAt - catalog.BaseTime
			steps = append(steps, Step{
				Event: d.Event.Type, ID: d.Event.ID, PaymentID: d.Event.PaymentID, RefundID: d.Event.RefundID,
				RefundAmountPaise: d.Event.RefundAmountPaise, OccurredOffsetS: &off, DelayMS: d.DelayMS,
				Fault: d.Fault, FaultAttempts: d.FaultAttempts, Retries: d.Retries, RetryBackoffMS: d.RetryBackoffMS,
			})
		}
		switch {
		case len(steps) == 0:
		case len(steps) == 1:
			s.Steps = append(s.Steps, steps[0])
		default:
			s.Steps = append(s.Steps, Step{Parallel: steps})
		}
	}
	if len(s.Steps) == 0 {
		return nil
	}
	for _, a := range p.Assertions {
		pid := a.PaymentID
		s.Assert = append(s.Assert, Assertion{Invariant: a.Invariant, PaymentID: pid})
	}
	return s
}

// Slug turns free text into a valid scenario name.
func Slug(text string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(text) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		} else {
			dash = true
		}
		if b.Len() >= 60 {
			break
		}
	}
	if b.Len() == 0 {
		return "scenario"
	}
	return b.String()
}
