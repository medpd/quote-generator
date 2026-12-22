package pdf

import (
	"compress/zlib"
	"fmt"
	"strings"

	"github.com/signintech/gopdf"
)

const (
	pageWidthMM    = 210.0
	pageHeightMM   = 297.0
	pageMarginXMM  = 12.0
	contentWidthMM = pageWidthMM - 2*pageMarginXMM // 186.0 mm
	pageTopMM      = 12.0
	ptToMM         = 25.4 / 72.0
)

type rgb struct {
	r, g, b uint8
}

var (
	colorWhite = rgb{255, 255, 255}
	colorBlack = rgb{0, 0, 0}
)

type canvas struct {
	gp              *gopdf.GoPdf
	y               float64
	pageTop         float64
	pageBottomLimit float64
	onNewPage       func() error
	curBold         bool
	curFontSize     float64
	curTextColor    rgb
}

func newCanvas(bottomReservedMM float64) (*canvas, error) {
	gp := &gopdf.GoPdf{}
	gp.Start(gopdf.Config{
		PageSize: *gopdf.PageSizeA4,
		Unit:     gopdf.UnitMM,
	})
	gp.SetCompressLevel(zlib.DefaultCompression)

	if err := registerFonts(gp); err != nil {
		return nil, err
	}

	c := &canvas{
		gp:              gp,
		y:               pageTopMM,
		pageTop:         pageTopMM,
		pageBottomLimit: pageHeightMM - bottomReservedMM,
		curTextColor:    colorBlack,
	}
	c.gp.AddPage()
	if err := c.setFont(false, 9); err != nil {
		return nil, err
	}
	c.setTextColor(colorBlack)
	return c, nil
}

func (c *canvas) setFont(bold bool, sizePt float64) error {
	family := fontRegular
	if bold {
		family = fontBold
	}
	if err := c.gp.SetFont(family, "", sizePt); err != nil {
		return fmt.Errorf("set font %s %.1fpt: %w", family, sizePt, err)
	}
	c.curBold = bold
	c.curFontSize = sizePt
	return nil
}

func (c *canvas) setTextColor(col rgb) {
	c.curTextColor = col
	c.gp.SetTextColor(col.r, col.g, col.b)
}

func (c *canvas) fillRect(x, y, w, h float64, fill rgb) {
	if w <= 0 || h <= 0 {
		return
	}
	c.gp.SetFillColor(fill.r, fill.g, fill.b)
	c.gp.RectFromUpperLeftWithStyle(x, y, w, h, "F")
}

func (c *canvas) drawBox(x, y, w, h, radius float64, fill *rgb, stroke *rgb, lineW float64) error {
	if w <= 0 || h <= 0 {
		return nil
	}
	var style string
	if fill != nil {
		c.gp.SetFillColor(fill.r, fill.g, fill.b)
		style += "F"
	}
	if stroke != nil {
		c.gp.SetStrokeColor(stroke.r, stroke.g, stroke.b)
		c.gp.SetLineWidth(lineW)
		style += "D"
	}
	if style == "" {
		return nil
	}
	if radius > 0 {
		if radius > w/2 {
			radius = w / 2
		}
		if radius > h/2 {
			radius = h / 2
		}
		return c.gp.Rectangle(x, y, x+w, y+h, style, radius, 10)
	}
	c.gp.RectFromUpperLeftWithStyle(x, y, w, h, style)
	return nil
}

func (c *canvas) fillBottomRoundedRect(x, y, w, h, radius float64, fill rgb) error {
	if w <= 0 || h <= 0 {
		return nil
	}
	if radius <= 0 {
		c.fillRect(x, y, w, h, fill)
		return nil
	}
	if radius > w/2 {
		radius = w / 2
	}
	if radius > h/2 {
		radius = h / 2
	}
	c.gp.SetFillColor(fill.r, fill.g, fill.b)
	// Cover the upper portion with sharp top corners, then fill the bottom rounded cap.
	c.gp.RectFromUpperLeftWithStyle(x, y, w, h-radius, "F")
	return c.gp.Rectangle(x, y, x+w, y+h, "F", radius, 10)
}

func (c *canvas) drawLine(x1, y1, x2, y2 float64, col rgb, lineW float64) {
	c.gp.SetStrokeColor(col.r, col.g, col.b)
	c.gp.SetLineWidth(lineW)
	c.gp.Line(x1, y1, x2, y2)
}

func (c *canvas) measureWidth(text string) float64 {
	if text == "" {
		return 0
	}
	w, err := c.gp.MeasureTextWidth(text)
	if err != nil {
		return float64(len([]rune(text))) * c.curFontSize * ptToMM * 0.55
	}
	return w
}

// lineHeightMM returns a clean line height in millimeters for the given font size and multiplier.
func lineHeightMM(sizePt, multiplier float64) float64 {
	return sizePt * ptToMM * multiplier
}

