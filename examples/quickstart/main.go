// Command quickstart fetches today's Panchang tithi for Delhi.
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/ayanshulife/lifeastroapi-go"
)

func main() {
	client, err := lifeastroapi.NewClient(lifeastroapi.Options{})
	if err != nil {
		log.Fatal(err)
	}

	response, err := client.Panchang.Tithi(context.Background(), lifeastroapi.PanchangTithiParams{
		Lat:  28.6139,
		Lon:  77.209,
		TZ:   "Asia/Kolkata",
		Lang: lifeastroapi.Hindi,
	})
	if err != nil {
		log.Fatal(err)
	}

	var tithi struct {
		Name   string
		Paksha string
	}
	if err := response.Decode(&tithi); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s (%s)\n", tithi.Name, tithi.Paksha)
}
