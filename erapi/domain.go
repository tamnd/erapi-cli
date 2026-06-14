package erapi

import (
	"context"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes erapi as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/erapi-cli/erapi"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then dereferences
// erapi:// URIs by routing to the operations Register installs. The same
// Domain also builds the standalone erapi binary (see cli.NewApp), so the
// binary and a host share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the erapi driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "erapi",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "erapi",
			Short:  "Exchange rates from ExchangeRate-API.",
			Long: `erapi fetches live exchange rates from open.er-api.com.

No API key required. Rates are refreshed roughly once per day.
Output is clean JSON records that pipe into the rest of your tools.`,
			Site: "https://www.exchangerate-api.com/docs/free",
			Repo: "https://github.com/tamnd/erapi-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// rates: list all exchange rates for a base currency.
	kit.Handle(app, kit.OpMeta{
		Name:    "rates",
		Group:   "read",
		List:    true,
		Summary: "List exchange rates for a base currency",
		URIType: "currency",
	}, getRates)

	// convert: convert an amount from one currency to another.
	kit.Handle(app, kit.OpMeta{
		Name:    "convert",
		Group:   "read",
		Single:  true,
		Summary: "Convert an amount from one currency to another",
		URIType: "currency",
	}, getConvert)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type ratesInput struct {
	Base   string  `kit:"arg" help:"base currency code e.g. USD" default:"USD"`
	Limit  int     `kit:"flag,inherit"`
	Client *Client `kit:"inject"`
}

type convertInput struct {
	Base   string  `kit:"arg" help:"source currency code e.g. USD"`
	Target string  `kit:"flag" help:"target currency code" default:"EUR"`
	Amount float64 `kit:"flag" help:"amount to convert" default:"1"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func getRates(ctx context.Context, in ratesInput, emit func(*Rate) error) error {
	rates, err := in.Client.GetRates(ctx, in.Base, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, r := range rates {
		if err := emit(r); err != nil {
			return err
		}
	}
	return nil
}

func getConvert(ctx context.Context, in convertInput, emit func(*Conversion) error) error {
	conv, err := in.Client.GetConversion(ctx, in.Base, in.Target, in.Amount)
	if err != nil {
		return mapErr(err)
	}
	return emit(conv)
}

// --- Resolver: the URI-native string functions, pure and network-free ---

// Classify turns a currency code into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("unrecognized erapi reference: %q", input)
	}
	return "currency", strings.ToUpper(input), nil
}

// Locate is the inverse: the live documentation URL for a currency resource.
func (Domain) Locate(uriType, id string) (string, error) {
	if uriType != "currency" {
		return "", errs.Usage("erapi has no resource type %q", uriType)
	}
	return "https://www.exchangerate-api.com/docs/free", nil
}

// --- helpers ---

func mapErr(err error) error {
	return err
}
