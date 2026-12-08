package shipink

import (
	"context"
	"iter"
	"net/http"
	"net/url"
)

// OrdersService manages orders. An order must exist before a shipment can be
// created for it.
type OrdersService struct{ c *Client }

// List returns one page of orders. opts may be nil.
func (s *OrdersService) List(ctx context.Context, opts *ListOptions) (*Page[Order], error) {
	return page[Order](ctx, s.c, "/orders", deref(opts), nil)
}

// All iterates over every order, fetching the pages as it goes:
//
//	for order, err := range client.Orders.All(ctx) { ... }
func (s *OrdersService) All(ctx context.Context) iter.Seq2[Order, error] {
	return all[Order](ctx, s.c, "/orders", nil)
}

func (s *OrdersService) Get(ctx context.Context, orderID string) (*Order, error) {
	return one[Order](ctx, s.c, http.MethodGet, id("/orders", orderID), nil, requestOptions{})
}

func (s *OrdersService) Create(ctx context.Context, req *OrderCreateRequest) (*Order, error) {
	return one[Order](ctx, s.c, http.MethodPost, "/orders", req, requestOptions{})
}

func (s *OrdersService) Update(ctx context.Context, orderID string, req *OrderUpdateRequest) (*Order, error) {
	return one[Order](ctx, s.c, http.MethodPut, id("/orders", orderID), req, requestOptions{})
}

func (s *OrdersService) Delete(ctx context.Context, orderID string) error {
	return remove(ctx, s.c, id("/orders", orderID))
}

// ShipmentsService manages shipments and their labels.
type ShipmentsService struct{ c *Client }

// List returns one page of shipments. opts may be nil.
func (s *ShipmentsService) List(ctx context.Context, opts *ListOptions) (*Page[Shipment], error) {
	return page[Shipment](ctx, s.c, "/shipments", deref(opts), nil)
}

// All iterates over every shipment, fetching the pages as it goes.
func (s *ShipmentsService) All(ctx context.Context) iter.Seq2[Shipment, error] {
	return all[Shipment](ctx, s.c, "/shipments", nil)
}

func (s *ShipmentsService) Get(ctx context.Context, shipmentID string) (*Shipment, error) {
	return one[Shipment](ctx, s.c, http.MethodGet, id("/shipments", shipmentID), nil, requestOptions{})
}

// Create creates a shipment and its label. It waits for the carrier and can
// take up to 45 seconds.
//
// It is not idempotent. It is repeated automatically only when the API says
// no shipment was created (Error.Retryable). If it ends in a *TimeoutError or
// a network error, the shipment may exist: look for your order in List before
// sending it again, or you may buy a second label.
func (s *ShipmentsService) Create(ctx context.Context, req *ShipmentCreateRequest) (*Shipment, error) {
	o := requestOptions{timeout: s.c.shipmentTimeout}
	if req != nil {
		o.language = req.LabelLanguage
	}
	return one[Shipment](ctx, s.c, http.MethodPost, "/shipments", req, o)
}

// Delete cancels a shipment. Only pending or cancelled shipments can be
// deleted; one that was handed to the carrier or delivered returns
// CodeInvalidInput.
func (s *ShipmentsService) Delete(ctx context.Context, shipmentID string) error {
	return remove(ctx, s.c, id("/shipments", shipmentID))
}

// RatesService calculates shipping prices.
type RatesService struct{ c *Client }

// Calculate returns prices from the carriers available for these packages and
// this recipient. Prices exclude VAT, and a price of 0 means "no price for
// this route" (Rate.HasPrice).
func (s *RatesService) Calculate(ctx context.Context, req *RateRequest) ([]Rate, error) {
	return list[Rate](ctx, s.c, http.MethodPost, "/rates", req)
}

// TrackingsService reads delivery status.
type TrackingsService struct{ c *Client }

// Get returns the tracking for a tracking number (Shipment.Tracking.ID).
func (s *TrackingsService) Get(ctx context.Context, trackingNumber string) (*Tracking, error) {
	return one[Tracking](ctx, s.c, http.MethodGet, id("/trackings", trackingNumber), nil, requestOptions{})
}

// AddressesService manages the address book: saved customer and recipient addresses.
type AddressesService struct{ c *Client }

// List returns one page of the address book. opts may be nil.
func (s *AddressesService) List(ctx context.Context, opts *AddressListOptions) (*Page[AddressBookEntry], error) {
	var o AddressListOptions
	if opts != nil {
		o = *opts
	}
	return page[AddressBookEntry](ctx, s.c, "/addresses", o.ListOptions, o.filter())
}

// All iterates over every entry that matches filter (which may be nil).
func (s *AddressesService) All(ctx context.Context, filter *AddressListOptions) iter.Seq2[AddressBookEntry, error] {
	var o AddressListOptions
	if filter != nil {
		o = *filter
	}
	return all[AddressBookEntry](ctx, s.c, "/addresses", o.filter())
}

