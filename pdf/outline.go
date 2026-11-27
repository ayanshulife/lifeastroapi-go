package pdf

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

var (
	objectHeader = regexp.MustCompile(`(?m)^([0-9]+) 0 obj\b`)
	rootRef      = regexp.MustCompile(`/Root\s+([0-9]+)\s+0\s+R`)
	infoRef      = regexp.MustCompile(`/Info\s+([0-9]+)\s+0\s+R`)
	trailerSize  = regexp.MustCompile(`/Size\s+([0-9]+)`)
	startXref    = regexp.MustCompile(`startxref\s+([0-9]+)\s+%%EOF\s*$`)
	pagesRef     = regexp.MustCompile(`/Pages\s+([0-9]+)\s+0\s+R`)
	pageType     = regexp.MustCompile(`/Type\s*/Page\b`)
	kids         = regexp.MustCompile(`/Kids\s*\[([^\]]*)\]`)
	refs         = regexp.MustCompile(`([0-9]+)\s+0\s+R`)
	annots       = regexp.MustCompile(`/Annots\s*\[([^\]]*)\]`)
	annotsRef    = regexp.MustCompile(`/Annots\s+([0-9]+)\s+0\s+R`)
	uri          = regexp.MustCompile(`/URI\s*\(([^)]*)\)`)
	oldOutline   = regexp.MustCompile(`/Outlines\s+[0-9]+\s+0\s+R|/PageMode\s*/\w+`)
)

type chromiumPDF struct {
	objects                 map[int][]byte
	pages                   []int
	root, info, size, start int
}

// Read the object dictionaries emitted by Chromium in its classic xref-table
// format. Inspecting the dictionaries as bytes avoids decoding PDF streams.
func parseChromiumPDF(data []byte) (chromiumPDF, error) {
	p := chromiumPDF{objects: make(map[int][]byte)}
	start := bytes.LastIndex(data, []byte("startxref"))
	if start < 0 {
		return p, errors.New("lifeastroapi/pdf: missing Chromium PDF cross-reference")
	}
	p.start = matchedInt(startXref.FindSubmatch(data[start:]))
	if p.start <= 0 || p.start >= start || !bytes.HasPrefix(data[p.start:], []byte("xref")) {
		return p, errors.New("lifeastroapi/pdf: expected a Chromium PDF with a classic cross-reference table")
	}
	trailer := bytes.LastIndex(data[p.start:start], []byte("trailer"))
	if trailer < 0 {
		return p, errors.New("lifeastroapi/pdf: missing Chromium PDF trailer")
	}
	dict := data[p.start+trailer : start]
	p.root = matchedInt(rootRef.FindSubmatch(dict))
	p.info = matchedInt(infoRef.FindSubmatch(dict))
	p.size = matchedInt(trailerSize.FindSubmatch(dict))

	// Read exact object boundaries from the xref table, never from compressed
	// stream bytes. Chromium writes generation-0 objects and a standalone xref.
	fields := bytes.Fields(data[p.start+len("xref") : p.start+trailer])
	for len(fields) >= 2 {
		first, e1 := strconv.Atoi(string(fields[0]))
		count, e2 := strconv.Atoi(string(fields[1]))
		fields = fields[2:]
		if e1 != nil || e2 != nil || first < 0 || count < 0 || count > len(fields)/3 || first > p.size-count {
			return p, errors.New("lifeastroapi/pdf: invalid Chromium PDF cross-reference table")
		}
		for i := 0; i < count; i++ {
			offset, err := strconv.Atoi(string(fields[3*i]))
			if err != nil {
				return p, errors.New("lifeastroapi/pdf: invalid Chromium PDF object offset")
			}
			if !bytes.Equal(fields[3*i+2], []byte("n")) {
				continue
			}
			if offset <= 0 || offset >= p.start {
				return p, errors.New("lifeastroapi/pdf: invalid Chromium PDF object offset")
			}
			body := data[offset:p.start]
			head := objectHeader.FindSubmatchIndex(body[:min(len(body), 40)])
			if head == nil || head[0] != 0 || string(body[head[2]:head[3]]) != strconv.Itoa(first+i) {
				return p, errors.New("lifeastroapi/pdf: unexpected Chromium PDF object header")
			}
			body = body[head[1]:]
			// Stop at the first stream or endobj line. Chromium emits both with LF.
			end := bytes.Index(body, []byte("\nendobj"))
			if end < 0 {
				return p, errors.New("lifeastroapi/pdf: unterminated Chromium PDF object")
			}
			if stream := bytes.Index(body[:end], []byte("\nstream")); stream >= 0 {
				end = stream
			}
			p.objects[first+i] = bytes.TrimSpace(body[:end])
		}
		fields = fields[3*count:]
	}

	pages := matchedInt(pagesRef.FindSubmatch(p.objects[p.root]))
	stack := []int{pages}
	seen := make(map[int]bool)
	for len(stack) != 0 {
		ref := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		body := p.objects[ref]
		if len(body) == 0 || seen[ref] {
			return p, errors.New("lifeastroapi/pdf: invalid Chromium PDF page tree")
		}
		seen[ref] = true
		if pageType.Match(body) {
			p.pages = append(p.pages, ref)
			continue
		}
		if m := kids.FindSubmatch(body); m != nil {
			children := refs.FindAllSubmatch(m[1], -1)
			for i := len(children) - 1; i >= 0; i-- {
				stack = append(stack, matchedInt(children[i]))
			}
		}
	}
	if len(p.pages) == 0 {
		return p, errors.New("lifeastroapi/pdf: Chromium PDF has no pages")
	}
	return p, nil
}

