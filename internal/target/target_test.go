package target

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func at(base string) *Target {
	return &Target{Name: "t", SetupURL: base + "/{namespace}/setup", WebhookURL: base + "/{namespace}/hook",
		StateURL: base + "/{namespace}/state", Secret: []byte("s")}
}

func TestRegistration(t *testing.T) {
	remote := func(base string) *Target { x := at(base); x.AllowRemote = true; return x }
	noNS := at("http://127.0.0.1:1")
	noNS.StateURL = "http://127.0.0.1:1/state"
	live := at("http://127.0.0.1:1")
	live.Secret = []byte("rzp_live_abc")
	mixed := at("http://127.0.0.1:1")
	mixed.StateURL = "http://127.0.0.1:2/{namespace}/state"
	cases := []struct {
		name  string
		t     *Target
		optIn bool
		ok    bool
	}{
		{"loopback", at("http://127.0.0.1:9"), false, true},
		{"remote without flag", at("https://staging.example.com"), true, false},
		{"remote without opt-in", remote("https://staging.example.com"), false, false},
		{"remote with both", remote("https://staging.example.com"), true, true},
		{"remote over http", remote("http://staging.example.com"), true, false},
		{"razorpay itself", remote("https://api.razorpay.com"), true, false},
		{"userinfo trick", at("http://127.0.0.1@evil.example"), false, false},
		{"namespace in host", at("http://{namespace}.localhost"), false, false},
		{"file scheme", at("file://localhost"), false, false},
		{"no namespace", noNS, false, false},
		{"live secret", live, false, false},
		{"mixed origins", mixed, false, false},
	}
	for _, c := range cases {
		if _, err := NewRegistry(c.optIn, c.t); (err == nil) != c.ok {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
	if _, err := NewRegistry(false, at("http://127.0.0.1:9"), at("http://127.0.0.1:9")); err == nil {
		t.Error("duplicate name accepted")
	}
}

func TestDialPolicy(t *testing.T) {
	for ip, want := range map[string][2]bool{ // local target, remote target
		"127.0.0.1": {true, false}, "::1": {true, false}, "::ffff:127.0.0.1": {true, false},
		"10.0.0.5": {false, false}, "192.168.1.1": {false, false}, "169.254.169.254": {false, false},
		"100.64.0.1": {false, false}, "fd00::1": {false, false}, "fe80::1": {false, false}, "0.0.0.0": {false, false},
		"8.8.8.8": {false, true}, "2606:4700::1111": {false, true},
	} {
		a := netip.MustParseAddr(ip)
		if got := [2]bool{addressAllowed(a, false), addressAllowed(a, true)}; got != want {
			t.Errorf("%s: %v", ip, got)
		}
	}
}

func TestClientBlocksRebindingAndRedirects(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	defer srv.Close()
	// A "remote" name that resolves to loopback models DNS rebinding.
	evil := &Target{AllowRemote: true}
	if resp, err := evil.Client().Get(strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)); err == nil {
		_ = resp.Body.Close()
		t.Error("remote target reached loopback")
	}
	resp, err := (&Target{}).Client().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound || hits != 1 {
		t.Errorf("redirect followed: %d after %d hits", resp.StatusCode, hits)
	}
}

func TestLoadFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "t.json")
	write := func(s string) {
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"targets":[{"name":"x","headers":{"a":"b"}}]}`)
	if _, err := LoadFile(p); err == nil {
		t.Error("unknown field accepted")
	}
	write(`{"targets":[{"name":"x"}]}`)
	if _, err := LoadFile(p); err == nil {
		t.Error("missing secret_env accepted")
	}
	t.Setenv("QK_TEST_SECRET", "abc")
	write(`{"targets":[{"name":"x","secret_env":"QK_TEST_SECRET"}]}`)
	ts, err := LoadFile(p)
	if err != nil || string(ts[0].Secret) != "abc" {
		t.Fatalf("%v %v", ts, err)
	}
}
