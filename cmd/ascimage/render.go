package main

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/tui"
)

// theme is the chrome at 256 colors and more; on 16 and none the terminal
// module's theme for the tier draws it, so a selection reverses there
var theme = tui.Theme{
	Text:     tui.Style{Fg: color.RGB{R: 192, G: 202, B: 245}, Bg: color.RGB{R: 26, G: 27, B: 38}},
	Muted:    tui.Style{Fg: color.RGB{R: 86, G: 95, B: 137}},
	Accent:   tui.Style{Fg: color.RGB{R: 122, G: 162, B: 247}, Attr: terminal.AttrBold},
	Error:    tui.Style{Fg: color.RGB{R: 247, G: 118, B: 142}},
	Success:  tui.Style{Fg: color.RGB{R: 158, G: 206, B: 106}},
	Warning:  tui.Style{Fg: color.RGB{R: 224, G: 175, B: 104}},
	Border:   tui.Style{Fg: color.RGB{R: 59, G: 66, B: 97}},
	Selected: tui.Style{Bg: color.RGB{R: 45, G: 50, B: 80}},
	Input:    tui.Style{Bg: color.RGB{R: 22, G: 22, B: 30}},
	Raised:   tui.Style{Bg: color.RGB{R: 22, G: 22, B: 30}},
	Bar:      tui.Style{Bg: color.RGB{R: 22, G: 22, B: 30}},
	Cursor:   tui.Style{Fg: color.RGB{R: 26, G: 27, B: 38}, Bg: color.RGB{R: 192, G: 202, B: 245}},
	Button:   tui.Style{Bg: color.RGB{R: 45, G: 50, B: 80}},
}

// themeFor fills every role in: the chrome reads roles itself as well as
// handing the theme to widgets
func themeFor(mode terminal.ColorMode) tui.Theme {
	if mode == terminal.ColorMode16 || mode == terminal.ColorModeNone {
		return tui.ThemeFor(mode).Full()
	}
	return theme.Full()
}

func with(s tui.Style, attr terminal.Attr) tui.Style {
	s.Attr |= attr
	return s
}

// backdrops are what shows under an image's transparent cells and around it
var backdrops = []struct {
	name string
	a, b tui.Style // a checker's two squares, a plain backdrop one; unset, the panel
}{
	{"panel", tui.Style{}, tui.Style{}},
	{"black", tui.Style{}.Opaque(), tui.Style{}.Opaque()},
	{"white", tui.Style{Bg: color.RGB{R: 255, G: 255, B: 255}}, tui.Style{Bg: color.RGB{R: 255, G: 255, B: 255}}},
	{"checker", tui.Style{Bg: color.RGB{R: 102, G: 102, B: 102}}, tui.Style{Bg: color.RGB{R: 153, G: 153, B: 153}}},
}

func (a *app) fillBackdrop(r tui.Region) {
	bd := backdrops[a.backdrop]
	sq := [2]tui.Style{cmp.Or(bd.a, a.th.Text), cmp.Or(bd.b, a.th.Text)}
	for y := range r.H {
		for x := range r.W {
			r.CellStyled(x, y, ' ', sq[(x/2+y)%2])
		}
	}
}

// drawFrame draws a frame of an image on the backdrop, its transparent cells
// left to show it
func (a *app) drawFrame(r tui.Region, s *source, f frame, w *window) {
	a.fillBackdrop(r)
	cells, rr := w.cellsFor(s, f, a.lk)
	x0, y0, rw := rr.Min.X-f.ox, rr.Min.Y-f.oy, rr.Dx()
	for i, c := range cells {
		if c.Rune != 0 {
			r.CellOpaque(x0+i%rw, y0+i/rw, c.Rune, c.Fg, c.Bg, c.Attrs)
		}
	}
}

// spinner is the frame a spinner shows now
func (a *app) spinner() int { return int(time.Since(a.start) / tickEvery) }

func (a *app) render() {
	w, h := a.w, a.h
	if len(a.cells) != w*h {
		a.cells = make([]terminal.Cell, w*h)
	}
	root := tui.NewRegion(a.cells, w, 0, 0, w, h)
	root.FillStyle(a.th.Text)
	if w < 20 || h < 4 {
		root.TextFit(0, 0, w, "too small: q quits", tui.AlignLeft, with(a.th.Warning, terminal.AttrBold))
		a.term.Flush(a.cells, w, h)
		return
	}
	if a.viewing != "" {
		a.renderView(root)
	} else {
		a.renderBrowse(root)
	}
	switch a.overlay {
	case ovHelp:
		a.renderHelp(root)
	case ovExport:
		a.ex.render(a, root)
	case ovConfirm:
		root.ConfirmDialog(a.confirm, tui.ConfirmOpts{Title: "Overwrite", Message: a.confirmMsg,
			YesLabel: "Overwrite", NoLabel: "Keep", Destructive: true, Theme: a.th})
	}
	if time.Now().Before(a.toastTill) {
		root.Toast(a.toast)
	}
	a.term.Flush(a.cells, w, h)
}

