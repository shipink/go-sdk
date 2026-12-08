package shipink

import "encoding/json"

// ─── Orders ─────────────────────────────────────────────────────────────────

type SalesChannel struct {
	ID                         string `json:"id,omitempty"`         // e.g. shopify
	AccountID                  string `json:"account_id,omitempty"` // your sales channel account
	OrderID                    string `json:"order_id,omitempty"`
	OrderNumber                string `json:"order_number,omitempty"`
	DeliveryOption             string `json:"delivery_option,omitempty"`
	Name                       string `json:"name,omitempty"`
	URL                        string `json:"url,omitempty"`
	Logo                       string `json:"logo,omitempty"`
	MarkAsPaid                 bool   `json:"mark_as_paid,omitempty"`
	BrandColor                 string `json:"brand_color,omitempty"`
	UpdatedAt                  Time   `json:"updated_at,omitzero"`
	UseCarrierTrackingPage     bool   `json:"use_carrier_tracking_page,omitempty"`
	UseCarrierShipmentID       bool   `json:"use_carrier_shipment_id,omitempty"`
	UseCarrierShipmentIDLocked bool   `json:"use_carrier_shipment_id_locked,omitempty"`
	IsMarketplace              bool   `json:"is_marketplace,omitempty"`
}

type Customer struct {
	ID        string   `json:"id,omitempty"`
	Name      string   `json:"name,omitempty"`
	Company   string   `json:"company,omitempty"`
	TaxID     string   `json:"tax_id,omitempty"`
	TaxOffice string   `json:"tax_office,omitempty"`
	Email     *Email   `json:"email,omitempty"`
	Phone     *Phone   `json:"phone,omitempty"`
	Address   *Address `json:"address,omitempty"`
}

type OrderItem struct {
	ID                           string      `json:"id,omitempty"`
	SalesChannelItemID           string      `json:"sales_channel_item_id,omitempty"`
	SalesChannelProductID        string      `json:"sales_channel_product_id,omitempty"`
	SalesChannelProductVariantID string      `json:"sales_channel_product_variant_id,omitempty"`
	ExternalID                   string      `json:"external_id,omitempty"`
	Name                         string      `json:"name"`
	Quantity                     int         `json:"quantity"`
	Category                     string      `json:"category,omitempty"`
	Price                        float64     `json:"price"` // unit price
	Total                        float64     `json:"total,omitempty"`
	HSCode                       string      `json:"hs_code,omitempty"` // customs tariff number
	Origin                       string      `json:"origin,omitempty"`  // country of origin code
	SKU                          string      `json:"sku,omitempty"`
	Image                        string      `json:"image,omitempty"`
	Weight                       float64     `json:"weight,omitempty"`
	Dimensions                   *Dimensions `json:"dimensions,omitempty"`
	Status                       string      `json:"status,omitempty"`
	Discount                     float64     `json:"discount,omitempty"`
	Tax                          float64     `json:"tax,omitempty"`
	TaxRate                      float64     `json:"tax_rate,omitempty"`
}

type OrderPayment struct {
	Method string `json:"method,omitempty"` // MethodCreditCard, MethodBankTransfer, MethodCashOnDelivery
	Status string `json:"status,omitempty"` // pending, completed, unknown
	Type   string `json:"type,omitempty"`   // cash on delivery only: cash or credit-card
}

type OrderBilling struct {
	ID              string   `json:"id,omitempty"`
	Name            string   `json:"name,omitempty"`
	Surname         string   `json:"surname,omitempty"`
	Company         string   `json:"company,omitempty"`
	Email           string   `json:"email,omitempty"`
	Phone           string   `json:"phone,omitempty"`
	TaxID           string   `json:"tax_id,omitempty"`
	SubTotal        float64  `json:"sub_total,omitempty"`
	Shipping        float64  `json:"shipping,omitempty"`          // shipping fee, excluding VAT
	ShippingTaxRate *int     `json:"shipping_tax_rate,omitempty"` // VAT % for Shipping; 20 when nil, so use Ptr(0) for 0%
	Tax             float64  `json:"tax,omitempty"`
	Discount        float64  `json:"discount,omitempty"`
	Total           float64  `json:"total,omitempty"`
	Currency        string   `json:"currency,omitempty"`
	ExternalID      string   `json:"external_id,omitempty"`
	Address         *Address `json:"address,omitempty"`
	InvoiceStatus   string   `json:"invoice_status,omitempty"`
}

