// Package pdf renders LifeAstroAPI report JSON as branded HTML or PDF.
package pdf

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

//go:embed templates.gen.js
var templateBundle string

var loadTemplates = sync.OnceValues(func() (*goja.Program, error) {
	return goja.Compile("lifeastroapi-report-templates.js", templateBundle, false)
})

const maxReportBytes = 32 << 20

// Kind selects the template for the corresponding report endpoint.
type Kind string

const (
	KundliLite     Kind = "kundliLite"
	KundliDetailed Kind = "kundliDetailed"
	KundliBrihad   Kind = "kundliBrihad"
	MatchMaking    Kind = "matchMaking"
	MangalDosha    Kind = "mangalDosha"
	DashaAnalysis  Kind = "dashaAnalysis"
	Numerology     Kind = "numerology"
	SadeSati       Kind = "sadeSati"
	Varshaphal     Kind = "varshaphal"
	Horoscope      Kind = "horoscope" // daily, weekly and monthly
)

// Branding overrides the report's embedded branding field by field.
type Branding struct {
	CompanyName    string `json:"companyName,omitempty"`
	LogoURL        string `json:"logoUrl,omitempty"`
	PrimaryColor   string `json:"primaryColor,omitempty"`
	SecondaryColor string `json:"secondaryColor,omitempty"`
	FooterText     string `json:"footerText,omitempty"`
	WatermarkText  string `json:"watermarkText,omitempty"`
}

// RenderHTML turns the unmodified response body from a report endpoint into a
// standalone HTML document. It requires neither an API key nor a browser.
func RenderHTML(kind Kind, report []byte, branding Branding) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	vm, brand, err := reportVM(ctx, report, branding)
	if err != nil {
		return "", err
	}
	defer vm.stop()
	return vm.text("render", string(kind), string(report), brand)
}

// Engine prints a standalone HTML document. Implementations must honour the
// request context and return PDF bytes. Use ChromeEngine or GotenbergEngine for Chromium.
type Engine interface {
	Print(context.Context, string, PrintOptions) ([]byte, error)
}

// Margins specifies optional CSS lengths such as "18mm" or "0.7in".
type Margins struct {
	Top    string `json:"top,omitempty"`
	Bottom string `json:"bottom,omitempty"`
	Left   string `json:"left,omitempty"`
	Right  string `json:"right,omitempty"`
}

// PrintOptions configures paper, page margins and Chromium header/footer HTML.
// Boolean pointers distinguish an explicit false from the report defaults.
type PrintOptions struct {
	Format              string  `json:"format,omitempty"`
	Landscape           bool    `json:"landscape,omitempty"`
	PrintBackground     *bool   `json:"printBackground,omitempty"`
	PreferCSSPageSize   *bool   `json:"preferCSSPageSize,omitempty"`
	Margin              Margins `json:"margin,omitempty"`
	Scale               float64 `json:"scale,omitempty"`
	DisplayHeaderFooter *bool   `json:"displayHeaderFooter,omitempty"`
	HeaderTemplate      string  `json:"headerTemplate,omitempty"`
	FooterTemplate      string  `json:"footerTemplate,omitempty"`
}

// Options configures report rendering. Timeout covers HTML and every print pass
// and defaults to two minutes.
type Options struct {
	Branding Branding
	Print    PrintOptions
	Timeout  time.Duration
}

