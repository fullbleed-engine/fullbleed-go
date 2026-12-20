// SPDX-License-Identifier: MIT
package fullbleed_test

import (
	"context"
	"fmt"
	"log"

	"github.com/fullbleed-engine/fullbleed-go"
)

func ExampleRender() {
	result, err := fullbleed.Render(context.Background(), fullbleed.Document{
		HTML:       "<h1>Fern Press</h1><p>Receipt 1042 · Paid in full</p>",
		CSS:        "@page { size: A5; margin: 18mm } h1 { color: #125c4a }",
		PreviewDPI: 96,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(result.PDF[:5]), result.Pages, len(result.Previews))
	// Output: %PDF- 1 1
}

func ExampleRenderBatch() {
	letters, err := fullbleed.RenderBatch(context.Background(), fullbleed.Document{
		HTML: "<h1>Dear {{name}}</h1><p>Your order {{order}} is on its way.</p>",
	}, []map[string]string{
		{"name": "Sam", "order": "1201"},
		{"name": "Jo", "order": "1202"},
	}, fullbleed.Reflow)
	if err != nil {
		log.Fatal(err)
	}
	for _, r := range letters.Records {
		fmt.Printf("Record %d starts on page %d\n", r.Index+1, r.PageOffset+1)
	}
	// Output:
	// Record 1 starts on page 1
	// Record 2 starts on page 2
}