// OrderCreateRequest is the body of POST /orders. Customer, Items, Currency
// and Price are required.
type OrderCreateRequest struct {
	SalesChannel *SalesChannel `json:"sales_channel,omitempty"`
	Customer     Customer      `json:"customer"`
	Items        []OrderItem   `json:"items"`
	Note         string        `json:"note,omitempty"`
	Language     string        `json:"language,omitempty"`
	Currency     string        `json:"currency"` // e.g. TRY
	Price        float64       `json:"price"`
	Payment      *OrderPayment `json:"payment,omitempty"`
	Billing      *OrderBilling `json:"billing,omitempty"`
	PlacedAt     Time          `json:"placed_at,omitzero"`
}

// OrderUpdateRequest is the body of PUT /orders/{id}. Fields left nil or
// empty are not sent.
type OrderUpdateRequest struct {
	Customer *Customer   `json:"customer,omitempty"`
	Items    []OrderItem `json:"items,omitempty"`
	Note     string      `json:"note,omitempty"`
	Currency string      `json:"currency,omitempty"`
	Price    *float64    `json:"price,omitempty"`
}

type Order struct {
	ID           string        `json:"id"`
	UserID       string        `json:"user_id"`
	Status       string        `json:"status"`
	SalesChannel *SalesChannel `json:"sales_channel"`
	Customer     Customer      `json:"customer"`
	Items        []OrderItem   `json:"items"`
	Note         string        `json:"note"`
	Language     string        `json:"language"`
	Currency     string        `json:"currency"`
	Price        float64       `json:"price"`
	Payment      *OrderPayment `json:"payment"`
	Billing      *OrderBilling `json:"billing"`
	PlacedAt     Time          `json:"placed_at"`

	// Shipments and Activities are kept as raw JSON: the docs leave their shape open.
	Shipments  []json.RawMessage `json:"shipments"`
	Activities []json.RawMessage `json:"activities"`

	CreatedAt Time `json:"created_at"`
	UpdatedAt Time `json:"updated_at"`
	DeletedAt Time `json:"deleted_at"`
}

// ─── Shipments ──────────────────────────────────────────────────────────────

type SalesInvoice struct {
	ID   string `json:"id,omitempty"`
	No   string `json:"no,omitempty"`
	Date Time   `json:"date,omitzero"`
	URL  string `json:"url,omitempty"`
}

// ShipmentCarrier holds the carrier-side identifiers and settings of a shipment.
type ShipmentCarrier struct {
	ShipmentID       string                   `json:"shipment_id"` // the carrier's own number
	TrackingURL      string                   `json:"tracking_url"`
	InvoiceID        string                   `json:"invoice_id"`
	WaybillID        string                   `json:"waybill_id"`
	CarrierID        string                   `json:"carrier_id"`
	CarrierServiceID string                   `json:"carrier_service_id"`
	CarrierAccountID string                   `json:"carrier_account_id"`
	ShipmentType     string                   `json:"shipment_type"`
	Language         string                   `json:"language"`
	Settings         *ShipmentCarrierSettings `json:"settings"`
}

type ShipmentCarrierSettings struct {
	SystemAccount bool                `json:"system_account"`
	Denominator   float64             `json:"denominator"`
	IsMarketplace bool                `json:"is_marketplace"`
	LabelIDRange  string              `json:"label_id_range"`
	LabelSupport  bool                `json:"label_support"`
	ReturnSupport bool                `json:"return_support"`
	PaymentType   *PaymentTypeSupport `json:"payment_type"`
}

// ShipmentParty is the sender or the recipient of a shipment.
type ShipmentParty struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	TaxID         string   `json:"tax_id"`
	TaxOffice     string   `json:"tax_office"`
	Company       string   `json:"company"`
	Email         *Email   `json:"email"`
	Phone         *Phone   `json:"phone"`
	Address       *Address `json:"address"`
	ReturnAddress *Address `json:"return_address"`
}

