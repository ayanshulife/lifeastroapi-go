package pdf

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// ChromeEngine prints with local Chrome, Chromium or Edge. Its zero value
// discovers Chrome or Chromium and starts a headless browser for each print.
// Set ExecutablePath for a specific browser or a nonstandard installation.
type ChromeEngine struct {
	ExecutablePath string
	// NoSandbox permits Chromium to run without its browser sandbox. Enable
	// only in an isolated environment that supplies its own containment.
	NoSandbox bool
	// AllowRemoteAssets enables HTTP(S) requests from the printed HTML. It is
	// intended for trusted documents with trusted logo or font URLs.
	AllowRemoteAssets bool
}

func (e ChromeEngine) Print(ctx context.Context, html string, opts PrintOptions) ([]byte, error) {
	p, err := resolvePrint(opts)
	if err != nil {
		return nil, err
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Minute)
		defer cancel()
	}
	allocOpts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	allocOpts = append(allocOpts, chromedp.Flag("no-sandbox", e.NoSandbox))
	if e.ExecutablePath != "" {
		allocOpts = append(allocOpts, chromedp.ExecPath(e.ExecutablePath))
	}
	allocator, closeAllocator := chromedp.NewExecAllocator(ctx, allocOpts...)
	defer closeAllocator()
	tab, closeTab := chromedp.NewContext(allocator)
	defer closeTab()

	pdf := page.PrintToPDF().WithLandscape(opts.Landscape).WithPrintBackground(p.background).
		WithPaperWidth(p.width).WithPaperHeight(p.height).
		WithDisplayHeaderFooter(p.headerFooter).WithPreferCSSPageSize(p.preferCSS).
		WithMarginTop(p.top).WithMarginBottom(p.bottom).WithMarginLeft(p.left).WithMarginRight(p.right).WithScale(p.scale)
	if p.headerFooter {
		pdf = pdf.WithHeaderTemplate(nonEmptyTemplate(opts.HeaderTemplate)).WithFooterTemplate(nonEmptyTemplate(opts.FooterTemplate))
	}
	tasks := chromedp.Tasks{network.Enable()}
	if !e.AllowRemoteAssets {
		tasks = append(tasks, network.SetBlockedURLS([]string{"http://*", "https://*", "file://*"}))
	}
	var data []byte
	tasks = append(tasks, chromedp.Navigate("about:blank"), chromedp.ActionFunc(func(ctx context.Context) error {
		tree, err := page.GetFrameTree().Do(ctx)
		if err != nil {
			return err
		}
		return page.SetDocumentContent(tree.Frame.ID, html).Do(ctx)
	}), chromedp.Evaluate(`Promise.all([document.fonts.ready, ...Array.from(document.images, img => img.decode().catch(() => {}))]).then(() => true)`, nil,
		func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) }),
		chromedp.ActionFunc(func(ctx context.Context) error {
			var err error
			data, _, err = pdf.Do(ctx)
			return err
		}))
	if err := chromedp.Run(tab, tasks); err != nil {
		return nil, fmt.Errorf("lifeastroapi/pdf: Chrome print (set ExecutablePath if unavailable): %w", err)
	}
	if !validPDF(data) {
		return nil, errors.New("lifeastroapi/pdf: Chrome returned invalid PDF or size exceeds 128 MiB")
	}
	return data, nil
}

func nonEmptyTemplate(s string) string {
	if s == "" {
		return "<span></span>"
	}
	return s
}
