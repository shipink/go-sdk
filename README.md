# Shipink Go SDK

Go client for the [Shipink API](https://docs.shipink.io/api): orders, rates, shipments and labels, tracking, warehouses and carriers.

- No dependencies outside the standard library. Needs Go 1.24 or newer.
- Signs in for you, keeps the token and renews it before it expires.
- Typed requests, responses and errors.
- Safe for concurrent use.

## Install

```
go get github.com/shipink/go-sdk
```

## Quick start

Build against the **test** environment first ([sign up](https://app.dev.shipink.io/signup)). Real cards do not work there; use the test cards from the docs.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	shipink "github.com/shipink/go-sdk"
)

func main() {
	ctx := context.Background()
	client := shipink.New(os.Getenv("SHIPINK_USERNAME"), os.Getenv("SHIPINK_PASSWORD"),
		shipink.WithEnvironment(shipink.Test))

	// 1. The warehouse you ship from
	warehouses, err := client.Warehouses.List(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}
	warehouse := warehouses.Items[0]

	// 2. The order
	order, err := client.Orders.Create(ctx, &shipink.OrderCreateRequest{
		Customer: shipink.Customer{
			Name:  "Ali Yılmaz",
			Phone: &shipink.Phone{Main: "905321234567"},
			Email: &shipink.Email{Main: "ali@example.com"},
			Address: &shipink.Address{
				Street: "Örnek Sokak No:1", City: "Maltepe", State: "İstanbul",
				Zip: "34857", CountryCode: "TR",
			},
		},
		Items:    []shipink.OrderItem{{Name: "T-Shirt", Quantity: 2, Price: 299.90}},
		Currency: "TRY",
		Price:    599.80,
	})
	if err != nil {
		log.Fatal(err)
	}

	// 3. Prices
	pkg := shipink.NewPackage(1, 20, 15, 10) // kg, then cm
	rates, err := client.Rates.Calculate(ctx, &shipink.RateRequest{
		WarehouseID: warehouse.ID,
		Recipient:   []shipink.RateRecipient{{City: "Maltepe", State: "İstanbul", Zip: "34857", CountryCode: "TR"}},
		Packages:    []shipink.Package{pkg},
	})
	if err != nil {
		log.Fatal(err)
	}
	var rate *shipink.Rate
	for i := range rates {
		if rates[i].HasPrice() && (rate == nil || rates[i].CarrierService.Price < rate.CarrierService.Price) {
			rate = &rates[i]
		}
	}
	if rate == nil {
		log.Fatal("no carrier has a price for this route")
	}

	// 4. The shipment and its label
	req := &shipink.ShipmentCreateRequest{
		OrderID:          order.ID,
		CarrierServiceID: rate.CarrierService.ID,
		CarrierAccountID: rate.CarrierAccountID,
		WarehouseID:      warehouse.ID,
		Packages:         []shipink.Package{pkg},
		LabelLanguage:    "tr",
	}
	if rate.RequiresCard() { // Shipink agreement: paid from your balance / card
		cards, err := client.Cards.List(ctx, nil)
		if err != nil {
			log.Fatal(err)
		}
		for _, card := range cards.Items {
			if card.Default {
				req.CardID = card.ID
			}
		}
	}
	shipment, err := client.Shipments.Create(ctx, req)
	if err != nil {
		log.Fatal(err)
	}
	if labels := shipment.Document.Labels; len(labels) > 0 {
		fmt.Println("label:", labels[0].PDF)
	}

	// 5. Tracking
	tracking, err := client.Trackings.Get(ctx, shipment.Tracking.ID)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(tracking.Status.Code) // pending, in-transit, delivered ...
}
```

Create **one** `Client` and share it: that reuses the token and the connections.

## What is covered

| Field | Methods |
|---|---|
| `Orders` | `List`, `All`, `Get`, `Create`, `Update`, `Delete` |
| `Shipments` | `List`, `All`, `Get`, `Create`, `Delete` (cancel) |
| `Rates` | `Calculate` |
| `Trackings` | `Get` |
| `Addresses` | `List`, `All`, `Get`, `Create`, `Update`, `Delete` |
| `Warehouses` | `List`, `All`, `Get`, `Create`, `Update`, `Delete` |
| `Carriers`, `CarrierServices` | `List` |
| `CarrierAccounts`, `Cards` | `List`, `All` |

Every method takes a `context.Context` first; cancel it to cancel the call.

## Lists

`List` returns one page (`Items`, `Total`, `HasMore()`); `Limit` is at most 100. `All` fetches the pages as you range over it:

```go
for order, err := range client.Orders.All(ctx) {
	if err != nil {
		return err
	}
	// ...
}
```

## Errors

An error answer from the API is a `*shipink.Error`:

```go
_, err := client.Shipments.Create(ctx, req)

var apiErr *shipink.Error
if errors.As(err, &apiErr) && apiErr.Code == shipink.CodeInvalidInput {
	for _, d := range apiErr.Details {
		fmt.Println(d.Field, d.Error)
	}
	fmt.Println(apiErr.CarrierError()) // the carrier's own message, when there is one
}
```

- Branch on `Code` (the `Code*` constants), not on `Message`: the message is localized.
- A wrong username or password is a `*shipink.AuthError` (it unwraps to the `*shipink.Error`).
- When the SDK's own time limit runs out you get a `*shipink.TimeoutError`.

## Creating shipments safely

`Shipments.Create` waits for the carrier (up to 45 seconds) and is **not idempotent**.

- The SDK repeats it only when the API answers `CARRIER_UNAVAILABLE` or `SHIPMENT_CARRIER_REQUEST_TIMEOUT`. In those cases no shipment was created and any charge was reverted.
- If it ends in a `*TimeoutError` or a network error, the shipment **may exist**. Look for your order in `Shipments.List` before you send it again, or you may buy a second label.
- Cash on delivery: set `Payment: &shipink.ShipmentPayment{Type: shipink.PaymentCODCash, Amount: 599.80, Currency: "TRY"}`. Pass `PaymentType: []string{shipink.PaymentCODCash}` to `Rates.Calculate` to list only the services that support it.
- Returns: `Direction: shipink.DirectionIncoming`.

## Good to know

- Prices exclude VAT. On Shipink agreements `CarrierService.Charge` (or `ChargeTRY`) is what is debited from your balance.
- A rate price of `0` means "no price for this route", not free. Check `Rate.HasPrice()`.
- `DeliveryTime` is in hours.
- A label link returns 404 until `ShipmentLabel.Ready()`.
- Dates are `shipink.Time`, which embeds `time.Time`. A missing date is the zero value; check it with `IsZero()`.
- In update requests empty fields are not sent. Where zero is a real value, the field is a pointer: `Price: shipink.Ptr(0.0)`.

## Options

| Option | Default | |
|---|---|---|
| `WithEnvironment` | `Production` | `Test` is `https://api.dev.shipink.io` |
| `WithBaseURL` | – | Overrides the environment |
| `WithHTTPClient` | own client | Your `*http.Client` (proxy, tracing) |
| `WithTimeout` | 30 s | Per request |
| `WithShipmentTimeout` | 60 s | For `Shipments.Create`; keep it above 45 s |
| `WithMaxRetries` | 2 | Reads on network / gateway errors, and anything the API marks retryable. `0` turns it off |

## Development

```
go test ./...
```

The tests run against a local fake server. They make no calls to Shipink.

## License

[MIT](LICENSE)
