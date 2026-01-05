package main

import (
	"fmt"
	"log"
	"math"
	"net"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
)

type Rect struct {
	x, y, w, h uint
}

type Buffer struct {
	cells         []Cell
	width, height uint
}

type Cell struct {
	chr    rune
	bg, fg tcell.Color
}

func DefaultCell() Cell {
	return Cell{
		chr: ' ',
		bg:  tcell.ColorBlack,
		fg:  tcell.ColorWhite,
	}
}

func StatusBar(buf Buffer, label string, x, y, w uint) {
	n := uint(math.Min(float64(len(label)), float64(w)))
	buf.PutCells(x, y, []rune(label)[:n], tcell.ColorBlack, tcell.ColorWhite)

	for x := uint(len(label)); x < w; x++ {
		buf.PutCell(x, y, ' ', tcell.ColorBlack, tcell.ColorWhite)
	}
}

func SanitizeTerminalOutpu(bytes []byte) (string, bool) {
	filtered := make([]byte, 0, len(bytes))
	for _, b := range bytes {
		if b >= 32 {
			filtered = append(filtered, b)
		}
	}

	if utf8.Valid(filtered) {
		return string(filtered), true
	}

	return "", false
}

type ChatItem struct {
	Text  []rune
	Color tcell.Color
}

type ChatLog struct {
	Items []ChatItem
}

func ParseCommand(prompt []rune) ([]rune, []rune, bool) {
	if len(prompt) == 0 || prompt[0] != ':' {
		return nil, nil, false
	}

	prompt = prompt[1:]
	for i, r := range prompt {
		if r == ' ' {
			return prompt[:i], prompt[i+1:], true
		}
	}

	return prompt, []rune{}, true
}

func (b *Buffer) PutCells(x, y uint, chrs []rune, fg, bg tcell.Color) {
	start := y*b.width + x
	for offset, chr := range chrs {
		idx := int(start) + offset
		if idx >= len(b.cells) {
			break
		}

		b.cells[idx] = Cell{
			chr: chr,
			bg:  bg,
			fg:  fg,
		}

	}
}

func (b *Buffer) PutCell(x, y uint, chr rune, fg, bg tcell.Color) {
	idx := y*b.width + x
	if idx < uint(len(b.cells)) {
		b.cells[idx] = Cell{
			chr: chr,
			fg:  fg,
			bg:  bg,
		}
	}
}

func (b *Buffer) Resize(width, height uint) {
	b.cells = make([]Cell, width*height)
	for i := range b.cells {
		b.cells[i] = DefaultCell()
	}
	b.width = width
	b.height = height
}

func cellsEquals(a, b *Cell) bool {
	if a == nil || b == nil {
		return a == b
	}

	return a.chr == b.chr && a.fg == b.fg && a.bg == b.bg
}

func (b *Buffer) Diff(other Buffer) []Patch {
	patches := []Patch{}

	if b.width == other.width && b.height == other.height {
		panic("Everything is equal")
	}
	n := max(len(b.cells), len(other.cells))

	for i := range n {
		a := b.cells[i]
		bc := other.cells[i]

		if !cellsEquals(&a, &bc) {
			x := uint(i) % b.width
			y := uint(i) / b.width
			patches = append(patches, Patch{
				cell: bc,
				x:    x,
				y:    y,
			})
		}
	}

	return patches
}

func (b *Buffer) Clear() {
	for i := range b.cells {
		b.cells[i] = DefaultCell()
	}
}

func (b *Buffer) Flush(screen tcell.Screen) {
	screen.Clear()

	for y := range b.height {
		for x := range b.width {
			idx := y*b.width + x
			if idx >= uint(len(b.cells)) {
				continue
			}

			cell := b.cells[idx]
			style := tcell.StyleDefault.Foreground(cell.fg).Background(cell.bg)
			screen.SetContent(int(x), int(y), rune(cell.chr), nil, style)
		}
	}

	screen.Show()
}

func (c *ChatLog) Push(message []rune, color tcell.Color) {
	c.Items = append(c.Items, ChatItem{
		Text:  message,
		Color: color,
	})
}

func (c *ChatLog) Render(buffer Buffer, boundary Rect) {
	n := len(c.Items)
	var m int
	if int(boundary.h) < n {
		m = n - int(boundary.h)
	} else {
		m = 0
	}

	for dy, item := range c.Items[m:] {
		line := []rune(item.Text)
		end := min(len(line), int(boundary.w))

		buffer.PutCells(boundary.x, boundary.y+uint(dy), line[:end], item.Color, tcell.ColorBlack)
	}
}

func ChatMsg(chat *ChatLog, format string, a ...any) {
	chat.Push([]rune(fmt.Sprintf(format, a...)), tcell.ColorWhite)
}

func ChatError(chat *ChatLog, format string, a ...any) {
	chat.Push([]rune(fmt.Sprintf(format, a...)), tcell.ColorRed)
}