type ShipmentItem struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Category   string      `json:"category"`
	Quantity   int         `json:"quantity"`
	UnitPrice  float64     `json:"unit_price"`
	Origin     string      `json:"origin"`
	HSCode     string      `json:"hs_code"`
	SKU        string      `json:"sku"`
	Weight     float64     `json:"weight"`
	Dimensions *Dimensions `json:"dimensions"`
}

type ShipmentTracking struct {
	ID                  string `json:"id"` // pass to Trackings.Get
	URL                 string `json:"url"`
	EstimatedDeliveryAt Time   `json:"estimated_delivery_at"`
	UpdatedAt           Time   `json:"updated_at"`
	Status              string `json:"status"` // Status* constants
}

type ShipmentRate struct {
	EstimatedPrice  float64 `json:"estimated_price"` // excluding VAT
	EstimatedWeight float64 `json:"estimated_weight"`
	EstimatedAt     Time    `json:"estimated_at"`
	ActualPrice     float64 `json:"actual_price"` // what the carrier reported, excluding VAT
	ActualWeight    float64 `json:"actual_weight"`
	HeavyLoadFee    float64 `json:"heavy_load_fee"` // surcharge, excluding VAT; Shipink agreements only
}

type ShipmentExtras struct {
	SignatureConfirmation string `json:"signature_confirmation,omitempty"`
	JustDocument          bool   `json:"just_document,omitempty"`
	AddressValidation     bool   `json:"address_validation,omitempty"`
	NightDelivery         bool   `json:"night_delivery,omitempty"`
	SaturdayDelivery      bool   `json:"saturday_delivery,omitempty"`
	HasAlcohol            bool   `json:"has_alcohol,omitempty"`
	CarbonNeutral         bool   `json:"carbon_neutral,omitempty"`
}

type ShipmentLabel struct {
	ID      string `json:"id"`
	Process string `json:"process"` // "ready" once it can be downloaded
	ReadyAt Time   `json:"ready_at"`
	PDF     string `json:"pdf"` // returns 404 until the label is ready
	PNG     string `json:"png"`
	ZPL     string `json:"zpl"`
}

// Ready reports whether the label can be downloaded.
func (l ShipmentLabel) Ready() bool { return l.Process == "ready" }

type DocumentLink struct {
	URL string `json:"url"`
}

type ShipmentDocument struct {
	Labels             []ShipmentLabel `json:"labels"`
	CustomsDeclaration *DocumentLink   `json:"customs_declaration"`
	SalesInvoice       *SalesInvoice   `json:"sales_invoice"`
	Proforma           json.RawMessage `json:"proforma"`
	EtgbForm           *DocumentLink   `json:"etgb_form"` // exports from Turkey only
}

