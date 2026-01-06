package main

import (
	"fmt"
	"log"
	"math"
	"net"
	"strings"
	"time"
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

func StatusBar(buf *Buffer, label string, x, y, w uint) {
	n := uint(math.Min(float64(len(label)), float64(w)))
	buf.PutCells(x, y, []rune(label)[:n], tcell.ColorBlack, tcell.ColorWhite)

	for x := uint(len(label)); x < w; x++ {
		buf.PutCell(x, y, ' ', tcell.ColorWhite, tcell.ColorBlack)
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

	if b.width != other.width || b.height != other.height {
		panic("Buffers have different sizes")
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

func (c *ChatLog) Render(buffer *Buffer, boundary Rect) {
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

func (p *Prompt) SyncTerminalCursor(screen tcell.Screen, x, y, w uint) (int, int) {
	if w <= 2 {
		return -1, -1
	}
	w -= 2
	x++

	p.SyncScrollWithCursor(w)
	offset := p.cursor - p.scroll

	// screen.ShowCursor(int(x+offset), int(y))
	return int(x + offset), int(y)
}

func (p *Prompt) Render(buffer *Buffer, x, y, w uint) {
	if w <= 2 {
		return
	}

	wAdjusted := w - 2
	x += 1
	p.SyncScrollWithCursor(wAdjusted)
	begin := p.scroll
	end := min(int(math.Min(float64(p.scroll+wAdjusted), float64(len(p.buffer)))), len(p.buffer))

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
	for _, chr := range text {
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
		p.buffer = removeAt(p.buffer, int(p.cursor))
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
	Authoed  bool
}

func removeAt[T any](s []T, i int) []T {
	return append(s[:i], s[i+1:]...)
}

func NewBuffer(width, height uint) *Buffer {
	cells := make([]Cell, width*height)
	for i := range cells {
		cells[i] = DefaultCell()
	}

	return &Buffer{
		cells:  cells,
		width:  width,
		height: height,
	}
}

func ConnectCommand(client *User, argument string) {
	if client.Stream == nil {
		chuncks := filter(strings.Split(argument, " "), func(s string) bool {
			return s != ""
		})
		if len(chuncks) < 2 {
			ChatError(&client.Chat, "Incorrect usage. Try :connect <ip> <username>")
		}

		conn, err := net.Dial("tcp", fmt.Sprintf("%s:4444", chuncks[0]))
		if err != nil {
			ChatError(&client.Chat, "Could not Connect to %s:4444: %s", chuncks[0], err)
			return
		}

		client.Stream = conn
		client.UserName = chuncks[1]
	} else {
		ChatError(&client.Chat, "You are already connected to a server. Disconnect with :disconnect first")
	}
}

func DisconnectCommand(client *User, argument string) {
	if client.Stream != nil {
		client.Stream = nil
		ChatInfo(&client.Chat, "Disconnected")
	} else {
		ChatInfo(&client.Chat, "You are already disconnected")
	}
}

func QuitCommand(client *User, argument string) {
	client.Quit = true
}

type Command struct {
	Name        string
	Description string
	Signature   string
	Run         func(*User, string)
}

func init() {
	COMMANDS = []Command{
		{
			Name:        "connect",
			Run:         ConnectCommand,
			Description: "Connect to a server by <ip> with authorization <token>",
			Signature:   ":connect <ip> <token>",
		},
		{
			Name:        "disconnect",
			Run:         DisconnectCommand,
			Description: "Disconnect from the server you are currently connected to",
			Signature:   ":disconnect",
		},
		{
			Name:        "quit",
			Run:         QuitCommand,
			Description: "Close the chat",
			Signature:   ":quit",
		},
		{
			Name:        "help",
			Run:         HelpCommand,
			Description: "Print the help",
			Signature:   ":help [command]",
		},
	}
}

var COMMANDS []Command

func HelpCommand(client *User, argument string) {
	name := strings.TrimSpace(argument)
	if name == "" {
		for _, command := range COMMANDS {
			ChatInfo(&client.Chat, "%s - %s", command.Signature, command.Description)
		}
	} else {
		if command := FindCommand(name); command != nil {
			ChatInfo(&client.Chat, "%s", command.Signature)
		} else {
			ChatError(&client.Chat, "Uknown command `:%s`", name)
		}
	}
}

func FindCommand(name string) *Command {
	for _, command := range COMMANDS {
		if command.Name == name {
			return &command
		}
	}

	return nil
}

func ApplyPatchers(screen tcell.Screen, patches []Patch) {
	fgCurr := tcell.ColorWhite
	bgCurr := tcell.ColorBlack
	xPrev := uint(0)
	yPrev := uint(0)

	style := tcell.StyleDefault.Foreground(fgCurr).Background(bgCurr)

	for _, patch := range patches {
		x := patch.x
		y := patch.y
		cell := patch.cell

		if yPrev != y || xPrev+1 != x {
		}

		xPrev = x
		yPrev = y

		if fgCurr != cell.fg {
			fgCurr = cell.fg
			style = style.Foreground(fgCurr)
		}

		if bgCurr != cell.bg {
			bgCurr = cell.bg
			style = style.Background(bgCurr)
		}

		screen.SetContent(int(x), int(y), rune(cell.chr), nil, style)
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
		log.Fatalf("Impossible to create a new Screen: %s", err)
	}

	if err := screen.Init(); err != nil {
		log.Fatalf("Impossible to init the screen: %s", err)
	}

	defer screen.Fini()
	screen.EnablePaste()

	w, h := screen.Size()
	bufCurr := NewBuffer(uint(w), uint(h))
	bufPrev := NewBuffer(uint(w), uint(h))
	client := &User{}
	prompt := &Prompt{}

	ticker := time.NewTicker(time.Millisecond * 16)
	defer ticker.Stop()

	netCh := make(chan []byte)

	HelpCommand(client, "")
	bufPrev.Flush(screen)

	for !client.Quit {
		select {
		case <-ticker.C:
			var pasting bool
			var pasteBuf []rune
			var ev tcell.Event
			if screen.HasPendingEvent() {
				ev = screen.PollEvent()
			}
			switch tev := ev.(type) {
			case *tcell.EventKey:
				switch tev.Key() {
				case tcell.KeyCtrlC:
					client.Quit = true
				case tcell.KeyBackspace:
					prompt.Backspace()
				case tcell.KeyCtrlK:
					prompt.DeleteUntilEnd()
				case tcell.KeyRight:
					prompt.RightChar()
				case tcell.KeyLeft:
					prompt.LeftChar()
				case tcell.KeyTab:
					prefix, _, ok := ParseCommand(prompt.BeforeCursor())
					rest := prompt.AfterCursor()
					if ok {
						for _, command := range COMMANDS {
							if strings.HasPrefix(command.Name, string(prefix)) {
								prompt.Clear()
								prompt.Insert(':')
								prompt.InsertStr(command.Name)
								prompt.InsertStr(string(rest))
								prompt.cursor = uint(len(command.Name) + 1)
							}
						}
					}
				case tcell.KeyEnter:
					name, arg, ok := ParseCommand(prompt.buffer)
					if ok {
						cmd := FindCommand(string(name))
						if cmd != nil {
							cmd.Run(client, string(arg))
						} else {
							client.Chat.Push([]rune(fmt.Sprintf("Uknown command `:%s`", string(name))), tcell.ColorRed)
						}
					} else if client.Stream != nil {
						msg := fmt.Appendf(nil, "%s: %s", client.UserName, string(prompt.buffer))
						_, err = client.Stream.Write(msg)
						if err != nil {
							ChatError(&client.Chat, "Error sending the message: %s", err)
						}
						client.Chat.Push(prompt.buffer, tcell.ColorWhite)
						ChatMsg(&client.Chat, "%s", string(prompt.buffer))
					} else {
						client.Chat.Push([]rune("You are offline. Use :connect to connect to a server"), tcell.ColorBlue)
					}
					prompt.buffer = []rune{}
					prompt.cursor = 0
				default:
					if tev.Key() == tcell.KeyRune {
						if pasting {
							pasteBuf = append(pasteBuf, tev.Rune())
							prompt.InsertStr(string(pasteBuf))
						} else {
							prompt.Insert(tev.Rune())
						}
					}
				}
			case *tcell.EventPaste:
				if tev.Start() {
					pasting = true
					pasteBuf = pasteBuf[:0]
				} else if tev.End() {
					prompt.InsertStr(string(pasteBuf))
					pasting = false
				}
			case *tcell.EventResize:
				w, h = tev.Size()
				bufCurr.Resize(uint(w), uint(h))
				bufPrev.Resize(uint(w), uint(h))
				bufPrev.Flush(screen)
			}
			if client.Stream != nil {

				select {
				case msg := <-netCh:
					if msg == nil {
						client.Stream = nil
						ChatError(&client.Chat, "Conenction Error: %s", err)
					} else {
						ChatMsg(&client.Chat, "%s", msg)
					}
				default:
				}

				go func(conn net.Conn, out chan<- []byte) {
					buf := make([]byte, 64)
					for {
						n, err := conn.Read(buf)
						if err != nil {
							out <- nil
							return
						}
						if n <= 0 {
							ChatInfo(&client.Chat, "Server Closed the Connection")
						}
						out <- buf[:n]
					}
				}(client.Stream, netCh)
			}

			bufCurr.Clear()

			StatusBar(bufCurr, "chat", 0, 0, uint(w))
			client.Chat.Render(bufCurr, Rect{
				0,
				1,
				uint(w),
				uint(h - 3),
			})

			var statusLabel string
			if client.Stream != nil {
				statusLabel = "Status Online"
			} else {
				statusLabel = "Status Offline"
			}

			if h >= 2 {
				if w >= 1 {
					StatusBar(bufCurr, statusLabel, 0, uint(h-2), uint(w))
				}
			}
			if h >= 1 {
				x := uint(1)
				if w >= 1 {
					prompt.Render(bufCurr, x, uint(h-1), uint(w-1))
				}
				bufCurr.PutCell(0, uint(h-1), '-', tcell.ColorWhite, tcell.ColorBlack)
			}

			ApplyPatchers(screen, bufPrev.Diff(*bufCurr))
			if h >= 1 {
				x := uint(1)
				if w >= 1 {
					cx, cy := prompt.SyncTerminalCursor(screen, x, uint(h-1), uint(w-1))
					if cx >= 0 && cy >= 0 {
						screen.ShowCursor(cx, cy)
					}
				}
			}
			// stdou.flush()
			bufCurr, bufPrev = bufPrev, bufCurr
			screen.Show()
			time.Sleep(16 * time.Millisecond)
		}
	}
}
