// SPDX-License-Identifier: MIT

// Command invoice creates an editable example with a PDF and a preview.
//
//	go run github.com/fullbleed-engine/fullbleed-go/examples/invoice@latest
//
// Edit invoice.html or invoice.css in fullbleed-demo, then render again:
//
//	go run github.com/fullbleed-engine/fullbleed-go/examples/invoice@latest -from fullbleed-demo -out revised
package main

import (
	"bytes"
	"context"
	_ "embed"
	"flag"
	"fmt"
	"html/template"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/fullbleed-engine/fullbleed-go"
)

//go:embed invoice.html
var html string

//go:embed invoice.css
var css string

func main() {
	customer := flag.String("customer", "Maple & Finch", "customer to print")
	dir := flag.String("out", "fullbleed-demo", "new output directory")
	from := flag.String("from", "", "directory with edited invoice.html and invoice.css")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := generate(*customer, *dir, *from); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Open", filepath.Join(*dir, "invoice.pdf"), "or", filepath.Join(*dir, "invoice.png"))
}

func generate(customer, dir, from string) error {
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("%s already exists, choose a new -out directory", dir)
	} else if !os.IsNotExist(err) {
		return err
	}
	source, styles := html, css
	if from != "" {
		h, err := os.ReadFile(filepath.Join(from, "invoice.html"))
		if err != nil {
			return err
		}
		c, err := os.ReadFile(filepath.Join(from, "invoice.css"))
		if err != nil {
			return err
		}
		source, styles = string(h), string(c)
	}
	layout, err := template.New("invoice").Parse(source)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	if err = layout.Execute(&body, struct{ Customer string }{customer}); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	doc := fullbleed.Document{HTML: body.String(), CSS: styles, MaxPages: 1, PreviewDPI: 96}
	result, err := fullbleed.Render(ctx, doc)
	if err != nil {
		return err
	}

	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	for name, b := range map[string][]byte{
		"invoice.html": []byte(source), "invoice.css": []byte(styles),
		"invoice.pdf": result.PDF, "invoice.png": result.Previews[0],
	} {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, writeErr := f.Write(b)
		if err = f.Close(); err != nil {
			return err
		}
		if writeErr != nil {
			return writeErr
		}
	}
	return nil
}
