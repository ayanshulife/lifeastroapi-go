# LifeAstroAPI Go SDK

Go client for the [LifeAstroAPI](https://lifeastroapi.com/) Vedic and Western astrology and Hindu calendar REST API. Requires Go 1.22 or newer. The HTTP client uses the Go standard library.

The SDK provides named methods for the 333 endpoints in the website catalog, plus a shortcut for the D9 divisional chart. It includes Panchang, charts, matching, dashas, festivals, reports, transits, Western astrology and other services. Request inputs are typed. Decode JSON into a Go struct you own or use the response body directly.

## Install

After the GitHub module and its version tag are published:

```sh
go get github.com/ayanshulife/lifeastroapi-go@v1.1.0
```

To run the quickstart from a local checkout, set `LIFEASTRO_API_KEY` in your environment and run:

```sh
go run ./examples/quickstart
```

Create a key from the [API Keys dashboard](https://lifeastroapi.com/dashboard/api-keys/). A successful tithi request uses API credits.

## Call the API

```go
client, err := lifeastroapi.NewClient(lifeastroapi.Options{})
if err != nil {
    return err
}

res, err := client.Panchang.Tithi(ctx, lifeastroapi.PanchangTithiParams{
    Lat: 28.6139,
    Lon: 77.209,
    TZ: "Asia/Kolkata",
    Lang: lifeastroapi.Hindi,
})
if err != nil {
    return err
}

var data struct {
    Name string
    Paksha string
}
if err := res.Decode(&data); err != nil {
    return err
}
```

Use a request-scoped `context.Context` in a web server. Set `Options.APIKey` to use an explicit key, `Options.BaseURL` for a local API, or `Options.HTTPClient` for a custom transport. Reuse the client across requests. The default timeout is 30 seconds for the whole SDK call. Response headers include the request ID and available rate-limit, cache, credit and language information. `CreditsRemaining` distinguishes an absent balance from zero.

- Optional numbers and booleans use pointers. For example, `lifeastroapi.Ptr(0.0)` explicitly sends a zero, while `nil` leaves a parameter unset.
- Methods with nested birth inputs use `BirthInput` and encode the documented dotted query fields. `Transit.Windows` uses `TransitBirthInput`. Leave `Location` unset when coordinates are unknown, or pass `&lifeastroapi.Coordinates{Lat: 0, Lon: 0}` for that exact location.
- When a request defaults its date to today, the SDK computes it in the request timezone. IANA timezone data is included for containers without system timezone files.
- On `Transit.SadeSati` and `Narrative.TransitAshtakavarga`, use `TransitDate`, `TransitTime` and `TransitTZ` for the target moment. Leave them unset to use the API's current-moment default.
- Use `client.Get(ctx, "/v1/...", url.Values{...})` for a route the SDK does not expose by name. Pass path segments already escaped and query values separately.
- Use `errors.As(err, &apiErr)` with `var apiErr *lifeastroapi.APIError` to inspect the status, server error code, request ID and headers. You can opt in to retries for HTTP 429 with `Options.RateLimitRetries`. Retries require `Retry-After`. Treat network failures and server errors as potentially billed before choosing to submit a new request.

## Render branded reports

Import `github.com/ayanshulife/lifeastroapi-go/pdf` and pass the response body from a report endpoint to the matching template. The renderer works with the same client from a CLI, a background worker, or any Go web framework. It supports Kundli Lite, Detailed and Brihad, Match Making, Mangal Dosha, Dasha Analysis, Numerology, Sade Sati, Varshaphal, and daily, weekly and monthly Horoscopes. The templates use the language returned by the API across all 10 supported languages.

```go
branding := pdf.Branding{
    CompanyName: "Your Company",
    PrimaryColor: "#45206b",
    FooterText: "Prepared for your customer",
}
html, err := pdf.RenderHTML(pdf.KundliLite, res.Body, branding)
if err != nil {
    return err
}

data, err := pdf.RenderPDF(ctx, pdf.ChromeEngine{}, pdf.KundliLite, res.Body, pdf.Options{
    Branding: branding,
})
if err != nil {
    return err
}
// Save the PDF bytes or serve them with Content-Type application/pdf.
```

- HTML rendering uses templates built into the module and works without Node.js or Chrome. `pdf.HTMLToPDF` can also print trusted HTML that your app already generated.
- `pdf.ChromeEngine{}` uses local Chrome or Chromium. Set `ExecutablePath` for Edge or a nonstandard installation. Local PDF rendering blocks remote assets by default. Use a data URL for `LogoURL`, or set `AllowRemoteAssets` for trusted asset URLs.
- Use `pdf.GotenbergEngine{BaseURL: "http://gotenberg:3000"}` to print through your Gotenberg server. Install fonts for the report languages wherever Chromium runs. On a minimal Linux image, that usually means adding Noto fonts for the Indic scripts you use.
- Brihad PDFs print twice to resolve table-of-contents page numbers and include a nested bookmark outline. Custom engines used for Brihad must preserve PDF link annotations and emit Chromium's classic cross-reference table format.

Run `go run ./examples/pdf` with `LIFEASTRO_API_KEY` and Chrome installed to fetch one Kundli Lite report and write both files. Rendering the same response again uses no further API credits.

## Develop

Run `go test ./...` and `go vet ./...`. Set `LIFEASTRO_TEST_CHROME` to your Chrome or Chromium executable to enable the Brihad browser integration test. Run `go generate ./...` after updating `internal/generate/endpoints.json`. The manifest is derived from the shared SDK endpoint definitions and checked against the website catalog. The generated service file is committed so API consumers can build without running the generator.

After updating the templates in the sibling Node SDK, install its npm dependencies and run `node tools/build-pdf.mjs` and `node tools/build-pdf-fixtures.mjs`. The fixture generator uses the shared report cases from the sibling PHP SDK.

MIT licensed.