func matchedInt(m [][]byte) int {
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(string(m[1]))
	return n
}

const tocMarker = "https://toc.lifeastroapi.invalid/T"

func brihadPageNumbers(data []byte, count int) ([]int, error) {
	p, err := parseChromiumPDF(data)
	if err != nil {
		return nil, err
	}
	pages := make([]int, count)
	for i, ref := range p.pages {
		page := p.objects[ref]
		var list []byte
		if m := annots.FindSubmatch(page); m != nil {
			list = m[1]
		} else {
			list = p.objects[matchedInt(annotsRef.FindSubmatch(page))]
		}
		for _, link := range refs.FindAllSubmatch(list, -1) {
			m := uri.FindSubmatch(p.objects[matchedInt(link)])
			if m == nil || !bytes.HasPrefix(m[1], []byte(tocMarker)) {
				continue
			}
			index, err := strconv.Atoi(string(m[1][len(tocMarker):]))
			if err == nil && index >= 0 && index < count && pages[index] == 0 {
				pages[index] = i + 1
			}
		}
	}
	return pages, nil
}

type bookmark struct {
	title       string
	page        int
	parent      int
	prev, next  int
	first, last int
	descendants int
}

func appendOutline(data []byte, entries []outlineEntry) ([]byte, error) {
	p, err := parseChromiumPDF(data)
	if err != nil {
		return nil, err
	}

	// Index 0 stands for the outline root; the rest follow report order.
	nodes := make([]bookmark, 1, len(entries)+1)
	parent := 0
	for _, e := range entries {
		if e.Page < 1 || e.Page > len(p.pages) {
			return nil, errors.New("lifeastroapi/pdf: Brihad bookmark points outside the final PDF")
		}
		if e.Level == 1 {
			parent = 0
		}
		i := len(nodes)
		prev := nodes[parent].last
		if prev == 0 {
			nodes[parent].first = i
		} else {
			nodes[prev].next = i
		}
		nodes[parent].last = i
		nodes = append(nodes, bookmark{title: e.Title, page: e.Page, parent: parent, prev: prev})
		if e.Level == 1 {
			parent = i
		}
	}
	for i := len(nodes) - 1; i > 0; i-- {
		nodes[nodes[i].parent].descendants += nodes[i].descendants + 1
	}

	root := oldOutline.ReplaceAll(p.objects[p.root], nil)
	close := bytes.LastIndex(root, []byte(">>"))
	if close < 0 {
		return nil, errors.New("lifeastroapi/pdf: invalid Chromium PDF catalog")
	}
	var out bytes.Buffer
	out.Grow(len(data))
	out.Write(data)
	out.WriteByte('\n')
	offsets := make(map[int]int, len(nodes)+1)
	writeObject := func(id int, body string) {
		offsets[id] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", id, body)
	}
	writeObject(p.root, fmt.Sprintf("%s /Outlines %d 0 R /PageMode /UseOutlines %s", root[:close], p.size, root[close:]))
	for i, node := range nodes {
		var body strings.Builder
		body.WriteString("<<")
		if i == 0 {
			body.WriteString(" /Type /Outlines")
		} else {
			fmt.Fprintf(&body, " /Title <%s> /Parent %d 0 R /Dest [%d 0 R /Fit]", outlineTitle(node.title), p.size+node.parent, p.pages[node.page-1])
		}
		for _, ref := range []struct {
			name  string
			index int
		}{
			{"Prev", node.prev}, {"Next", node.next}, {"First", node.first}, {"Last", node.last},
		} {
			if ref.index != 0 {
				fmt.Fprintf(&body, " /%s %d 0 R", ref.name, p.size+ref.index)
			}
		}
		if node.descendants > 0 {
			fmt.Fprintf(&body, " /Count %d", node.descendants)
		}
		body.WriteString(" >>")
		writeObject(p.size+i, body.String())
	}

	xref := out.Len()
	out.WriteString("xref\n")
	ids := make([]int, 0, len(offsets))
	for id := range offsets {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for len(ids) != 0 {
		count := 1
		for count < len(ids) && ids[count] == ids[0]+count {
			count++
		}
		fmt.Fprintf(&out, "%d %d\n", ids[0], count)
		for _, id := range ids[:count] {
			fmt.Fprintf(&out, "%010d 00000 n \n", offsets[id])
		}
		ids = ids[count:]
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root %d 0 R /Prev %d", p.size+len(nodes), p.root, p.start)
	if p.info != 0 {
		fmt.Fprintf(&out, " /Info %d 0 R", p.info)
	}
	fmt.Fprintf(&out, " >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return out.Bytes(), nil
}

func outlineTitle(title string) string {
	raw := []byte{0xfe, 0xff}
	for _, c := range utf16.Encode([]rune(title)) {
		raw = append(raw, byte(c>>8), byte(c))
	}
	return hex.EncodeToString(raw)
}
