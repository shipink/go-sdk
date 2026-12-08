// Package shipink is a client for the Shipink shipping API
// (https://docs.shipink.io/api): orders, rates, shipments and labels,
// tracking, warehouses and carriers.
//
//	client := shipink.New(username, password, shipink.WithEnvironment(shipink.Test))
//	order, err := client.Orders.Create(ctx, &shipink.OrderCreateRequest{...})
//
// A Client signs in on first use, keeps the token and renews it before it
// expires. It is safe for concurrent use; create one and share it.
package shipink

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// Version of this module, sent in the User-Agent header.
const Version = "0.1.0"

// Environment selects which Shipink API to talk to.
type Environment string

const (
	Production Environment = "https://api.shipink.io"
	// Test is the sandbox. Real cards do not work there; use the test cards from the docs.
	Test Environment = "https://api.dev.shipink.io"
)

// Client talks to the Shipink API.
type Client struct {
	Orders          *OrdersService
	Shipments       *ShipmentsService
	Rates           *RatesService
	Trackings       *TrackingsService
	Addresses       *AddressesService // the address book
	Warehouses      *WarehousesService
	Carriers        *CarriersService
	CarrierServices *CarrierServicesService
	CarrierAccounts *CarrierAccountsService
	Cards           *CardsService

	baseURL         string
	username        string
	password        string
	http            *http.Client
	timeout         time.Duration
	shipmentTimeout time.Duration
	maxRetries      int
	tokens          *tokenSource

	// Test seams.
	now   func() time.Time
	sleep func(context.Context, time.Duration) error
}

// Option configures a Client.
type Option func(*Client)

// WithEnvironment selects Production (default) or Test.
func WithEnvironment(env Environment) Option {
	return func(c *Client) { c.baseURL = string(env) }
}

// WithBaseURL overrides the API address.
func WithBaseURL(url string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(url, "/") }
}

// WithHTTPClient uses your own HTTP client (proxy, tracing, custom transport).
// Its Timeout, if set, applies on top of the SDK's own time limits.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h != nil {
			c.http = h
		}
	}
}

// WithTimeout sets the time limit for one request. Default 30 seconds.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.timeout = d
		}
	}
}

// WithShipmentTimeout sets the time limit for creating a shipment. The API
// waits for the carrier for up to 45 seconds, so keep it above that.
// Default 60 seconds.
func WithShipmentTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.shipmentTimeout = d
		}
	}
}

// WithMaxRetries sets how many times a request is repeated when that is safe:
// reads that fail on the network or at the gateway, and any request the API
// answers with a retryable code (see Error.Retryable). Default 2; 0 turns
// retries off.
func WithMaxRetries(n int) Option {
	return func(c *Client) {
		if n >= 0 {
			c.maxRetries = n
		}
	}
}

// New returns a client that signs in with a Shipink panel login. No request
// is made until the first call.
func New(username, password string, opts ...Option) *Client {
	c := &Client{
		baseURL:         string(Production),
		username:        username,
		password:        password,
		timeout:         30 * time.Second,
		shipmentTimeout: 60 * time.Second,
		maxRetries:      2,
		now:             time.Now,
		sleep:           sleepContext,
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.http == nil {
		c.http = &http.Client{Transport: newTransport()}
	}
	c.tokens = &tokenSource{c: c, gate: make(chan struct{}, 1)}

	c.Orders = &OrdersService{c}
	c.Shipments = &ShipmentsService{c}
	c.Rates = &RatesService{c}
	c.Trackings = &TrackingsService{c}
	c.Addresses = &AddressesService{c}
	c.Warehouses = &WarehousesService{c}
	c.Carriers = &CarriersService{c}
	c.CarrierServices = &CarrierServicesService{c}
	c.CarrierAccounts = &CarrierAccountsService{c}
	c.Cards = &CardsService{c}
	return c
}

// newTransport is the default transport with room for concurrent calls: the
// standard library keeps only 2 idle connections per host, which makes a busy
// service reconnect all the time.
func newTransport() http.RoundTripper {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return http.DefaultTransport
	}
	t := base.Clone()
	t.MaxIdleConnsPerHost = 32
	return t
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
