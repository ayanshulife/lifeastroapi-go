package pdf

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// GotenbergEngine prints through a Gotenberg server you control. Configure
// outbound network rules on the service when rendering documents with assets.
type GotenbergEngine struct {
	BaseURL    string
	HTTPClient *http.Client
	Headers    http.Header
}

func (e GotenbergEngine) Print(ctx context.Context, html string, opts PrintOptions) ([]byte, error) {
	u, err := url.Parse(e.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.ForceQuery {
		return nil, fmt.Errorf("lifeastroapi/pdf: Gotenberg requires an HTTP(S) base URL")
	}
	p, err := resolvePrint(opts)
	if err != nil {
		return nil, err
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Minute)
		defer cancel()
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	files := []struct{ name, html string }{{"index.html", html}}
	if p.headerFooter {
		files = append(files, struct{ name, html string }{"header.html", headerDocument(nonEmptyTemplate(opts.HeaderTemplate))},
			struct{ name, html string }{"footer.html", headerDocument(nonEmptyTemplate(opts.FooterTemplate))})
	}
	for _, f := range files {
		part, err := form.CreateFormFile("files", f.name)
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(part, f.html); err != nil {
			return nil, err
		}
	}
	num := func(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }
	for name, value := range map[string]string{
		"paperWidth": num(p.width), "paperHeight": num(p.height), "landscape": strconv.FormatBool(opts.Landscape),
		"marginTop": num(p.top), "marginBottom": num(p.bottom), "marginLeft": num(p.left), "marginRight": num(p.right),
		"printBackground": strconv.FormatBool(p.background), "preferCssPageSize": strconv.FormatBool(p.preferCSS),
		"scale": num(p.scale),
	} {
		if err := form.WriteField(name, value); err != nil {
			return nil, err
		}
	}
	if err := form.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(u.String(), "/")+"/forms/chromium/convert/html", &body)
	if err != nil {
		return nil, err
	}
	if e.Headers != nil {
		req.Header = e.Headers.Clone()
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Accept", "application/pdf")
	base := e.HTTPClient
	if base == nil {
		base = http.DefaultClient
	}
	client := http.Client{Transport: base.Transport, Jar: base.Jar, Timeout: base.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("lifeastroapi/pdf: Gotenberg request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("lifeastroapi/pdf: Gotenberg returned HTTP %d", res.StatusCode)
	}
	return readPDF(res.Body)
}

func headerDocument(fragment string) string {
	return "<!doctype html><html><head><meta charset=\"utf-8\"></head><body>" + fragment + "</body></html>"
}