func ChatInfo(chat *ChatLog, format string, a ...any) {
	chat.Push([]rune(fmt.Sprintf(format, a...)), tcell.ColorBlue)
}

type Patch struct {
	cell Cell
	x, y uint
}

type Prompt struct {
	buffer         []rune
	cursor, scroll uint
}

func (p *Prompt) SyncScrollWithCursor(w uint) {
	if p.cursor < p.scroll {
		p.cursor = p.scroll
	}
	if p.scroll+w <= p.cursor {
		p.scroll = p.cursor - w
	}
}

func (p *Prompt) SyncTerminalCursor(screen tcell.Screen, x, y, w uint) {
	if w <= 2 {
		return
	}
	wAdjusted := w - 2
	x += 1

	p.SyncScrollWithCursor(wAdjusted)
	offset := p.cursor - p.scroll

	screen.ShowCursor(int(x+offset), int(y))
}

func (p *Prompt) Render(buffer Buffer, x, y, w uint) {
	if w <= 2 {
		return
	}

	wAdjusted := w - 2
	x += 1
	p.SyncScrollWithCursor(w)
	begin := p.scroll
	end := min(int(math.Min(float64(p.scroll+w), float64(len(p.buffer)))), len(p.buffer))

	window := p.buffer[begin:end]
	buffer.PutCells(x, y, window, tcell.ColorWhite, tcell.ColorBlack)

	if p.scroll > 0 {
		buffer.PutCell(x-1, y, '<', tcell.ColorWhite, tcell.ColorBlack)
	}
	if p.scroll+wAdjusted < uint(len(p.buffer)) {
		buffer.PutCell(x+wAdjusted, y, '>', tcell.ColorWhite, tcell.ColorBlack)
	}
}

func (p *Prompt) Insert(chr rune) {
	if p.cursor > uint(len(p.buffer)) {
		p.cursor = uint(len(p.buffer))
	}

	p.buffer = append(p.buffer[:p.cursor], append([]rune{chr}, p.buffer[p.cursor:]...)...)
	p.cursor++
}

func (p *Prompt) InsertStr(text string) {
	for chr := range text {
		p.Insert(rune(chr))
	}
}

func (p *Prompt) LeftChar() {
	if p.cursor > 0 {
		p.cursor--
	}
}

func (p *Prompt) RightChar() {
	if p.cursor < uint(len(p.buffer)) {
		p.cursor++
	}
}

func (p *Prompt) AtCursor() rune {
	return p.buffer[p.cursor]
}

func (p *Prompt) LeftWord() {
	for p.cursor > 0 && p.AtCursor() == ' ' {
		p.cursor--
	}
	for p.cursor > 0 && p.AtCursor() != ' ' {
		p.cursor--
	}
}

func (p *Prompt) RightWord() {
	for p.cursor < uint(len(p.buffer)) && p.AtCursor() == ' ' {
		p.cursor++
	}
	for p.cursor < uint(len(p.buffer)) && p.AtCursor() != ' ' {
		p.cursor++
	}
}

func (p *Prompt) Backspace() {
	if p.cursor > 0 {
		p.cursor--
		removeAt(p.buffer, int(p.cursor))
	}
}

func (p *Prompt) BeforeCursor() []rune {
	return p.buffer[:p.cursor]
}

func (p *Prompt) AfterCursor() []rune {
	return p.buffer[p.cursor:]
}

func (p *Prompt) Clear() {
	p.buffer = make([]rune, 0)
	p.cursor = 0
}

func (p *Prompt) DeleteUntilEnd() {
	for p.cursor < uint(len(p.buffer)) {
		removeAt(p.buffer, len(p.buffer)-1)
	}
}

type User struct {
	Stream   net.Conn
	UserName string
	Color    tcell.Color
	Chat     ChatLog
	Quit     bool
}

func removeAt[T any](s []T, i int) []T {
	return append(s[:i], s[i+1:]...)
}

func NewBuffer(width, height uint) *Buffer {
	return &Buffer{
		cells:  []Cell{},
		width:  width,
		height: height,
	}
}

func ConnectCommand(client User, argument string) {
	if client.Stream == nil {
		chuncks := filter(strings.Split(argument, " "), func(s string) bool {
			return s != " "
		})
	}
}

func filter[T any](in []T, keep func(T) bool) []T {
	out := make([]T, 0, len(in))
	for _, v := range in {
		if keep(v) {
			out = append(out, v)
		}
	}

	return out
}

func main() {
	screen, err := tcell.NewScreen()
	if err != nil {
		log.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		log.Fatal(err)
	}
	defer screen.Fini()

	screen.Clear()
	screen.SetContent(1, 1, 'H', nil, tcell.StyleDefault)
	screen.Show()

	for {
		ev := screen.PollEvent()
		switch ev.(type) {
		case *tcell.EventKey:
			return
		}
	}
}