// drawText renders a single line inside the given rectangle, re-applying the current text color
// because PDF non-stroking color is shared between fill shapes and text operators.
func (c *canvas) drawText(x, y, w, h float64, text string, align int) error {
	if text == "" || w <= 0 || h <= 0 {
		return nil
	}
	c.gp.SetTextColor(c.curTextColor.r, c.curTextColor.g, c.curTextColor.b)
	c.gp.SetXY(x, y)
	return c.gp.CellWithOption(&gopdf.Rect{W: w, H: h}, text, gopdf.CellOption{Align: align})
}

// drawFittedText shrinks the font size in 0.5pt steps down to minSizePt when text exceeds w,
// preventing large monetary amounts from colliding across adjacent numeric columns.
func (c *canvas) drawFittedText(x, y, w, h float64, text string, align int, bold bool, baseSizePt, minSizePt float64) error {
	if text == "" {
		return nil
	}
	size := baseSizePt
	if err := c.setFont(bold, size); err != nil {
		return err
	}
	for size > minSizePt && c.measureWidth(text) > w {
		size -= 0.5
		if size < minSizePt {
			size = minSizePt
		}
		if err := c.setFont(bold, size); err != nil {
			return err
		}
	}
	return c.drawText(x, y, w, h, text, align)
}

func (c *canvas) drawLines(x, y, w, lineH float64, lines []string, align int) error {
	for i, line := range lines {
		if line == "" {
			continue
		}
		if err := c.drawText(x, y+float64(i)*lineH, w, lineH, line, align); err != nil {
			return err
		}
	}
	return nil
}

// wrapLines wraps UTF-8 text into lines fitting maxWidthMM using the currently active font.
// Explicit newlines (\r\n, \r, \n) are preserved, and ONLY ASCII space (' ') and tab ('\t')
// act as break opportunities so U+00A0 non-breaking spaces inside Polish money formatting
// (e.g. "12\u00a0500,50\u00a0PLN") are never split across lines.
func (c *canvas) wrapLines(text string, maxWidthMM float64) []string {
	if text == "" {
		return nil
	}
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	paragraphs := strings.Split(norm, "\n")

	if maxWidthMM <= 0 {
		return paragraphs
	}

	var out []string
	for _, para := range paragraphs {
		if strings.Trim(para, " \t") == "" {
			out = append(out, "")
			continue
		}
		words := splitASCIIWords(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		current := ""
		for _, word := range words {
			candidate := word
			if current != "" {
				candidate = current + " " + word
			}
			if c.measureWidth(candidate) <= maxWidthMM {
				current = candidate
				continue
			}
			if current != "" {
				out = append(out, current)
				current = ""
			}
			if c.measureWidth(word) <= maxWidthMM {
				current = word
				continue
			}
			// Single unbreakable token wider than maxWidthMM: split by rune.
			chunks := c.splitLongToken(word, maxWidthMM)
			if len(chunks) > 1 {
				out = append(out, chunks[:len(chunks)-1]...)
				current = chunks[len(chunks)-1]
			} else if len(chunks) == 1 {
				current = chunks[0]
			}
		}
		if current != "" {
			out = append(out, current)
		}
	}
	return out
}

func (c *canvas) splitLongToken(token string, maxWidthMM float64) []string {
	var chunks []string
	var buf strings.Builder
	for _, r := range token {
		next := buf.String() + string(r)
		if buf.Len() > 0 && c.measureWidth(next) > maxWidthMM {
			chunks = append(chunks, buf.String())
			buf.Reset()
		}
		buf.WriteRune(r)
	}
	if buf.Len() > 0 {
		chunks = append(chunks, buf.String())
	}
	return chunks
}

// splitASCIIWords splits s strictly on ASCII space (' ') and tab ('\t'),
// keeping U+00A0 non-breaking spaces intact within tokens.
func splitASCIIWords(s string) []string {
	var words []string
	start := -1
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			if start >= 0 {
				words = append(words, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		words = append(words, s[start:])
	}
	return words
}

func (c *canvas) newPage() error {
	c.gp.AddPage()
	c.y = c.pageTop
	if c.onNewPage != nil {
		return c.onNewPage()
	}
	return nil
}

func (c *canvas) ensureSpace(heightMM float64) error {
	if c.y+heightMM > c.pageBottomLimit && c.y > c.pageTop {
		return c.newPage()
	}
	return nil
}

func (c *canvas) renderFooters(drawFn func(pageNum, totalPages int) error) error {
	prevHook := c.onNewPage
	c.onNewPage = nil
	defer func() { c.onNewPage = prevHook }()

	total := c.gp.GetNumberOfPages()
	for p := 1; p <= total; p++ {
		if err := c.gp.SetPage(p); err != nil {
			return fmt.Errorf("select page %d for footer: %w", p, err)
		}
		if err := drawFn(p, total); err != nil {
			return fmt.Errorf("draw footer page %d: %w", p, err)
		}
	}
	return nil
}

func pageCounterText(doc Document, pageNum, totalPages int) string {
	loc := doc.localizer()
	return fmt.Sprintf("%s%d%s%d", loc.T("print.page_counter_prefix"), pageNum, loc.T("print.page_counter_of"), totalPages)
}