// renderBrowse lays the browser out by the room it has: list and preview side
// by side, or the preview under the list in a tall narrow pane, or one of
// them alone, Tab choosing which
func (a *app) renderBrowse(root tui.Region) {
	header, rest := tui.Dock(root, tui.SideTop, 1)
	footer, body := tui.Dock(rest, tui.SideBottom, 1)
	a.renderHeader(header)
	a.geom.list, a.geom.preview = rect{}, rect{}
	switch {
	case body.W >= 64:
		list, preview := tui.Dock(body, tui.SideLeft, max(22, min(48, body.W*34/100)))
		a.renderList(list)
		a.renderPreview(preview)
	case body.H >= 14:
		list, preview := tui.Dock(body, tui.SideTop, max(4, min(12, body.H*40/100)))
		a.renderList(list)
		a.renderPreview(preview)
	case a.showPreview:
		a.renderPreview(body)
	default:
		a.renderList(body)
	}
	if a.overlay == ovFilter {
		a.renderFilter(footer)
	} else {
		a.renderHints(footer, browseHints)
	}
}

var browseHints = [][2]string{
	{"↵", "open"}, {"h/l", "up/in"}, {"/", "filter"}, {"␣", "mark"}, {"w", "write"},
	{"s", "sort"}, {"m", "mode"}, {"c", "color"}, {"b", "backdrop"}, {"?", "keys"}, {"q", "quit"},
}

func (a *app) renderHeader(r tui.Region) {
	bold := with(a.th.Text, terminal.AttrBold)
	r.FillStyle(a.th.On(a.th.Bar))
	r.TextStyled(0, 0, " ascimage ", with(a.th.Accent, terminal.AttrReverse))
	pos := "0/0"
	if n := len(a.br.rows); n > 0 {
		pos = fmt.Sprintf("%d/%d", a.br.cursor+1, n)
	}
	sections := []tui.BarSection{
		{Label: "sort ", Value: a.br.sortBy.String(), Priority: 0},
		{Value: modeName(a.lk.mode), Priority: 1},
		{Value: depthName(a.lk.depth), Priority: 1},
		{Value: pos, ValueStyle: bold, Priority: 3},
	}
	if n := len(a.br.marks); n > 0 {
		sections = append(sections, tui.BarSection{Label: "marked ", Value: fmt.Sprint(n), ValueStyle: a.th.Success, Priority: 2})
	}
	bw := min(barWidth(sections), (r.W-10)/2)
	r.Sub(r.W-bw, 0, bw, 1).StatusBar(0, sections, tui.BarOpts{Align: tui.BarAlignRight, Theme: a.th})
	r.TextStyled(11, 0, tailTruncate(a.br.dir, r.W-12-bw), a.th.Ink(bold, a.th.Bar))
}

// barWidth is the row a status bar's sections take whole, its padding and
// separators included
func barWidth(sections []tui.BarSection) int {
	n := 2 + 3*(len(sections)-1)
	for _, s := range sections {
		n += tui.RuneLen(s.Label) + tui.RuneLen(s.Value)
	}
	return n
}

func (a *app) renderHints(r tui.Region, hints [][2]string) {
	ks, ls := with(a.th.Accent, terminal.AttrReverse), a.th.Faint(a.th.Muted, a.th.Bar)
	r.FillStyle(a.th.On(a.th.Bar))
	x := 1
	for _, h := range hints {
		key, label := " "+h[0]+" ", h[1]+"  "
		if x+tui.RuneLen(key)+tui.RuneLen(label) > r.W {
			break
		}
		r.TextStyled(x, 0, key, ks)
		x += tui.RuneLen(key)
		r.TextStyled(x, 0, label, ls)
		x += tui.RuneLen(label)
	}
}

func (a *app) renderFilter(r tui.Region) {
	r.TextField(a.filterTF, tui.TextFieldOpts{Prefix: "/", Border: tui.LineNone, Focused: true, Placeholder: "filter names", Theme: a.th})
}

