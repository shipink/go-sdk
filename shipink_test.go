package shipink

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

type call struct {
	Method, Path, Token, Body, Language string
}

// fakeAPI stands in for the Shipink API. It answers /token itself and hands
// everything else to the test.
type fakeAPI struct {
	t       *testing.T
	server  *httptest.Server
	handler func(c call) (int, string)
	token   func(c call) (int, string, bool) // overrides the built-in /token answer
	latency time.Duration

	mu     sync.Mutex
	calls  []call
	tokens int
}

func (f *fakeAPI) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	c := call{
		Method:   r.Method,
		Path:     r.URL.RequestURI(),
		Token:    strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "),
		Body:     string(body),
		Language: r.Header.Get("X-Language"),
	}
	f.mu.Lock()
	f.calls = append(f.calls, c)
	latency := f.latency
	f.mu.Unlock()

	if latency > 0 {
		select {
		case <-time.After(latency):
		case <-r.Context().Done():
			return
		}
	}

	status, answer := 0, ""
	if c.Path == "/token" {
		handled := false
		if f.token != nil {
			status, answer, handled = f.token(c)
		}
		if !handled {
			f.mu.Lock()
			f.tokens++
			n := f.tokens
			f.mu.Unlock()
			status = 200
			answer = fmt.Sprintf(`{"access_token":"access-%d","refresh_token":"refresh-%d","expires_in":3600,"token_type":"Bearer"}`, n, n)
		}
	} else {
		status, answer = f.handler(c)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	io.WriteString(w, answer)
}

func (f *fakeAPI) setLatency(d time.Duration) {
	f.mu.Lock()
	f.latency = d
	f.mu.Unlock()
}

