package ai

import (
	"hash/fnv"
	"regexp"
	"strings"

	"quirkettle/internal/catalog"
	"quirkettle/internal/scenario"
)

// Seed derives a stable scenario seed from text.
func Seed(text string) int64 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(strings.TrimSpace(text))))
	return int64(h.Sum32())
}

func re(s string) *regexp.Regexp { return regexp.MustCompile(`(?i)` + s) }

var (
	reLate       = re(`captur\w*.{0,40}\b(before|ahead of|earlier than|prior to|precedes)\b.{0,40}authori|\b(late|delayed|stale|old(er)?|out[- ]of[- ]order|reorder\w*)\b.{0,40}authori|authori\w*.{0,60}\b(late|after|delayed|out[- ]of[- ]order|last)\b`)
	reReorder    = re(`out[- ]of[- ]order|reorder|wrong order|shuffl|any order`)
	reDuplicate  = re(`duplicat|\btwice\b|\bagain\b|same (event|webhook|notification)|repeat|redeliver|replay|multiple times|more than once|double`)
	reConcurrent = re(`concurren|simultan|same (time|moment|instant)|\brac(e|es|ing)\b|parallel|at once|together`)
	reTimeout    = re(`time[sd]?[- ]?out|timeout|too (slow|long|late)|slow (response|answer|reply)|never (answers|responds|replies)|retr(y|ies|ied)|hangs?\b`)
	reLost       = re(`(response|answer|reply|ack\w*).{0,20}\b(lost|dropped|missing)|\b(lost|dropped) (response|answer|reply|ack)`)
	reDrop       = re(`connection|network|unreachable|offline|\bdown\b`)
	reStorage    = re(`database|storage|\bdb\b|\bdisk\b|write fail|cannot (save|write|store)`)
	reTamper     = re(`tamper|forg|fake|spoof|(invalid|wrong|bad) signature|modified|altered`)
	reUnsigned   = re(`unsigned|(no|without|missing)( a)? signature`)
	reFailed     = re(`payment.{0,20}(fail|declin)|(fail|declin)\w* (payment|attempt)|second payment|another payment`)
	reRefund     = re(`refund`)
	reUnknown    = re(`unknown|unsupported|unrecogni[sz]ed|new event|never seen`)
	reThree      = re(`\b(three|thrice|3)\b`)
	reTwo        = re(`\b(two|twice|2)\b`)
)

// Compose builds a scenario from keywords. It is deterministic, needs no
// network, and is labelled "offline" so it is never mistaken for a model.
func Compose(hypothesis string) (*Suggestion, error) {
	has := func(r *regexp.Regexp) bool { return r.MatchString(hypothesis) }
	var found []string
	mark := func(on bool, label string) bool {
		if on {
			found = append(found, label)
		}
		return on
	}
	late := mark(has(reLate), "late authorization")
	storage := mark(has(reStorage), "storage failure")
	lost := mark(!storage && has(reLost), "lost response")
	timeout := mark(!storage && !lost && has(reTimeout), "timeout after commit")
	drop := mark(!storage && !lost && !timeout && has(reDrop), "dropped connection")
	concurrent := mark(has(reConcurrent), "concurrent delivery")
	unsigned := mark(has(reUnsigned), "missing signature")
	tamper := mark(!unsigned && has(reTamper), "tampered body")
	failed := mark(has(reFailed), "failed payment, then another")
	refund := mark(has(reRefund), "refund")
	unknown := mark(has(reUnknown), "unsupported event")
	reorder := mark(!late && has(reReorder), "seeded reordering")
	duplicate := mark(has(reDuplicate), "duplicate delivery")

	times := 0
	if has(reThree) {
		times = 3
	} else if has(reTwo) {
		times = 2
	}

	s := &scenario.Scenario{Version: scenario.FormatVersion, Name: scenario.Slug(hypothesis), Seed: Seed(hypothesis),
		TimeoutMS: proposalTimeoutMS, Fixture: fixture}
	add := func(steps ...scenario.Step) { s.Steps = append(s.Steps, steps...) }
	copies := func(st scenario.Step, n int) []scenario.Step {
		out := make([]scenario.Step, n)
		for i := range out {
			out[i] = st
		}
		return out
	}

	auth := scenario.Step{Event: catalog.PaymentAuthorized, ID: "event_auth_01"}
	capture := scenario.Step{Event: catalog.PaymentCaptured, ID: "event_cap_01"}
	if unsigned || tamper {
		forged := scenario.Step{Event: catalog.PaymentCaptured, ID: "event_forged_01", Fault: scenario.FaultTamperedBody}
		if unsigned {
			forged.Fault = scenario.FaultMissingSignature
		}
		add(forged)
	}
	onlyForged := (unsigned || tamper) && len(found) == 1
	if failed {
		add(scenario.Step{Event: catalog.PaymentFailed, ID: "event_fail_01"})
		capture.ID, capture.PaymentID = "event_cap_02", "pay_demo_02"
		auth.PaymentID = "pay_demo_02"
	}
	switch {
	case storage:
		capture.Fault = scenario.FaultStorageUnavailable
	case lost:
		capture.Fault = scenario.FaultResponseLost
	case timeout:
		capture.Fault = scenario.FaultTimeoutAfterCommit
	case drop:
		capture.Fault = scenario.FaultConnectionDrop
	}
	if capture.Fault != "" {
		capture.Retries = max(1, times)
		capture.FaultAttempts = capture.Retries // each retry has a cause
		capture.RetryBackoffMS = 30
	}
	paidRefund := scenario.Step{Event: catalog.RefundProcessed, ID: "event_rfp_01", PaymentID: capture.PaymentID,
		RefundID: "rfnd_demo_01", RefundAmountPaise: 50000}

	switch {
	case onlyForged:
	case reorder:
		group := []scenario.Step{auth, capture, {Event: catalog.OrderPaid, ID: "event_paid_01", PaymentID: capture.PaymentID}}
		if duplicate {
			group = append(group, capture)
		}
		if refund {
			group = append(group, paidRefund)
		}
		add(scenario.Step{Shuffle: group})
	default:
		if !late {
			add(auth)
		}
		subject := !refund // with a refund, duplication is about the refund
		plain := capture
		plain.Fault, plain.FaultAttempts, plain.Retries, plain.RetryBackoffMS = "", 0, 0, 0
		switch {
		case concurrent && subject:
			if capture.Fault != "" {
				add(capture)
			}
			add(scenario.Step{Parallel: copies(plain, max(3, times))})
		case duplicate && subject && capture.Fault == "":
			add(copies(capture, max(2, times))...)
		default:
			add(capture)
		}
		if late {
			auth.DelayMS = 40
			add(auth)
		}
		if refund {
			switch {
			case concurrent:
				add(scenario.Step{Parallel: copies(paidRefund, max(3, times))})
			case duplicate:
				add(copies(paidRefund, max(2, times))...)
			default:
				add(paidRefund)
			}
		}
	}
	if failed {
		add(scenario.Step{Event: catalog.PaymentFailed, ID: "event_fail_01", DelayMS: 20})
	}
	if unknown {
		add(scenario.Step{Event: catalog.Unknown, ID: "event_unknown_01"})
	}

	addCoreChecks(s)

	note := "recognised: " + strings.Join(found, ", ")
	if len(found) == 0 {
		note = "no known failure pattern was recognised; this is the plain lifecycle"
	}
	s.Description = strings.Join(strings.Fields(hypothesis), " ")
	out, err := suggestion(s, scenario.SourceOffline)
	if err != nil {
		return nil, err
	}
	out.Provider, out.Notes = "offline composer", []string{note}
	return out, nil
}