func (a *app) renderList(r tui.Region) {
	b := &a.br
	title := filepath.Base(b.dir)
	if b.filter != "" {
		title += " /" + b.filter
	}
	in := r.Pane(tui.PaneOpts{Title: title, Border: tui.LineRounded, Theme: a.th})
	if in.W < 4 || in.H < 1 {
		return
	}
	list := in.Sub(0, 0, in.W-1, in.H)
	a.geom.list = rectOf(list)
	b.scroll = tui.AdjustScroll(b.cursor, b.scroll, list.H, len(b.rows))
	switch {
	case b.err != nil:
		list.TextBlockStyled(1, 0, b.err.Error(), a.th.Warning)
		return
	case len(b.rows) == 0 && b.filter != "":
		list.TextFit(0, list.H/2, list.W, "nothing matches /"+b.filter, tui.AlignCenter, a.th.Muted)
		return
	case len(b.rows) == 0:
		list.TextFit(0, list.H/2, list.W, "no images or folders", tui.AlignCenter, a.th.Muted)
		return
	}
	sizeW := 0
	if list.W >= 30 {
		sizeW = 9
	}
	for y := range list.H {
		row := b.scroll + y
		if row >= len(b.rows) {
			break
		}
		e := b.all[b.rows[row]]
		ink, name := a.th.Text, e.name
		switch {
		case e.dir:
			ink, name = a.th.Accent, name+"/"
		case isAIMG(e.name):
			ink = a.th.Accent
			ink.Attr &^= terminal.AttrBold // ascimage's own files, set apart from folders and rasters
		}
		if strings.HasPrefix(e.name, ".") {
			ink.Attr |= terminal.AttrDim
		}
		// On a reversed surface every ink draws as the surface, one bar
		surface, mark := a.th.Text, ' '
		if row == b.cursor {
			surface, mark = a.th.Selected, '▸'
		}
		list.Sub(0, y, list.W, 1).FillStyle(a.th.On(surface))
		list.CellStyled(0, y, mark, a.th.Ink(a.th.Accent, surface))
		if b.marks[e.name] {
			list.CellStyled(1, y, '●', a.th.Ink(a.th.Success, surface))
		}
		list.TextFit(2, y, list.W-3-sizeW, name, tui.AlignLeft, a.th.Ink(ink, surface))
		if sizeW > 0 && !e.dir {
			sz := humanSize(e.size)
			list.TextStyled(list.W-tui.RuneLen(sz)-1, y, sz, a.th.Faint(a.th.Muted, surface))
		}
	}
	if len(b.rows) > list.H {
		bar := in.Sub(in.W-1, 0, 1, in.H)
		bar.ScrollBar(0, b.scroll, bar.H, len(b.rows), tui.ScrollBarOpts{Theme: a.th})
	}
}

func (a *app) renderPreview(r tui.Region) {
	e, ok := a.cursorEntry()
	title := "preview"
	if ok {
		title = e.name
	}
	th := a.th
	th.Accent = th.Muted // the title gives way to the list's
	in := r.Pane(tui.PaneOpts{Title: title, Border: tui.LineSingle, Theme: th})
	if in.W < 2 || in.H < 1 {
		return
	}
	a.geom.preview = rectOf(in)
	if !ok {
		return
	}
	if e.dir {
		in.TextFit(0, in.H/2, in.W, "a folder: ↵ opens it", tui.AlignCenter, a.th.Muted)
		return
	}
	area, info := in, tui.Region{}
	if in.H >= 3 {
		info, area = tui.Dock(in, tui.SideBottom, 1)
	}
	s, err := a.source(a.pathOf(e))
	switch {
	case err != nil:
		in.TextBlockStyled(1, 0, errText(a.pathOf(e), err), a.th.Warning)
	case s == nil:
		in.Spinner(in.W/2-5, in.H/2, a.spinner(), a.th)
		in.TextStyled(in.W/2-3, in.H/2, "decoding", a.th.Muted)
	default:
		v := newView(true, 100)
		f := v.frame(s, area.W, area.H, a.lk)
		a.drawFrame(area, s, f, &a.pwin)
		info.TextFit(0, 0, info.W, a.describe(s, f), tui.AlignLeft, a.th.Muted)
	}
}

// describe is a source shown at a frame, for a status line
func (a *app) describe(s *source, f frame) string {
	at := fmt.Sprintf("%dx%d cells at %d%%", f.gw, f.gh, f.percent(s, a.lk))
	if s.dual != nil {
		return fmt.Sprintf("%dx%d cells .%s %s · %s · %s", s.w, s.h, s.format, modeName(s.dual.RenderMode), humanSize(s.size), at)
	}
	return fmt.Sprintf("%dx%d %s · %s · %s", s.w, s.h, strings.ToUpper(s.format), humanSize(s.size), at)
}

