package catalog

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func sample(t EventType) Event {
	e := Event{ID: "event_1", Type: t, OrderID: "order_demo_1", PaymentID: "pay_demo_1",
		AmountPaise: 125000, Currency: "INR", OccurredAt: BaseTime}
	if m, _ := Lookup(t); m.Refund {
		e.RefundID, e.RefundAmountPaise = "rfnd_demo_1", 50000
	}
	return e
}

func TestBodiesAreStableAndWellFormed(t *testing.T) {
	for _, m := range All() {
		a, err := sample(m.Type).Body()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := sample(m.Type).Body()
		if !bytes.Equal(a, b) {
			t.Errorf("%s: body is not byte-stable", m.Type)
		}
		var env struct {
			Entity, Event string
			Contains      []string
			Payload       map[string]struct{ Entity map[string]any }
		}
		if err := json.Unmarshal(a, &env); err != nil {
			t.Fatal(err)
		}
		if env.Entity != "event" || env.Event != string(m.Type) || len(env.Contains) != len(env.Payload) {
			t.Errorf("%s: bad envelope %s", m.Type, a)
		}
		for _, c := range env.Contains {
			if env.Payload[c].Entity["id"] == nil {
				t.Errorf("%s: contains %q without an entity", m.Type, c)
			}
		}
	}
	if _, err := sample("payment.invented").Body(); err == nil {
		t.Error("off-catalog event rendered")
	}
}

// Independent vector, computed with:
// printf '%s' '{"event":"payment.captured"}' | openssl dgst -sha256 -hmac test_secret
const opensslVector = "7b4759e8bd54e78e807cd4f81e67b5a830c452a0d5ddee7c5cc53c1e25bcdaaa"

func TestSignatureMatchesOpenSSL(t *testing.T) {
	if got := Sign([]byte(`{"event":"payment.captured"}`), []byte("test_secret")); got != opensslVector {
		t.Fatalf("got %s", got)
	}
}

func TestVerifyUsesRawBytes(t *testing.T) {
	secret, body := []byte("s"), []byte(`{"a":1,"b":2}`)
	sig := Sign(body, secret)
	if !Verify(body, sig, secret) {
		t.Fatal("valid signature refused")
	}
	for name, ok := range map[string]bool{
		"equivalent JSON, different bytes": Verify([]byte(`{"a": 1, "b": 2}`), sig, secret),
		"wrong secret":                     Verify(body, sig, []byte("x")),
		"empty signature":                  Verify(body, "", secret),
		"not hex":                          Verify(body, strings.Repeat("z", 64), secret),
		"truncated":                        Verify(body, sig[:32], secret),
		"empty secret":                     Verify(body, Sign(body, nil), nil),
	} {
		if ok {
			t.Errorf("%s: accepted", name)
		}
	}
}
