package pdf_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ayanshulife/lifeastroapi-go/pdf"
)

type htmlCase struct {
	ID       string
	Kind     pdf.Kind
	Data     json.RawMessage
	Branding pdf.Branding
	SHA256   string
}

func loadHTMLCases(t *testing.T) []htmlCase {
	t.Helper()
	source, err := os.Open("testdata/html-cases.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	r, err := gzip.NewReader(source)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var cases []htmlCase
	if err := json.NewDecoder(r).Decode(&cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func TestHTMLParity(t *testing.T) {
	for _, c := range loadHTMLCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			html, err := pdf.RenderHTML(c.Kind, c.Data, c.Branding)
			if err != nil {
				t.Fatal(err)
			}
			got := fmt.Sprintf("%x", sha256.Sum256([]byte(html)))
			if got != c.SHA256 {
				t.Fatalf("HTML digest = %s, want %s", got, c.SHA256)
			}
		})
	}
}

func TestRenderInputErrors(t *testing.T) {
	for _, report := range []string{"null", "[]", "{", ""} {
		if _, err := pdf.RenderHTML(pdf.KundliLite, []byte(report), pdf.Branding{}); err == nil {
			t.Errorf("accepted invalid report %q", report)
		}
	}
	if _, err := pdf.RenderHTML("constructor", []byte("{}"), pdf.Branding{}); err == nil {
		t.Error("accepted an unknown report kind")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := pdf.RenderPDF(ctx, pdf.ChromeEngine{}, pdf.KundliLite, []byte("{}"), pdf.Options{}); err != context.Canceled {
		t.Errorf("canceled render returned %v", err)
	}
}

func TestGotenbergRequest(t *testing.T) {
	wantPDF := []byte("%PDF-1.7\n%%EOF\n")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proxy/forms/chromium/convert/html" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Test") != "configured" {
			t.Error("missing configured header")
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer r.MultipartForm.RemoveAll()
		files := r.MultipartForm.File["files"]
		for i, name := range []string{"index.html", "header.html", "footer.html"} {
			if len(files) <= i || files[i].Filename != name {
				t.Errorf("missing %s", name)
				continue
			}
			f, err := files[i].Open()
			if err != nil {
				t.Error(err)
				continue
			}
			data, err := io.ReadAll(f)
			f.Close()
			if err != nil || len(data) == 0 {
				t.Errorf("invalid file %s: %v", name, err)
			}
		}
		for field, want := range map[string]string{
			"paperWidth": "8.5", "paperHeight": "11", "marginTop": "1",
			"landscape": "true", "preferCssPageSize": "false", "printBackground": "true",
		} {
			if got := r.FormValue(field); got != want {
				t.Errorf("%s = %q, want %q", field, got, want)
			}
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Write(wantPDF)
	}))
	defer server.Close()
	engine := pdf.GotenbergEngine{BaseURL: server.URL + "/proxy", HTTPClient: server.Client(),
		Headers: http.Header{"X-Test": []string{"configured"}}}
	showHeader := true
	opts := pdf.PrintOptions{Format: "Letter", Landscape: true, Margin: pdf.Margins{Top: "1in"},
		DisplayHeaderFooter: &showHeader, HeaderTemplate: "<span>Header</span>"}
	got, err := pdf.HTMLToPDF(context.Background(), engine, "<html><body>Report</body></html>", opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, wantPDF) {
		t.Errorf("unexpected PDF %q", got)
	}
}

func TestChromeBrihad(t *testing.T) {
	exe := os.Getenv("LIFEASTRO_TEST_CHROME")
	if exe == "" {
		t.Skip("set LIFEASTRO_TEST_CHROME to a Chrome or Chromium executable")
	}
	for _, c := range loadHTMLCases(t) {
		if c.ID != "kundliBrihad-007" {
			continue
		}
		data, err := pdf.RenderPDF(context.Background(), pdf.ChromeEngine{ExecutablePath: exe},
			c.Kind, c.Data, pdf.Options{Branding: c.Branding})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(data, []byte("/Type /Outlines")) || !bytes.Contains(data, []byte("/Dest [")) {
			t.Fatal("Brihad PDF is missing its outline and destinations")
		}
		if bytes.Contains(data, []byte("toc.lifeastroapi.invalid")) {
			t.Fatal("Brihad PDF contains a temporary pagination link")
		}
		return
	}
	t.Fatal("missing Brihad test fixture")
}

func TestBrihadChartSymbols(t *testing.T) {
	report := []byte(`{"Locale":"hi","Ascendant":{"sign":"Aquarius"},
"Planets":[{"name":"Jupiter","house_num":6,"retro":true,"vargottama":true,"dignity":"exalted"},
{"name":"Mercury","house_num":10,"combust":true,"dignity":"debilitated"},{"name":"Sun","house_num":10}],
"DivisionalCharts":[{"varga":"D9","name":"Navamsa","lagna_sign":"Leo",
"planets":[{"name":"Jupiter","sign":"Cancer","house":12,"retro":true,"vargottama":true,"dignity":"exalted"}]}]}`)
	html, err := pdf.RenderHTML(pdf.KundliBrihad, report, pdf.Branding{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`>गु<tspan font-size="125%">*□↑</tspan></tspan>`,
		`>बु<tspan font-size="125%">^↓</tspan></tspan>`,
		`>सू</tspan>`,
		`<div class="chart-legend" style="text-align:center;font-size:8.5pt;color:#5a5a5a;margin:1mm 0 2mm;">* वक्री   ^ अस्त   □ वर्गोत्तम   ↑ उच्च   ↓ नीच</div>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("Brihad HTML is missing %s", want)
		}
	}
	if n := strings.Count(html, `class="chart-legend"`); n != 2 {
		t.Errorf("chart legends = %d, want 2 (charts row and the D9 block)", n)
	}
}
