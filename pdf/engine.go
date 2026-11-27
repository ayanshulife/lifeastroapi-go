package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

const maxPDFBytes = 128 << 20

type printSettings struct {
	width, height                       float64
	top, bottom, left, right            float64
	background, preferCSS, headerFooter bool
	scale                               float64
}

var lengthPattern = regexp.MustCompile(`(?i)^([0-9]+(?:\.[0-9]+)?|\.[0-9]+)(px|in|cm|mm)?$`)

func resolvePrint(o PrintOptions) (printSettings, error) {
	const mmPerInch = 25.4
	papers := map[string][2]float64{
		"a3": {297 / mmPerInch, 420 / mmPerInch}, "a4": {210 / mmPerInch, 297 / mmPerInch},
		"a5": {148 / mmPerInch, 210 / mmPerInch}, "letter": {8.5, 11}, "legal": {8.5, 14},
		"tabloid": {11, 17},
	}
	name := strings.ToLower(o.Format)
	if name == "" {
		name = "a4"
	}
	size, ok := papers[name]
	if !ok {
		return printSettings{}, fmt.Errorf("lifeastroapi/pdf: unknown paper format %q", o.Format)
	}
	opts := printSettings{
		width: size[0], height: size[1], background: o.PrintBackground == nil || *o.PrintBackground,
		preferCSS: true, headerFooter: o.DisplayHeaderFooter != nil && *o.DisplayHeaderFooter,
		scale: o.Scale,
	}
	if o.PreferCSSPageSize != nil {
		opts.preferCSS = *o.PreferCSSPageSize
	}
	if opts.headerFooter {
		opts.preferCSS = false
	}
	if opts.scale == 0 {
		opts.scale = 1
	}
	if opts.scale < .1 || opts.scale > 2 || math.IsNaN(opts.scale) {
		return printSettings{}, errors.New("lifeastroapi/pdf: scale must be between 0.1 and 2")
	}
	for _, side := range []struct {
		raw    string
		target *float64
	}{
		{o.Margin.Top, &opts.top}, {o.Margin.Bottom, &opts.bottom},
		{o.Margin.Left, &opts.left}, {o.Margin.Right, &opts.right},
	} {
		v, err := inches(side.raw)
		if err != nil {
			return printSettings{}, err
		}
		*side.target = v
	}
	return opts, nil
}

func inches(value string) (float64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 1 / 2.54, nil
	}
	match := lengthPattern.FindStringSubmatch(value)
	if match == nil {
		return 0, fmt.Errorf("lifeastroapi/pdf: invalid margin %q", value)
	}
	n, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return 0, fmt.Errorf("lifeastroapi/pdf: invalid margin %q", value)
	}
	switch strings.ToLower(match[2]) {
	case "in":
		return n, nil
	case "cm":
		return n / 2.54, nil
	case "mm":
		return n / 25.4, nil
	default:
		return n / 96, nil
	}
}

func validPDF(data []byte) bool {
	return len(data) <= maxPDFBytes && bytes.HasPrefix(data, []byte("%PDF-")) &&
		bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF"))
}

func readPDF(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, maxPDFBytes+1))
	if err != nil {
		return nil, err
	}
	if !validPDF(data) {
		return nil, errors.New("lifeastroapi/pdf: invalid PDF response or size exceeds 128 MiB")
	}
	return data, nil
}
