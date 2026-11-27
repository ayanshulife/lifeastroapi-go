package main

import (
	"context"
	"log"
	"os"

	lifeastroapi "github.com/ayanshulife/lifeastroapi-go"
	"github.com/ayanshulife/lifeastroapi-go/pdf"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	client, err := lifeastroapi.NewClient(lifeastroapi.Options{})
	if err != nil {
		return err
	}
	res, err := client.Reports.KundliLite(ctx, lifeastroapi.ReportsKundliLiteParams{
		Name: "Demo", Place: "New Delhi", Date: "1990-01-01", Time: "08:30",
		TZ: "Asia/Kolkata", Lat: 28.6139, Lon: 77.209, Lang: lifeastroapi.Hindi,
	})
	if err != nil {
		return err
	}

	branding := pdf.Branding{CompanyName: "Your Company", PrimaryColor: "#45206b"}
	html, err := pdf.RenderHTML(pdf.KundliLite, res.Body, branding)
	if err != nil {
		return err
	}
	data, err := pdf.RenderPDF(ctx, pdf.ChromeEngine{}, pdf.KundliLite, res.Body, pdf.Options{Branding: branding})
	if err != nil {
		return err
	}
	if err := os.WriteFile("kundli.html", []byte(html), 0600); err != nil {
		return err
	}
	return os.WriteFile("kundli.pdf", data, 0600)
}