func (f *fakeAPI) filter(tokenCalls bool) []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []call
	for _, c := range f.calls {
		if (c.Path == "/token") == tokenCalls {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeAPI) apiCalls() []call   { return f.filter(false) }
func (f *fakeAPI) tokenCalls() []call { return f.filter(true) }

type testEnv struct {
	client *Client
	api    *fakeAPI
	now    time.Time
	delays []time.Duration
}

func setup(t *testing.T, handler func(c call) (int, string), opts ...Option) *testEnv {
	t.Helper()
	api := &fakeAPI{t: t, handler: handler}
	api.server = httptest.NewServer(http.HandlerFunc(api.serve))
	t.Cleanup(api.server.Close)

	env := &testEnv{api: api, now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	env.client = New("user@example.com", "secret", append([]Option{WithBaseURL(api.server.URL)}, opts...)...)
	env.client.now = func() time.Time { return env.now }
	env.client.sleep = func(_ context.Context, d time.Duration) error {
		env.delays = append(env.delays, d)
		return nil
	}
	return env
}

func always(status int, body string) func(call) (int, string) {
	return func(call) (int, string) { return status, body }
}

const oneOrder = `{"success":true,"meta":{"status":200,"message":"ok"},"data":{"id":"fF3jGNEosBXM","status":"created","price":1500.50,"currency":"TRY"}}`

var ctx = context.Background()

// ─── Token ──────────────────────────────────────────────────────────────────

func TestLogsInOnceAndSendsTheToken(t *testing.T) {
	env := setup(t, always(200, oneOrder))

	for _, id := range []string{"a", "b"} {
		if _, err := env.client.Orders.Get(ctx, id); err != nil {
			t.Fatal(err)
		}
	}

	logins := env.api.tokenCalls()
	if len(logins) != 1 {
		t.Fatalf("logins = %d, want 1", len(logins))
	}
	var sent map[string]string
	json.Unmarshal([]byte(logins[0].Body), &sent)
	if sent["username"] != "user@example.com" || sent["password"] != "secret" || len(sent) != 2 {
		t.Errorf("login body = %v", sent)
	}
	for _, c := range env.api.apiCalls() {
		if c.Token != "access-1" {
			t.Errorf("token = %q", c.Token)
		}
	}
}

func TestConcurrentCallsShareOneLogin(t *testing.T) {
	env := setup(t, always(200, oneOrder))
	env.api.setLatency(30 * time.Millisecond)

	var wg sync.WaitGroup
	for i := 0; i < 25; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := env.client.Orders.Get(ctx, fmt.Sprint("o", i)); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	if n := len(env.api.tokenCalls()); n != 1 {
		t.Errorf("logins = %d, want 1", n)
	}
	if n := len(env.api.apiCalls()); n != 25 {
		t.Errorf("api calls = %d, want 25", n)
	}
}

func TestRenewsWithTheRefreshTokenBeforeExpiry(t *testing.T) {
	env := setup(t, always(200, oneOrder))

	env.client.Orders.Get(ctx, "a")
	env.now = env.now.Add(3600*time.Second - 30*time.Second) // inside the one-minute safety margin
	env.client.Orders.Get(ctx, "b")

	tokens := env.api.tokenCalls()
	if len(tokens) != 2 {
		t.Fatalf("token calls = %d, want 2", len(tokens))
	}
	if tokens[1].Body != `{"refresh_token":"refresh-1"}` {
		t.Errorf("refresh body = %s", tokens[1].Body)
	}
	if got := env.api.apiCalls()[1].Token; got != "access-2" {
		t.Errorf("token = %q, want access-2", got)
	}
}

func TestLogsInAgainWhenTheRefreshTokenHasExpired(t *testing.T) {
	env := setup(t, always(200, oneOrder))
	env.api.token = func(c call) (int, string, bool) {
		if strings.Contains(c.Body, "refresh_token") {
			return 401, `{"error":"invalid_grant","error_description":"Token is not active"}`, true
		}
		return 0, "", false
	}

	env.client.Orders.Get(ctx, "a")
	env.now = env.now.Add(2 * time.Hour)
	if _, err := env.client.Orders.Get(ctx, "b"); err != nil {
		t.Fatal(err)
	}

	tokens := env.api.tokenCalls() // login, failed refresh, login
	if len(tokens) != 3 || !strings.Contains(tokens[2].Body, "password") {
		t.Errorf("token calls = %+v", tokens)
	}
}

func TestARejectedTokenIsRenewedAndTheRequestSentOnceMore(t *testing.T) {
	env := setup(t, func(c call) (int, string) {
		if c.Token == "access-1" {
			return 401, ""
		}
		return 200, oneOrder
	})

	order, err := env.client.Orders.Get(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	if order.ID != "fF3jGNEosBXM" {
		t.Errorf("id = %q", order.ID)
	}
	calls := env.api.apiCalls()
	if len(calls) != 2 || calls[0].Token != "access-1" || calls[1].Token != "access-2" {
		t.Errorf("calls = %+v", calls)
	}
}

func TestASecond401IsReported(t *testing.T) {
	env := setup(t, always(401, ""))

	_, err := env.client.Orders.Get(ctx, "a")

	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 401 {
		t.Fatalf("err = %v", err)
	}
	if n := len(env.api.apiCalls()); n != 2 {
		t.Errorf("api calls = %d, want 2", n)
	}
}

func TestWrongCredentialsAreAnAuthError(t *testing.T) {
	env := setup(t, always(200, oneOrder))
	env.api.token = func(call) (int, string, bool) {
		return 401, `{"error":"invalid_grant","error_description":"Invalid user credentials"}`, true
	}

	_, err := env.client.Orders.Get(ctx, "a")

	var authErr *AuthError
	if !errors.As(err, &authErr) {
		t.Fatalf("err = %v, want *AuthError", err)
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 401 || apiErr.Code != "invalid_grant" || apiErr.Message != "Invalid user credentials" {
		t.Errorf("api error = %+v", apiErr)
	}
	if n := len(env.api.apiCalls()); n != 0 {
		t.Errorf("api calls = %d, want 0", n)
	}
}

func TestMissingCredentials(t *testing.T) {
	_, err := New("", "").Orders.Get(ctx, "a")
	if err == nil || !strings.Contains(err.Error(), "username and password") {
		t.Errorf("err = %v", err)
	}
}

// ─── Answers ────────────────────────────────────────────────────────────────

func TestReadsAWrappedListAndItsTotal(t *testing.T) {
	env := setup(t, always(200, `
		{"success":true,"meta":{"status":200,"message":"orders successfully received","total":42},
		 "data":[{"id":"fF3jGNEosBXM",
		          "customer":{"name":"Ali Yılmaz","email":{"main":"ali@example.com","work":""},
		                      "address":{"street":"Örnek Sokak No:1","city":"Maltepe","state":"İstanbul","zip":"34857","country_code":"TR","external_id":null}},
		          "items":[{"name":"T-Shirt","quantity":2,"price":299.90}],
		          "currency":"TRY","price":599.80,"payment":{"method":"credit-card","status":"completed"},
		          "status":"shipped","created_at":"2026-03-01T10:00:00Z","deleted_at":"0001-01-01T00:00:00Z","updated_at":""}]}`))

	page, err := env.client.Orders.List(ctx, &ListOptions{Page: 2, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}

	if got := env.api.apiCalls()[0].Path; got != "/orders?page=2&limit=1" {
		t.Errorf("path = %s", got)
	}
	if page.Total != 42 || !page.HasMore() || len(page.Items) != 1 {
		t.Fatalf("page = %+v", page)
	}
	order := page.Items[0]
	if order.Customer.Address.State != "İstanbul" || order.Customer.Address.CountryCode != "TR" {
		t.Errorf("address = %+v", order.Customer.Address)
	}
	if order.Items[0].Price != 299.90 || order.Payment.Method != MethodCreditCard {
		t.Errorf("order = %+v", order)
	}
	if !order.CreatedAt.Equal(time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("created_at = %v", order.CreatedAt)
	}
	if !order.DeletedAt.IsZero() { // year 1 means "no date"
		t.Errorf("deleted_at = %v", order.DeletedAt)
	}
	if !order.UpdatedAt.IsZero() { // an empty date does not break the answer
		t.Errorf("updated_at = %v", order.UpdatedAt)
	}
}

func TestReadsAnUnwrappedObjectAsTheDocsShowIt(t *testing.T) {
	env := setup(t, always(200, `
		{"id":"track_abc123","direction":"outgoing",
		 "carrier":{"shipment_id":"507855220681824288","tracking_url":"https://kargo.aras.com.tr/track/507855220681824288"},
		 "status":{"code":"in-transit","message":"Kargo transfer merkezinde","location":"Ankara","date":"2024-03-16T08:30:00Z"},
		 "history":[{"code":"pending","message":"","location":"","date":"2024-03-15T10:00:00Z"},
		            {"code":"in-transit","message":"Kargo transfer merkezinde","location":"Ankara","date":"2024-03-16T08:30:00Z"}]}`))

	tracking, err := env.client.Trackings.Get(ctx, "507855220681824288")
	if err != nil {
		t.Fatal(err)
	}

	if got := env.api.apiCalls()[0].Path; got != "/trackings/507855220681824288" {
		t.Errorf("path = %s", got)
	}
	if tracking.Status.Code != StatusInTransit || tracking.Status.Location != "Ankara" ||
		len(tracking.History) != 2 || tracking.Carrier.ShipmentID != "507855220681824288" {
		t.Errorf("tracking = %+v", tracking)
	}
}

func TestReadsRatesWithTheirHelpers(t *testing.T) {
	env := setup(t, always(200, `
		{"data":[{"id":"0-hepsijet_standart","carrier_id":"hepsijet","carrier_account_id":"4a2e",
		          "carrier_service":{"id":"hepsijet_standart","price":29.90,"currency":"TRY","delivery_time":48,"provider":"shipink","charge":35.88},
		          "cheapest":true,"carrier_degraded":true},
		         {"id":"1-yurtici_standart","carrier_service":{"id":"yurtici_standart","price":0,"provider":"user"}}]}`))

	rates, err := env.client.Rates.Calculate(ctx, &RateRequest{
		WarehouseID: "96bfcda0",
		Recipient:   []RateRecipient{{City: "Serdivan", State: "Sakarya", CountryCode: "TR"}},
		Packages:    []Package{NewPackage(10, 10, 1, 10)},
		PaymentType: []string{PaymentCODCash},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := `{"payment_type":["CODCash"],"packages":[{"weight":10,"weight_unit":"kg","length":10,"width":1,"height":10,"dimension_unit":"cm"}],` +
		`"recipient":[{"city":"Serdivan","country_code":"TR","state":"Sakarya"}],"warehouse_id":"96bfcda0"}`
	if got := env.api.apiCalls()[0].Body; got != want {
		t.Errorf("body =\n%s\nwant\n%s", got, want)
	}
	if len(rates) != 2 {
		t.Fatalf("rates = %d", len(rates))
	}
	if !rates[0].HasPrice() || !rates[0].RequiresCard() || !rates[0].CarrierDegraded || rates[0].CarrierService.Charge != 35.88 {
		t.Errorf("rate 0 = %+v", rates[0])
	}
	if rates[1].HasPrice() || rates[1].RequiresCard() { // 0 = no price for this route
		t.Errorf("rate 1 = %+v", rates[1])
	}
}

func TestDeleteAcceptsAMessageOnlyAnswer(t *testing.T) {
	env := setup(t, always(200, `{"success":true,"meta":{"status":200,"message":"deleted"}}`))

	if err := env.client.Warehouses.Delete(ctx, "96bfcda0-444f"); err != nil {
		t.Fatal(err)
	}
	c := env.api.apiCalls()[0]
	if c.Method != "DELETE" || c.Path != "/warehouses/96bfcda0-444f" {
		t.Errorf("call = %+v", c)
	}
}

func TestAllWalksThePages(t *testing.T) {
	env := setup(t, func(c call) (int, string) {
		ids := map[string]string{"page=1": `{"id":"a"},{"id":"b"}`, "page=2": `{"id":"c"},{"id":"d"}`, "page=3": `{"id":"e"}`}
		for key, data := range ids {
			if strings.Contains(c.Path, key+"&") {
				return 200, `{"success":true,"meta":{"total":5},"data":[` + data + `]}`
			}
		}
		return 200, `{"success":true,"data":[]}`
	})
	// Two items per page, so the walk needs three requests.
	var seen []string
	for n := 1; ; n++ {
		p, err := env.client.Cards.List(ctx, &ListOptions{Page: n, Limit: 2})
		if err != nil {
			t.Fatal(err)
		}
		for _, card := range p.Items {
			seen = append(seen, card.ID)
		}
		if !p.HasMore() {
			break
		}
	}
	if !reflect.DeepEqual(seen, []string{"a", "b", "c", "d", "e"}) || len(env.api.apiCalls()) != 3 {
		t.Errorf("seen = %v, calls = %d", seen, len(env.api.apiCalls()))
	}
}

func TestAllIteratesAndStopsOnError(t *testing.T) {
	n := 0
	env := setup(t, func(c call) (int, string) {
		n++
		if n == 1 {
			items := strings.TrimSuffix(strings.Repeat(`{"id":"x"},`, 100), ",")
			return 200, `{"success":true,"meta":{"total":150},"data":[` + items + `]}`
		}
		return 400, `{"success":false,"meta":{"code":"INVALID_INPUT","message":"bad"}}`
	})

	count := 0
	var last error
	for _, err := range env.client.Orders.All(ctx) {
		if err != nil {
			last = err
			break
		}
		count++
	}

	var apiErr *Error
	if count != 100 || !errors.As(last, &apiErr) || apiErr.Code != CodeInvalidInput {
		t.Errorf("count = %d, err = %v", count, last)
	}
	if got := env.api.apiCalls()[1].Path; got != "/orders?page=2&limit=100" {
		t.Errorf("path = %s", got)
	}
}

func TestAddressFiltersAreEscaped(t *testing.T) {
	env := setup(t, always(200, `{"success":true,"data":[]}`))

	page, err := env.client.Addresses.List(ctx, &AddressListOptions{Name: "Ali Yılmaz", Phone: "+90555"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 0 || page.HasMore() {
		t.Errorf("page = %+v", page)
	}
	if got := env.api.apiCalls()[0].Path; got != "/addresses?page=1&limit=10&name=Ali+Y%C4%B1lmaz&phone=%2B90555" {
		t.Errorf("path = %s", got)
	}
}

// ─── Errors ─────────────────────────────────────────────────────────────────

func TestAnErrorAnswerCarriesCodeAndDetails(t *testing.T) {
	env := setup(t, always(400, `
		{"success":false,"meta":{"status":400,"code":"INVALID_INPUT","message":"There is some problem with the data you submitted.",
		 "details":[{"field":"name","error":"cannot be blank"},{"field":"carrier_error","error":"Alıcı telefonu hatalı"}]}}`))

	_, err := env.client.Orders.Create(ctx, &OrderCreateRequest{})

	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v", err)
	}
	if apiErr.StatusCode != 400 || apiErr.Code != CodeInvalidInput ||
		apiErr.Message != "There is some problem with the data you submitted." ||
		len(apiErr.Details) != 2 || apiErr.Details[0].Field != "name" ||
		apiErr.CarrierError() != "Alıcı telefonu hatalı" || apiErr.Retryable() {
		t.Errorf("error = %+v", apiErr)
	}
	if n := len(env.api.apiCalls()); n != 1 {
		t.Errorf("api calls = %d, want 1", n)
	}
}

func TestSuccessFalseWithHTTP200IsAnError(t *testing.T) {
	env := setup(t, always(200, `{"success":false,"meta":{"code":"NOT_FOUND","message":"not found"}}`))

	_, err := env.client.Shipments.Get(ctx, "x")

	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != CodeNotFound {
		t.Errorf("err = %v", err)
	}
}

func TestAGatewayPageThatIsNotJSON(t *testing.T) {
	env := setup(t, always(502, "<html>Bad Gateway</html>"), WithMaxRetries(0))

	_, err := env.client.Carriers.List(ctx)

	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 502 || apiErr.Code != "" || !strings.Contains(apiErr.Body, "Bad Gateway") {
		t.Errorf("err = %+v", apiErr)
	}
	if n := len(env.api.apiCalls()); n != 1 {
		t.Errorf("api calls = %d, want 1", n)
	}
}

// ─── Shipments and retries ──────────────────────────────────────────────────

func newShipment() *ShipmentCreateRequest {
	return &ShipmentCreateRequest{
		OrderID:          "Nc220IyHvpV_",
		CarrierServiceID: "aras_standart",
		CarrierAccountID: "efd4158f",
		WarehouseID:      "b4213a03",
		Packages:         []Package{NewPackage(1, 20, 15, 10)},
		Payment:          &ShipmentPayment{Type: PaymentCODCash, Amount: 599.80, Currency: "TRY"},
		Incoterm:         IncotermDAP,
		LabelLanguage:    "en",
	}
}

const oneShipment = `
	{"success":true,"meta":{"status":200},"data":{"id":"17ebb574","order_id":"Nc220IyHvpV_",
	 "carrier":{"shipment_id":"507855220681824288","carrier_id":"aras"},
	 "document":{"labels":[{"process":"ready","pdf":"https://access.shipink.io/document/label.pdf"}],"etgb_form":{"url":"https://x/etgb.pdf"}},
	 "tracking":{"id":"SP123","status":"pending"},"customs":{"incoterm":"DAP","reason":"sale"},"rate":{"estimated_price":45.00}}}`

func TestCreateShipmentSendsTheDocumentedBodyAndLabelLanguage(t *testing.T) {
	env := setup(t, always(200, oneShipment))

	shipment, err := env.client.Shipments.Create(ctx, newShipment())
	if err != nil {
		t.Fatal(err)
	}

	calls := env.api.apiCalls()
	if len(calls) != 1 || calls[0].Method != "POST" || calls[0].Path != "/shipments" || calls[0].Language != "en" {
		t.Fatalf("calls = %+v", calls)
	}
	// Unset values (card_id, direction) are left out, and the label language is a header only.
	want := `{"order_id":"Nc220IyHvpV_","carrier_service_id":"aras_standart","carrier_account_id":"efd4158f","warehouse_id":"b4213a03",` +
		`"packages":[{"weight":1,"weight_unit":"kg","length":20,"width":15,"height":10,"dimension_unit":"cm"}],` +
		`"payment":{"currency":"TRY","amount":599.8,"type":"CODCash"},"incoterm":"DAP"}`
	if calls[0].Body != want {
		t.Errorf("body =\n%s\nwant\n%s", calls[0].Body, want)
	}

	if shipment.ID != "17ebb574" || !shipment.Document.Labels[0].Ready() ||
		shipment.Document.EtgbForm.URL != "https://x/etgb.pdf" ||
		shipment.Customs.Incoterm != "DAP" || !strings.Contains(string(shipment.Customs.Raw), `"reason":"sale"`) ||
		shipment.Rate.EstimatedPrice != 45 || shipment.Tracking.ID != "SP123" {
		t.Errorf("shipment = %+v", shipment)
	}
}

func TestCreateShipmentIsRepeatedWhenTheAPISaysNothingWasCreated(t *testing.T) {
	for status, code := range map[int]string{503: CodeCarrierUnavailable, 504: CodeCarrierRequestTimeout} {
		n := 0
		env := setup(t, func(call) (int, string) {
			n++
			if n < 3 {
				return status, fmt.Sprintf(`{"success":false,"meta":{"status":%d,"code":"%s","message":"carrier"}}`, status, code)
			}
			return 200, oneShipment
		})

		shipment, err := env.client.Shipments.Create(ctx, newShipment())
		if err != nil {
			t.Fatal(err)
		}
		if shipment.ID != "17ebb574" || len(env.api.apiCalls()) != 3 ||
			!reflect.DeepEqual(env.delays, []time.Duration{time.Second, 2 * time.Second}) {
			t.Errorf("%s: calls = %d, delays = %v", code, len(env.api.apiCalls()), env.delays)
		}
	}
}

func TestCreateShipmentGivesUpAfterTheConfiguredRetries(t *testing.T) {
	env := setup(t, always(503, `{"success":false,"meta":{"code":"CARRIER_UNAVAILABLE","message":"down"}}`))

	_, err := env.client.Shipments.Create(ctx, newShipment())

	var apiErr *Error
	if !errors.As(err, &apiErr) || !apiErr.Retryable() {
		t.Fatalf("err = %v", err)
	}
	if n := len(env.api.apiCalls()); n != 3 { // first try + 2 retries
		t.Errorf("api calls = %d, want 3", n)
	}
}

func TestCreateShipmentIsNotRepeatedOnOtherErrors(t *testing.T) {
	cases := map[int]string{
		400: `{"success":false,"meta":{"code":"INVALID_INPUT","message":"bad"}}`,
		502: "<html>Bad Gateway</html>",
		504: "", // a gateway timeout without the API's code: the shipment may exist
	}
	for status, body := range cases {
		env := setup(t, always(status, body))
		if _, err := env.client.Shipments.Create(ctx, newShipment()); err == nil {
			t.Errorf("%d: no error", status)
		}
		if n := len(env.api.apiCalls()); n != 1 {
			t.Errorf("%d: api calls = %d, want 1", status, n)
		}
	}
}

func TestReadsAreRepeatedOnGatewayErrors(t *testing.T) {
	n := 0
	env := setup(t, func(call) (int, string) {
		n++
		if n == 1 {
			return 502, "<html/>"
		}
		return 200, oneOrder
	})

	if _, err := env.client.Orders.Get(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if n := len(env.api.apiCalls()); n != 2 {
		t.Errorf("api calls = %d, want 2", n)
	}
}

// failFirst breaks the first API request on the network.
type failFirst struct {
	base   http.RoundTripper
	mu     sync.Mutex
	failed map[string]int
}

func (f *failFirst) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Path != "/token" {
		f.mu.Lock()
		f.failed[r.Method]++
		first := f.failed[r.Method] == 1
		f.mu.Unlock()
		if first {
			return nil, errors.New("connection reset")
		}
	}
	return f.base.RoundTrip(r)
}

func TestReadsAreRepeatedOnNetworkErrorsButWritesAreNot(t *testing.T) {
	transport := &failFirst{base: http.DefaultTransport, failed: map[string]int{}}
	env := setup(t, always(200, oneOrder), WithHTTPClient(&http.Client{Transport: transport}))

	if _, err := env.client.Orders.Get(ctx, "a"); err != nil {
		t.Fatalf("read: %v", err)
	}
	if transport.failed["GET"] != 2 {
		t.Errorf("GET attempts = %d, want 2", transport.failed["GET"])
	}

	_, err := env.client.Orders.Create(ctx, &OrderCreateRequest{})
	if err == nil || !strings.Contains(err.Error(), "connection reset") {
		t.Errorf("write err = %v", err)
	}
	if transport.failed["POST"] != 1 {
		t.Errorf("POST attempts = %d, want 1", transport.failed["POST"])
	}
}

func TestTheTimeLimitEndsInATimeoutAndIsNotRepeated(t *testing.T) {
	env := setup(t, always(200, oneShipment), WithShipmentTimeout(150*time.Millisecond))
	env.client.Orders.Get(ctx, "warm-up") // token first, so only the shipment call is slow
	env.api.setLatency(5 * time.Second)

	_, err := env.client.Shipments.Create(ctx, newShipment())

	var timeout *TimeoutError
	if !errors.As(err, &timeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "may still have been processed") {
		t.Errorf("message = %s", err)
	}
	if n := len(env.api.apiCalls()); n != 2 {
		t.Errorf("api calls = %d, want 2", n)
	}
}

func TestTheCallersCancellationIsPassedThrough(t *testing.T) {
	env := setup(t, always(200, oneOrder))
	env.client.Orders.Get(ctx, "warm-up")
	env.api.setLatency(5 * time.Second)

	cancelled, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	_, err := env.client.Orders.Get(cancelled, "a")

	var timeout *TimeoutError
	if !errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) {
		t.Errorf("err = %v", err)
	}
	if n := len(env.api.apiCalls()); n != 2 { // not repeated
		t.Errorf("api calls = %d, want 2", n)
	}
}

func TestUpdateSendsOnlyWhatIsSet(t *testing.T) {
	env := setup(t, always(200, oneOrder))

	if _, err := env.client.Orders.Update(ctx, "a b", &OrderUpdateRequest{Note: "fragile", Price: Ptr(0.0)}); err != nil {
		t.Fatal(err)
	}
	c := env.api.apiCalls()[0]
	if c.Method != "PUT" || c.Path != "/orders/a%20b" || c.Body != `{"note":"fragile","price":0}` {
		t.Errorf("call = %+v", c)
	}
}

// ─── Found in review ────────────────────────────────────────────────────────

func TestAFailedAnswerIsAnErrorWhateverItsDataLooksLike(t *testing.T) {
	env := setup(t, always(200, `{"success":false,"meta":{"code":"NOT_FOUND","message":"not found"},"data":[]}`))

	order, err := env.client.Orders.Get(ctx, "x")

	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != CodeNotFound || order != nil {
		t.Errorf("order = %+v, err = %v", order, err)
	}
}

func TestAnAnswerThatDoesNotFitIsAnErrorNotAnEmptyObject(t *testing.T) {
	env := setup(t, always(200, `{"success":true,"data":{"id":"o1","price":"not a number"}}`))

	order, err := env.client.Orders.Get(ctx, "o1")

	var apiErr *Error
	if !errors.As(err, &apiErr) || !strings.Contains(apiErr.Message, "could not be read") || order != nil {
		t.Errorf("order = %+v, err = %v", order, err)
	}
}

func TestAZeroShippingTaxRateIsSent(t *testing.T) {
	env := setup(t, always(200, oneOrder))

	env.client.Orders.Create(ctx, &OrderCreateRequest{Billing: &OrderBilling{ShippingTaxRate: Ptr(0)}})
	env.client.Orders.Create(ctx, &OrderCreateRequest{Billing: &OrderBilling{}})

	calls := env.api.apiCalls()
	if !strings.Contains(calls[0].Body, `"shipping_tax_rate":0`) {
		t.Errorf("body = %s", calls[0].Body)
	}
	if strings.Contains(calls[1].Body, "shipping_tax_rate") {
		t.Errorf("body = %s", calls[1].Body)
	}
}

func TestALoginServiceThatIsDownIsNotAnAuthError(t *testing.T) {
	env := setup(t, always(200, oneOrder))
	env.api.token = func(call) (int, string, bool) { return 503, "<html>Service Unavailable</html>", true }

	_, err := env.client.Orders.Get(ctx, "a")

	var authErr *AuthError
	var apiErr *Error
	if errors.As(err, &authErr) || !errors.As(err, &apiErr) || apiErr.StatusCode != 503 {
		t.Errorf("err = %#v", err)
	}
}

func TestAFailingRefreshIsNotMistakenForAnExpiredOne(t *testing.T) {
	env := setup(t, always(200, oneOrder))
	env.client.Orders.Get(ctx, "a")

	env.api.token = func(c call) (int, string, bool) { return 502, "", true }
	env.now = env.now.Add(2 * time.Hour)
	_, err := env.client.Orders.Get(ctx, "b")

	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 502 {
		t.Fatalf("err = %v", err)
	}
	tokens := env.api.tokenCalls() // login, failed refresh; no second login
	if len(tokens) != 2 || !strings.Contains(tokens[1].Body, "refresh_token") {
		t.Errorf("token calls = %+v", tokens)
	}

	// The refresh token is still good once the service is back.
	env.api.token = nil
	if _, err := env.client.Orders.Get(ctx, "c"); err != nil {
		t.Fatal(err)
	}
	if last := env.api.tokenCalls()[2]; !strings.Contains(last.Body, "refresh-1") {
		t.Errorf("token call = %+v", last)
	}
}

func TestARejectedRefreshTokenIsNotOfferedAgain(t *testing.T) {
	env := setup(t, always(200, oneOrder))
	env.client.Orders.Get(ctx, "a")

	env.api.token = func(c call) (int, string, bool) { return 401, `{"error":"invalid_grant"}`, true }
	env.now = env.now.Add(2 * time.Hour)
	env.client.Orders.Get(ctx, "b") // refresh rejected, login rejected
	env.client.Orders.Get(ctx, "c") // login only

	tokens := env.api.tokenCalls()
	if len(tokens) != 4 || !strings.Contains(tokens[3].Body, "password") {
		t.Errorf("token calls = %+v", tokens)
	}
}
