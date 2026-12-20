# Fullbleed · HTML to PDF in Go

Print invoices, reports and batches of personalized letters from static HTML and CSS.
Get PDF bytes and optional PNG page previews from the same layout. The Rust engine
and fonts ship inside your Go binary. Rendering works offline with CGO disabled,
without Chrome, Node, a subprocess or an external service.

[API reference](https://pkg.go.dev/github.com/fullbleed-engine/fullbleed-go) ·
[Invoice PDF](https://github.com/fullbleed-engine/fullbleed-go/releases/download/v0.1.0/invoice.pdf) ·
[Template](examples/invoice/invoice.html) · [Stylesheet](examples/invoice/invoice.css)

## Try the invoice

With Go 1.25 or newer, run this in a directory you can write to.

```sh
go run github.com/fullbleed-engine/fullbleed-go/examples/invoice@v0.1.0
```

Open `fullbleed-demo/invoice.pdf`. Change the accent color in `invoice.css` or
edit the Go template in `invoice.html`. Render your edits into a fresh folder.

```sh
go run github.com/fullbleed-engine/fullbleed-go/examples/invoice@v0.1.0 -from fullbleed-demo -out revised -customer "Fern Press"
```

<a href="https://github.com/fullbleed-engine/fullbleed-go/releases/download/v0.1.0/invoice.pdf"><img src="examples/invoice/preview.png" alt="Northstar invoice for Maple &amp; Finch, rendered by Fullbleed from the included template" width="510"></a>

## Render in your application

```sh
go get github.com/fullbleed-engine/fullbleed-go@v0.1.0
```

```go
package main

import (
    "context"
    "log"
    "os"
    "time"

    "github.com/fullbleed-engine/fullbleed-go"
)

func main() {
    ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
    defer cancel()

    result, err := fullbleed.Render(ctx, fullbleed.Document{
        HTML: "<h1>Fern Press</h1><p>Receipt 1042 · Paid in full</p>",
        CSS:  "@page { size: A5; margin: 18mm } h1 { color: #125c4a }",
        PreviewDPI: 96,
    })
    if err != nil {
        log.Fatal(err)
    }
    if err := os.WriteFile("receipt.pdf", result.PDF, 0600); err != nil {
        log.Fatal(err)
    }
    if err := os.WriteFile("first-page.png", result.Previews[0], 0600); err != nil {
        log.Fatal(err)
    }
}
```

Omit `PreviewDPI` for PDF only. Use [html/template](https://pkg.go.dev/html/template)
to insert customer data. Supply `Assets: map[string][]byte{"logo.png": logo}`
to print `<img src="assets/logo.png">`. Inter, DM Serif Display and Bebas Neue
are built in. See [the tests](testdata/cases.json) for custom fonts and images.

## Print many records in one PDF

```go
letters, err := fullbleed.RenderBatch(ctx, fullbleed.Document{
    HTML: "<h1>Dear {{name}}</h1><p>Your order {{order}} is on its way.</p>",
}, []map[string]string{
    {"name": "Sam", "order": "1201"},
    {"name": "Jo",  "order": "1202"},
}, fullbleed.Reflow)
```

Each row supplies exactly the named text fields. `Reflow` lays out each record
independently. Use `Fixed` for data that fits the same geometry. After checking
`err`, use `letters.Records[i].PageOffset` (zero-based) and `PageCount` to
locate a record in `letters.PDF`.

## Operating limits

- Use trusted print templates. JavaScript and remote resources are unsupported.
  Check your CSS and fonts against actual output. Missing glyphs fail by default.
- The first render compiles the embedded WebAssembly. Call `fullbleed.Warmup(ctx)`
  at startup to move this work out of a request. Bound concurrency and set deadlines.
  Each call uses separate in-memory files and up to 512 MiB of WebAssembly memory,
  plus Go allocations. This is an in-process renderer.
- The combined text budget is 4,000,000 UTF-8 bytes, with up to 10,000 records.
  Extra fonts and images share 64 MiB. Output is capped at 128 MiB. The default
  1,000-page limit applies after layout. PNG previews support 36–300 DPI.

## Verification

Run `go test ./...`. Tests check PDFs, previews, record ranges and failures against
[Fullbleed Node 0.13.0](https://github.com/fullbleed-engine/fullbleed-node/tree/v0.13.0).
`python3 tools/verify_bundle.py` checks the embedded Rust 2.5.51 module, fonts and
notices against that release. The Go module pins a
[wazero compiler fix](https://github.com/wazero/wazero/pull/2535) required for
correct glyph bounds on amd64.

[MIT](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.txt) ·
[Fullbleed](https://fullbleed.dev/)
