package erapi

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring (mint, body, resolve), which need no network. The client's
// HTTP behaviour is covered in erapi_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "erapi" {
		t.Errorf("Scheme = %q, want erapi", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "erapi" {
		t.Errorf("Identity.Binary = %q, want erapi", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"USD", "currency", "USD"},
		{"eur", "currency", "EUR"},
		{"jpy", "currency", "JPY"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("Classify(\"\") should return error")
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("currency", "USD")
	if err != nil {
		t.Fatalf("Locate: %v", err)
	}
	want := "https://www.exchangerate-api.com/docs/free"
	if got != want {
		t.Errorf("Locate = %q, want %q", got, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("page", "USD")
	if err == nil {
		t.Error("Locate(page, ...) should return error")
	}
}

// TestHostWiring mounts the driver in a kit Host and checks the round trip.
func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	// Conversion is emitted by the Single convert op, so it is mintable.
	conv := &Conversion{
		Base:      "USD",
		Target:    "EUR",
		Amount:    1,
		Result:    0.864531,
		Rate:      0.864531,
		UpdatedAt: "Sun, 14 Jun 2026 00:02:31 +0000",
	}
	u, err := h.Mint(conv)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	if want := "erapi://currency/USD"; u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	got, err := h.ResolveOn("erapi", "USD")
	if err != nil || got.String() != "erapi://currency/USD" {
		t.Errorf("ResolveOn = (%q, %v), want erapi://currency/USD", got.String(), err)
	}
}