func (s *AddressesService) Get(ctx context.Context, addressID string) (*AddressBookEntry, error) {
	return one[AddressBookEntry](ctx, s.c, http.MethodGet, id("/addresses", addressID), nil, requestOptions{})
}

func (s *AddressesService) Create(ctx context.Context, req *AddressBookRequest) (*AddressBookEntry, error) {
	return one[AddressBookEntry](ctx, s.c, http.MethodPost, "/addresses", req, requestOptions{})
}

// Update changes only the fields you set.
func (s *AddressesService) Update(ctx context.Context, addressID string, req *AddressBookRequest) (*AddressBookEntry, error) {
	return one[AddressBookEntry](ctx, s.c, http.MethodPut, id("/addresses", addressID), req, requestOptions{})
}

func (s *AddressesService) Delete(ctx context.Context, addressID string) error {
	return remove(ctx, s.c, id("/addresses", addressID))
}

func (o AddressListOptions) filter() url.Values {
	v := url.Values{}
	if o.Name != "" {
		v.Set("name", o.Name)
	}
	if o.Phone != "" {
		v.Set("phone", o.Phone)
	}
	if o.Email != "" {
		v.Set("email", o.Email)
	}
	return v
}

// WarehousesService manages warehouses: the addresses you ship from.
type WarehousesService struct{ c *Client }

// List returns one page of warehouses. opts may be nil.
func (s *WarehousesService) List(ctx context.Context, opts *ListOptions) (*Page[Warehouse], error) {
	return page[Warehouse](ctx, s.c, "/warehouses", deref(opts), nil)
}

// All iterates over every warehouse.
func (s *WarehousesService) All(ctx context.Context) iter.Seq2[Warehouse, error] {
	return all[Warehouse](ctx, s.c, "/warehouses", nil)
}

func (s *WarehousesService) Get(ctx context.Context, warehouseID string) (*Warehouse, error) {
	return one[Warehouse](ctx, s.c, http.MethodGet, id("/warehouses", warehouseID), nil, requestOptions{})
}

func (s *WarehousesService) Create(ctx context.Context, req *WarehouseRequest) (*Warehouse, error) {
	return one[Warehouse](ctx, s.c, http.MethodPost, "/warehouses", req, requestOptions{})
}

func (s *WarehousesService) Update(ctx context.Context, warehouseID string, req *WarehouseRequest) (*Warehouse, error) {
	return one[Warehouse](ctx, s.c, http.MethodPut, id("/warehouses", warehouseID), req, requestOptions{})
}

func (s *WarehousesService) Delete(ctx context.Context, warehouseID string) error {
	return remove(ctx, s.c, id("/warehouses", warehouseID))
}

// CarriersService lists the carriers available in Shipink.
type CarriersService struct{ c *Client }

func (s *CarriersService) List(ctx context.Context) ([]Carrier, error) {
	return list[Carrier](ctx, s.c, http.MethodGet, "/carriers", nil)
}

// CarrierServicesService lists the services the carriers offer.
type CarrierServicesService struct{ c *Client }

// List returns the services of one carrier (e.g. "sendeo"), or of all
// carriers when carrierID is empty.
func (s *CarrierServicesService) List(ctx context.Context, carrierID string) ([]CarrierService, error) {
	path := "/carrier-services"
	if carrierID != "" {
		path += "?carrier_id=" + url.QueryEscape(carrierID)
	}
	return list[CarrierService](ctx, s.c, http.MethodGet, path, nil)
}

// CarrierAccountsService lists the carrier accounts linked to your Shipink account.
type CarrierAccountsService struct{ c *Client }

// List returns one page of carrier accounts. opts may be nil.
func (s *CarrierAccountsService) List(ctx context.Context, opts *ListOptions) (*Page[CarrierAccount], error) {
	return page[CarrierAccount](ctx, s.c, "/carrier-accounts", deref(opts), nil)
}

// All iterates over every carrier account.
func (s *CarrierAccountsService) All(ctx context.Context) iter.Seq2[CarrierAccount, error] {
	return all[CarrierAccount](ctx, s.c, "/carrier-accounts", nil)
}

// CardsService lists payment cards. A card ID is needed to create shipments
// on Shipink agreements.
type CardsService struct{ c *Client }

// List returns one page of cards. opts may be nil.
func (s *CardsService) List(ctx context.Context, opts *ListOptions) (*Page[Card], error) {
	return page[Card](ctx, s.c, "/cards", deref(opts), nil)
}

// All iterates over every card.
func (s *CardsService) All(ctx context.Context) iter.Seq2[Card, error] {
	return all[Card](ctx, s.c, "/cards", nil)
}

func deref(opts *ListOptions) ListOptions {
	if opts == nil {
		return ListOptions{}
	}
	return *opts
}
