package shipink

import (
	"encoding/json"
	"time"
)

// Time is a timestamp from the API. It reads leniently: an empty or unreadable
// value, and the API's "no date" (year 1), become the zero Time instead of
// failing the whole response. Check it with IsZero.
type Time struct{ time.Time }

// UnmarshalJSON implements json.Unmarshaler.
func (t *Time) UnmarshalJSON(b []byte) error {
	t.Time = time.Time{}
	var s string
	if json.Unmarshal(b, &s) != nil || s == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || parsed.Year() <= 1 {
		return nil
	}
	t.Time = parsed
	return nil
}

// MarshalJSON implements json.Marshaler.
func (t Time) MarshalJSON() ([]byte, error) {
	if t.IsZero() {
		return []byte("null"), nil
	}
	return t.Time.MarshalJSON()
}

// Ptr returns a pointer to v. Use it for optional request fields where the
// zero value has a meaning of its own, e.g. Price: shipink.Ptr(0.0).
func Ptr[T any](v T) *T { return &v }

// Values of ShipmentPayment.Type and RateRequest.PaymentType.
const (
	PaymentSender    = "Sender"    // shipping is paid by the sender (default)
	PaymentRecipient = "Recipient" // shipping is paid by the recipient
	PaymentCODCash   = "CODCash"   // cash on delivery, collected in cash
	PaymentCODCredit = "CODCredit" // cash on delivery, collected by card
)

// Values of a shipment's Direction.
const (
	DirectionOutgoing = "outgoing" // standard delivery
	DirectionIncoming = "incoming" // return shipment
)

// Delivery terms for international shipments.
const (
	IncotermDDP = "DDP" // the sender pays duties and taxes
	IncotermDAP = "DAP" // the recipient pays duties and taxes
)

// Values of a rate's or carrier account's Provider.
const (
	ProviderShipink = "shipink" // Shipink's agreement: charged to your balance or card
	ProviderUser    = "user"    // your own contract with the carrier
)

// Tracking status codes.
const (
	StatusPending     = "pending"     // created, not yet handed to the carrier
	StatusInTransit   = "in-transit"  // handed to the carrier
	StatusInDelivery  = "in-delivery" // out for delivery
	StatusDelayed     = "delayed"     // an attempt failed or it waits at a branch; delivery continues
	StatusDelivered   = "delivered"
	StatusUndelivered = "undelivered" // lost or cannot be delivered to either party (final)
	StatusReturned    = "returned"
	StatusCanceled    = "canceled"
	StatusUnknown     = "unknown" // carrier status not yet mapped
)

// Order payment methods.
const (
	MethodCreditCard     = "credit-card"
	MethodBankTransfer   = "bank-transfer"
	MethodCashOnDelivery = "cash-on-delivery"
)

// Address is a postal address. Street, City, State, Zip and CountryCode are
// required wherever an address is sent.
type Address struct {
	Street      string `json:"street,omitempty"`
	City        string `json:"city,omitempty"` // district, e.g. Maltepe
	CityCode    string `json:"city_code,omitempty"`
	State       string `json:"state,omitempty"` // province, e.g. İstanbul
	StateCode   string `json:"state_code,omitempty"`
	Zip         string `json:"zip,omitempty"`
	Country     string `json:"country,omitempty"`
	CountryCode string `json:"country_code,omitempty"` // ISO 3166-1 alpha-2, e.g. TR
	TaxID       string `json:"tax_id,omitempty"`
	ExternalID  string `json:"external_id,omitempty"`
	Status      string `json:"status,omitempty"` // address validation status
}

type Email struct {
	Main string `json:"main,omitempty"`
	Work string `json:"work,omitempty"`
}

type Phone struct {
	Main string `json:"main,omitempty"` // with country code, e.g. 905321234567
	Work string `json:"work,omitempty"`
	Cell string `json:"cell,omitempty"`
	Code string `json:"code,omitempty"`
}

type Dimensions struct {
	Length float64 `json:"length,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Height float64 `json:"height,omitempty"`
}

// Package is one parcel. Weight and WeightUnit are required; send the
// dimensions too, because volumetric weight usually decides the price.
type Package struct {
	Weight        float64 `json:"weight"`
	WeightUnit    string  `json:"weight_unit"` // kg or lb
	Length        float64 `json:"length,omitempty"`
	Width         float64 `json:"width,omitempty"`
	Height        float64 `json:"height,omitempty"`
	DimensionUnit string  `json:"dimension_unit,omitempty"` // cm or in
}

// NewPackage returns a package in kilograms and centimetres.
func NewPackage(weightKg, lengthCm, widthCm, heightCm float64) Package {
	return Package{Weight: weightKg, WeightUnit: "kg", Length: lengthCm, Width: widthCm, Height: heightCm, DimensionUnit: "cm"}
}

// PaymentTypeSupport tells which payment types a carrier service supports.
type PaymentTypeSupport struct {
	Sender    bool `json:"sender"`
	Recipient bool `json:"recipient"`
	CODCash   bool `json:"cod_cash"`
	CODCredit bool `json:"cod_credit"`
}

// ListOptions selects a page. Zero values mean page 1 and 10 items; Limit is at most 100.
type ListOptions struct {
	Page  int
	Limit int
}

// Page is one page of a list.
type Page[T any] struct {
	Items []T
	Total int // items across all pages; 0 when the API does not report it
	Page  int
	Limit int

	hasTotal bool
}

// HasMore reports whether another page follows.
func (p *Page[T]) HasMore() bool {
	if len(p.Items) == 0 {
		return false
	}
	if p.hasTotal {
		return p.Page*p.Limit < p.Total
	}
	return len(p.Items) >= p.Limit
}