// RenderPDF builds HTML and prints it with engine. Brihad Kundli uses a second
// pass to resolve the table of contents and PDF bookmarks from actual printed
// page destinations. An engine used for Brihad must preserve links.
func RenderPDF(ctx context.Context, engine Engine, kind Kind, report []byte, opts Options) ([]byte, error) {
	if engine == nil {
		return nil, errors.New("lifeastroapi/pdf: an engine is required")
	}
	if opts.Timeout < 0 {
		return nil, errors.New("lifeastroapi/pdf: timeout cannot be negative")
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	vm, brand, err := reportVM(ctx, report, opts.Branding)
	if err != nil {
		return nil, err
	}
	defer vm.stop()

	if kind == KundliBrihad {
		return renderBrihad(ctx, vm, engine, report, brand, opts.Print)
	}
	html, err := vm.text("render", string(kind), string(report), brand)
	if err != nil {
		return nil, err
	}
	return printDocument(ctx, vm, engine, html, opts.Print)
}

// HTMLToPDF prints caller-supplied HTML with the same print option handling as
// RenderPDF. Give it trusted HTML.
func HTMLToPDF(ctx context.Context, engine Engine, html string, opts PrintOptions) ([]byte, error) {
	if engine == nil {
		return nil, errors.New("lifeastroapi/pdf: an engine is required")
	}
	vm, err := newVM(ctx)
	if err != nil {
		return nil, err
	}
	defer vm.stop()
	return printDocument(ctx, vm, engine, html, opts)
}

type reportRuntime struct {
	ctx    context.Context
	rt     *goja.Runtime
	object *goja.Object
	stop   func() bool
}

func newVM(ctx context.Context) (*reportRuntime, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	program, err := loadTemplates()
	if err != nil {
		return nil, fmt.Errorf("lifeastroapi/pdf: compile templates: %w", err)
	}
	rt := goja.New()
	stop := context.AfterFunc(ctx, func() { rt.Interrupt(ctx.Err()) })
	if _, err := rt.RunProgram(program); err != nil {
		stop()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("lifeastroapi/pdf: load templates: %w", err)
	}
	return &reportRuntime{ctx: ctx, rt: rt, object: rt.Get("LifeAstroReport").ToObject(rt), stop: stop}, nil
}

func reportVM(ctx context.Context, report []byte, branding Branding) (*reportRuntime, string, error) {
	if len(report) > maxReportBytes {
		return nil, "", errors.New("lifeastroapi/pdf: report exceeds 32 MiB")
	}
	if s := strings.TrimSpace(string(report)); !strings.HasPrefix(s, "{") || !json.Valid(report) {
		return nil, "", errors.New("lifeastroapi/pdf: expected a JSON report object")
	}
	brand, err := json.Marshal(branding)
	if err != nil {
		return nil, "", err
	}
	vm, err := newVM(ctx)
	return vm, string(brand), err
}

func (v *reportRuntime) call(name string, args ...any) (goja.Value, error) {
	fn, ok := goja.AssertFunction(v.object.Get(name))
	if !ok {
		return nil, fmt.Errorf("lifeastroapi/pdf: template function %s is missing", name)
	}
	values := make([]goja.Value, len(args))
	for i, arg := range args {
		values[i] = v.rt.ToValue(arg)
	}
	result, err := fn(goja.Undefined(), values...)
	if err != nil {
		if v.ctx.Err() != nil {
			return nil, v.ctx.Err()
		}
		return nil, fmt.Errorf("lifeastroapi/pdf: %s: %w", name, err)
	}
	return result, nil
}

func (v *reportRuntime) text(name string, args ...any) (string, error) {
	result, err := v.call(name, args...)
	if err != nil {
		return "", err
	}
	return result.String(), nil
}

func printDocument(ctx context.Context, vm *reportRuntime, engine Engine, html string, opts PrintOptions) ([]byte, error) {
	if _, err := resolvePrint(opts); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(opts)
	if err != nil {
		return nil, err
	}
	css, err := vm.text("printCSS", string(raw))
	if err != nil {
		return nil, err
	}
	if css != "" {
		html += "\n<style>" + css + "</style>"
	}
	data, err := engine.Print(ctx, html, opts)
	if err != nil {
		return nil, err
	}
	if !validPDF(data) {
		return nil, errors.New("lifeastroapi/pdf: engine returned invalid PDF")
	}
	return data, nil
}

type brihadPlan struct {
	First   string
	Tagged  string
	Heading string
	Header  string
	Footer  string
	Margin  Margins
	Titles  []string
	Levels  []int
}

type outlineEntry struct {
	Title string `json:"title"`
	Page  int    `json:"page"`
	Level int    `json:"-"`
}

func renderBrihad(ctx context.Context, vm *reportRuntime, engine Engine, report []byte, brand string, opts PrintOptions) ([]byte, error) {
	raw, err := vm.text("brihadPrepare", string(report), brand)
	if err != nil {
		return nil, err
	}
	var plan brihadPlan
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		return nil, err
	}

	if opts.DisplayHeaderFooter == nil {
		enabled := true
		opts.DisplayHeaderFooter = &enabled
	}
	if opts.HeaderTemplate == "" {
		opts.HeaderTemplate = plan.Header
	}
	if opts.FooterTemplate == "" {
		opts.FooterTemplate = plan.Footer
	}
	if opts.Margin.Top == "" {
		opts.Margin.Top = plan.Margin.Top
	}
	if opts.Margin.Bottom == "" {
		opts.Margin.Bottom = plan.Margin.Bottom
	}
	if opts.Margin.Left == "" {
		opts.Margin.Left = plan.Margin.Left
	}
	if opts.Margin.Right == "" {
		opts.Margin.Right = plan.Margin.Right
	}

	if len(plan.Titles) == 0 {
		return printDocument(ctx, vm, engine, plan.Tagged, opts)
	}
	draft, err := printDocument(ctx, vm, engine, plan.First, opts)
	if err != nil {
		return nil, fmt.Errorf("lifeastroapi/pdf: Brihad pagination: %w", err)
	}
	pages, err := brihadPageNumbers(draft, len(plan.Titles))
	if err != nil {
		return nil, fmt.Errorf("lifeastroapi/pdf: Brihad pagination: %w", err)
	}
	entries := make([]outlineEntry, len(pages))
	for i, page := range pages {
		if page < 1 {
			return nil, errors.New("lifeastroapi/pdf: could not resolve Brihad page destinations; use a Chromium engine that preserves PDF links")
		}
		entries[i] = outlineEntry{Title: plan.Titles[i], Page: page, Level: plan.Levels[i]}
	}
	outline, err := json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	html, err := vm.text("brihadFinal", plan.Tagged, plan.Heading, string(outline))
	if err != nil {
		return nil, err
	}
	output, err := printDocument(ctx, vm, engine, html, opts)
	if err != nil {
		return nil, err
	}
	data, err := appendOutline(output, entries)
	if err != nil {
		return nil, err
	}
	if !validPDF(data) {
		return nil, errors.New("lifeastroapi/pdf: invalid Brihad outline output")
	}
	return data, nil
}