// ShipmentCustoms holds the customs data of a shipment. Raw keeps the whole
// object, including the fields the docs do not describe.
type ShipmentCustoms struct {
	Incoterm string          `json:"incoterm"` // IncotermDDP or IncotermDAP
	Raw      json.RawMessage `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (c *ShipmentCustoms) UnmarshalJSON(b []byte) error {
	var known struct {
		Incoterm string `json:"incoterm"`
	}
	if err := json.Unmarshal(b, &known); err != nil {
		return err
	}
	c.Incoterm = known.Incoterm
	c.Raw = append(c.Raw[:0], b...)
	return nil
}

// ShipmentPayment says who pays, or what is collected on delivery. Set it on
// a shipment to make it cash on delivery.
type ShipmentPayment struct {
	Currency string  `json:"currency,omitempty"` // defaults to the order currency
	Amount   float64 `json:"amount,omitempty"`   // amount to collect from the recipient
	Type     string  `json:"type,omitempty"`     // Payment* constants
}

// ShipmentCreateRequest is the body of POST /shipments. OrderID,
// CarrierServiceID, CarrierAccountID, WarehouseID and Packages are required.
type ShipmentCreateRequest struct {
	OrderID          string           `json:"order_id"`
	CarrierServiceID string           `json:"carrier_service_id"` // carrier_service.id of the chosen rate
	CarrierAccountID string           `json:"carrier_account_id"` // carrier_account_id of the chosen rate
	WarehouseID      string           `json:"warehouse_id"`
	Direction        string           `json:"direction,omitempty"` // outgoing when empty
	CardID           string           `json:"card_id,omitempty"`   // required on Shipink agreements
	Packages         []Package        `json:"packages"`
	Payment          *ShipmentPayment `json:"payment,omitempty"`  // set for cash on delivery
	Incoterm         string           `json:"incoterm,omitempty"` // international shipments only
	SalesInvoice     *SalesInvoice    `json:"sales_invoice,omitempty"`
	CreateInvoice    bool             `json:"create_invoice,omitempty"`
	Extras           *ShipmentExtras  `json:"extras,omitempty"`

	// LabelLanguage is the language of the label, "tr" or "en". It is sent as
	// the X-Language header, not in the body.
	LabelLanguage string `json:"-"`
}

type Shipment struct {
	ID            string            `json:"id"`
	UserID        string            `json:"user_id"`
	OrderID       string            `json:"order_id"`
	Carrier       *ShipmentCarrier  `json:"carrier"`
	Content       string            `json:"content"`
	Language      string            `json:"language"`
	Note          string            `json:"note"`
	Packages      []Package         `json:"packages"`
	Sender        *ShipmentParty    `json:"sender"`
	Recipient     *ShipmentParty    `json:"recipient"`
	Items         []ShipmentItem    `json:"items"`
	Payment       *ShipmentPayment  `json:"payment"`
	Customs       *ShipmentCustoms  `json:"customs"`
	Extras        *ShipmentExtras   `json:"extras"`
	Document      *ShipmentDocument `json:"document"`
	Tracking      *ShipmentTracking `json:"tracking"`
	Rate          *ShipmentRate     `json:"rate"`
	Direction     string            `json:"direction"`
	Source        string            `json:"source"`
	Async         bool              `json:"async"`
	CreateInvoice bool              `json:"create_invoice"`
	ShippedAt     Time              `json:"shipped_at"`
	DeliveredAt   Time              `json:"delivered_at"`
	CreatedAt     Time              `json:"created_at"`
	UpdatedAt     Time              `json:"updated_at"`
	DeletedAt     Time              `json:"deleted_at"`
}

// ─── Rates ──────────────────────────────────────────────────────────────────

type RateRecipient struct {
	City        string `json:"city,omitempty"`
	CountryCode string `json:"country_code"`
	State       string `json:"state,omitempty"`
	StateCode   string `json:"state_code,omitempty"`
	Zip         string `json:"zip,omitempty"`
}

// RateRequest is the body of POST /rates. WarehouseID, Recipient and Packages
// are required.
type RateRequest struct {
	// PaymentType lists only the services that support these payment types.
	// Use PaymentCODCash / PaymentCODCredit to find cash-on-delivery services.
	PaymentType []string  `json:"payment_type,omitempty"`
	Packages    []Package `json:"packages"`
	// Recipient is a list in the API; put one recipient in it.
	Recipient   []RateRecipient `json:"recipient"`
	WarehouseID string          `json:"warehouse_id"`
	IsReturn    bool            `json:"is_return,omitempty"`
	Incoterm    string          `json:"incoterm,omitempty"` // international shipments only
	// SalesChannelAccountID is for marketplace orders (e.g. Trendyol).
	SalesChannelAccountID string `json:"sales_channel_account_id,omitempty"`
}

type Rate struct {
	ID                 string             `json:"id"`
	CarrierID          string             `json:"carrier_id"`
	CarrierAccountID   string             `json:"carrier_account_id"` // pass to ShipmentCreateRequest
	CarrierService     RateCarrierService `json:"carrier_service"`
	Cheapest           bool               `json:"cheapest"`
	Fastest            bool               `json:"fastest"`
	CustomerPreference bool               `json:"customer_preference"` // the option the buyer chose at checkout
	CarrierDegraded    bool               `json:"carrier_degraded"`    // label creation at this carrier is failing
}

// HasPrice is false when the price is 0, which means "no price for this
// route", not free.
func (r Rate) HasPrice() bool { return r.CarrierService.Price > 0 }

// RequiresCard is true for a Shipink agreement, which needs a CardID on the shipment.
func (r Rate) RequiresCard() bool { return r.CarrierService.Provider == ProviderShipink }

type RateCarrierService struct {
	ID            string  `json:"id"` // pass to ShipmentCreateRequest.CarrierServiceID
	Name          string  `json:"name"`
	Price         float64 `json:"price"` // excluding VAT; 0 means no price for this route
	Currency      string  `json:"currency"`
	DeliveryTime  int     `json:"delivery_time"` // hours
	Provider      string  `json:"provider"`      // ProviderShipink or ProviderUser
	IsMarketplace bool    `json:"is_marketplace"`
	PriceTRY      float64 `json:"price_try"`  // Price in TRY, for USD/EUR-priced Shipink agreements
	Charge        float64 `json:"charge"`     // debited from your Shipink balance; Shipink agreements only
	ChargeTRY     float64 `json:"charge_try"` // Charge in TRY, for USD/EUR-priced Shipink agreements
}

// ─── Trackings ──────────────────────────────────────────────────────────────

type Tracking struct {
	ID                  string           `json:"id"`
	ShipmentID          string           `json:"shipment_id"`
	OrderID             string           `json:"order_id"`
	Direction           string           `json:"direction"`
	Carrier             *TrackingCarrier `json:"carrier"`
	Status              TrackingStatus   `json:"status"`  // current status
	History             []TrackingStatus `json:"history"` // every status so far
	DeliveryPlannedDate string           `json:"delivery_planned_date"`
	CreatedAt           Time             `json:"created_at"`
	UpdatedAt           Time             `json:"updated_at"`
}

type TrackingCarrier struct {
	ShipmentID  string `json:"shipment_id"`
	TrackingURL string `json:"tracking_url"`
}

type TrackingStatus struct {
	Code     string         `json:"code"` // Status* constants
	Detail   string         `json:"detail"`
	Message  string         `json:"message"`
	Location string         `json:"location"`
	Date     Time           `json:"date"`
	Carrier  *CarrierStatus `json:"carrier"` // raw status reported by the carrier
}

type CarrierStatus struct {
	Code    string `json:"code"`
	Detail  string `json:"detail"`
	Message string `json:"message"`
}

// ─── Address book ───────────────────────────────────────────────────────────

type AddressBilling struct {
	Name       string   `json:"name,omitempty"`
	Surname    string   `json:"surname,omitempty"`
	Phone      string   `json:"phone,omitempty"`
	Email      string   `json:"email,omitempty"`
	TaxID      string   `json:"tax_id,omitempty"`
	Company    string   `json:"company,omitempty"`
	ExternalID string   `json:"external_id,omitempty"`
	Address    *Address `json:"address,omitempty"`
}

type AddressBookEntry struct {
	ID                     string          `json:"id"`
	UserID                 string          `json:"user_id"`
	Name                   string          `json:"name"`
	Company                string          `json:"company"`
	TaxID                  string          `json:"tax_id"`
	SalesChannelCustomerID string          `json:"sales_channel_customer_id"`
	Phone                  *Phone          `json:"phone"`
	Email                  *Email          `json:"email"`
	Address                *Address        `json:"address"`
	Billing                *AddressBilling `json:"billing"`
}

// AddressBookRequest is the body of POST /addresses and PUT /addresses/{id}.
// Creating needs Name and an Address with street, city, state and country
// code. On update, fields left empty are not changed.
type AddressBookRequest struct {
	Name                   string          `json:"name,omitempty"`
	Company                string          `json:"company,omitempty"`
	TaxID                  string          `json:"tax_id,omitempty"`
	SalesChannelCustomerID string          `json:"sales_channel_customer_id,omitempty"`
	Phone                  *Phone          `json:"phone,omitempty"`
	Email                  *Email          `json:"email,omitempty"`
	Address                *Address        `json:"address,omitempty"`
	Billing                *AddressBilling `json:"billing,omitempty"`
}

// AddressListOptions selects a page of the address book and filters it.
type AddressListOptions struct {
	ListOptions
	Name  string
	Phone string // main phone number
	Email string // main e-mail address
}

// ─── Warehouses ─────────────────────────────────────────────────────────────

type Company struct {
	Name      string `json:"name,omitempty"`
	TaxID     string `json:"tax_id,omitempty"`
	TaxOffice string `json:"tax_office,omitempty"`
}

// WarehouseRequest is the body of POST /warehouses (name, person name, phone
// and address required) and PUT /warehouses/{id} (empty fields are not sent).
type WarehouseRequest struct {
	Name       string   `json:"name,omitempty"`
	PersonName string   `json:"person_name,omitempty"`
	Company    *Company `json:"company,omitempty"`
	Phone      *Phone   `json:"phone,omitempty"`
	Email      *Email   `json:"email,omitempty"`
	Address    *Address `json:"address,omitempty"`
}

// Warehouse is a sender address.
type Warehouse struct {
	ID         string   `json:"id"`
	UserID     string   `json:"user_id"`
	Name       string   `json:"name"`
	PersonName string   `json:"person_name"`
	Company    *Company `json:"company"`
	Phone      *Phone   `json:"phone"`
	Email      *Email   `json:"email"`
	Address    *Address `json:"address"`
	Default    bool     `json:"default"`
	CreatedAt  Time     `json:"created_at"`
	UpdatedAt  Time     `json:"updated_at"`
	DeletedAt  Time     `json:"deleted_at"`
}

// ─── Carriers ───────────────────────────────────────────────────────────────

type Carrier struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	LogoURL           string   `json:"logo_url"`
	Phone             string   `json:"phone"`
	AvailableServices []string `json:"available_services"`
}

type CarrierService struct {
	ID                    string                    `json:"id"`
	CarrierID             string                    `json:"carrier_id"`
	Name                  string                    `json:"name"`
	DeliveryTime          int                       `json:"delivery_time"` // hours
	Description           string                    `json:"description"`
	RateEndpointAvailable bool                      `json:"rate_endpoint_available"`
	Conditions            *CarrierServiceConditions `json:"conditions"`
}

type CarrierServiceConditions struct {
	Desi     *DesiRange        `json:"desi"`
	Location []json.RawMessage `json:"location"` // supported locations, as raw JSON
}

type DesiRange struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

type CarrierAccountService struct {
	ID            string              `json:"id"`
	Currency      string              `json:"currency"`
	LabelSupport  bool                `json:"label_support"`
	ReturnSupport bool                `json:"return_support"`
	PaymentType   *PaymentTypeSupport `json:"payment_type"`
	HeavyLoadFees []HeavyLoadFee      `json:"heavy_load_fees"` // surcharge brackets, excluding VAT
}

type HeavyLoadFee struct {
	MinKg   float64 `json:"min_kg"`
	MaxKg   float64 `json:"max_kg"`
	MinDesi float64 `json:"min_desi"`
	MaxDesi float64 `json:"max_desi"`
	Price   float64 `json:"price"`
}

type CarrierAccount struct {
	ID              string                  `json:"id"`
	UserID          string                  `json:"user_id"`
	Provider        string                  `json:"provider"` // ProviderShipink or ProviderUser
	CarrierID       string                  `json:"carrier_id"`
	Description     string                  `json:"description"`
	WarehouseID     string                  `json:"warehouse_id"`
	Status          string                  `json:"status"` // active or passive
	Settings        *CarrierAccountSettings `json:"settings"`
	CarrierServices []CarrierAccountService `json:"carrier_services"`
	CreatedAt       Time                    `json:"created_at"`
	UpdatedAt       Time                    `json:"updated_at"`
	DeletedAt       Time                    `json:"deleted_at"`
}

type CarrierAccountSettings struct {
	IsMarketplace bool           `json:"is_marketplace"`
	Denominator   float64        `json:"denominator"`
	Label         *LabelSettings `json:"label"`
}

type LabelSettings struct {
	Size string `json:"size"`
	Note string `json:"note"` // free text printed on the label
}

// ─── Cards ──────────────────────────────────────────────────────────────────

type Card struct {
	ID          string `json:"id"` // pass as ShipmentCreateRequest.CardID on Shipink agreements
	Type        string `json:"type"`
	Name        string `json:"name"`
	CardNumber  string `json:"card_number"` // masked
	ExpireYear  string `json:"expire_year"`
	ExpireMonth string `json:"expire_month"`
	HolderName  string `json:"holder_name"`
	Default     bool   `json:"default"`
}