func (a *app) renderView(root tui.Region) {
	area, bar := root, tui.Region{}
	if a.status {
		bar, area = tui.Dock(root, tui.SideBottom, 1)
	}
	s, err := a.source(a.viewing)
	var f frame
	switch {
	case err != nil:
		area.TextBlockStyled(1, area.H/2, errText(a.viewing, err), a.th.Warning)
	case s == nil:
		area.Spinner(area.W/2-5, area.H/2, a.spinner(), a.th)
		area.TextStyled(area.W/2-3, area.H/2, "decoding", a.th.Muted)
	default:
		f = a.vw.frame(s, area.W, area.H, a.lk)
		a.drawFrame(area, s, f, &a.vwin)
	}
	if !a.status {
		return
	}
	sections := []tui.BarSection{{Value: filepath.Base(a.viewing), ValueStyle: with(a.th.Text, terminal.AttrBold), Priority: 4}}
	if rows := a.imageRows(); a.viewingRow() >= 0 {
		k := slices.Index(rows, a.viewingRow())
		sections = append(sections, tui.BarSection{Value: fmt.Sprintf("%d/%d", k+1, len(rows)), Priority: 2})
	}
	if s != nil {
		zoom := fmt.Sprintf("%d%%", f.percent(s, a.lk))
		if a.vw.fit {
			zoom = "fit " + zoom
		}
		dims := fmt.Sprintf("%dx%d → %dx%d", s.w, s.h, f.gw, f.gh)
		mode := modeName(a.lk.mode)
		if s.dual != nil {
			dims, mode = fmt.Sprintf("%dx%d cells", s.w, s.h), modeName(s.dual.RenderMode)
		}
		sections = append(sections,
			tui.BarSection{Value: dims, Priority: 1},
			tui.BarSection{Value: zoom, ValueStyle: a.th.Accent, Priority: 3},
			tui.BarSection{Value: mode, Priority: 1},
			tui.BarSection{Value: depthName(a.lk.depth), Priority: 1})
		if f.overflows() {
			sections = append(sections, tui.BarSection{Label: "at ", Value: fmt.Sprintf("%d,%d", max(0, f.ox), max(0, f.oy)), Priority: 0})
		}
	}
	sections = append(sections, tui.BarSection{Label: "? ", Value: "keys", LabelStyle: a.th.Accent, ValueStyle: a.th.Muted, Priority: 2})
	bar.StatusBar(0, sections, tui.BarOpts{Align: tui.BarAlignLeft, Theme: a.th})
}

var (
	browseKeys = [][2]string{
		{"j k ↑ ↓", "move"}, {"l → ↵", "open the folder or image"}, {"h ← ⌫", "the folder above"},
		{"gg G", "first, last"}, {"PgUp PgDn ^U ^D", "a page, half a page"}, {"/", "filter names; Esc clears"},
		{"␣ a u", "mark, mark all, clear marks"}, {"w", "write the marked or the cursor's images"},
		{"s . ~", "sort, hidden files, home folder"}, {"Tab", "list or preview, when only one fits"},
	}
	viewKeys = [][2]string{
		{"h j k l ←↓↑→", "pan; H J K L and ⇧ by 10"}, {"^U ^D PgUp PgDn", "half a screen, a screen"},
		{"g G Home End", "top, bottom, left, right"}, {"+ - 0 f", "zoom in, out, 1:1, fit"},
		{"n ␣ ] / p ⌫ [", "next, previous image"}, {"w", "write this image as shown"},
		{"s", "status bar"}, {"Esc", "back to the folder"},
		{"mouse", "wheel pans, ^wheel zooms, drag pans"},
	}
	lookKeys = [][2]string{
		{"m", "quadrant or background cells"}, {"c", "color: true, 256, 16"},
		{"b", "backdrop: panel, black, white, checker"}, {"? ^L q", "keys, redraw, quit"},
	}
)

func (a *app) renderHelp(root tui.Region) {
	keys := browseKeys
	title := "ascimage: browsing"
	if a.viewing != "" {
		keys, title = viewKeys, "ascimage: viewing"
	}
	keys = append(append([][2]string{}, keys...), lookKeys...)
	box := tui.Center(root, min(64, root.W-2), min(len(keys)+4, root.H-2))
	in := box.Modal(tui.ModalOpts{Title: title, Hint: "any key closes", Border: tui.LineRounded, Theme: a.th})
	ks, vs := a.th.Ink(a.th.Accent, a.th.Raised), a.th.On(a.th.Raised)
	for i, kv := range keys {
		in.KeyValueColumn(i+1, 18, kv[0], kv[1], ks, vs, ' ')
	}
}

// errText is a source's error without its path, which the pane names
func errText(path string, err error) string {
	return strings.TrimPrefix(err.Error(), path+": ")
}

func tailTruncate(s string, w int) string {
	if w < 4 {
		return ""
	}
	if rs := []rune(s); len(rs) > w {
		return "…" + string(rs[len(rs)-w+1:])
	}
	return s
}
