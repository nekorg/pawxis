# Vaxis

```
It begins with them, but ends with me. Their son, Vaxis
```

## About this fork

pawxis is [pawbar](https://github.com/nekorg/pawbar)'s fork of
[rockorager/vaxis](https://github.com/rockorager/vaxis), tuned for kitty. It
uses kitty features other terminals don't have, and can assume kitty outright.
Other terminals still go through the usual capability detection. The Go module
path is unchanged, so use it through a `replace` directive.

### kitty specific

- **kitty-only mode:** `Options.KittyOnly`, or the `kittyonly` build tag, skips
  capability detection and folds the compatibility branches out of the render
  loop.
- **Graphics:** raw RGBA through shared memory instead of PNG, kitty's replies
  silenced, placements with an explicit z index that can show part of an image,
  matched by key and staged per frame (`Window.Place`), image deletes inside
  the synchronized render, and `DataStrip`, an image read by shaders and updated
  by frame edits.
- **Text sizing (OSC 66):** probes for the scale key, pins the width of
  non-ASCII graphemes, reserves the cells a scaled grapheme covers, and draws,
  moves and erases multicell characters as one unit.
- **Mouse:** detailed mouse reports (mode 5523), giving pixel and high
  resolution scrolling as a `Scroll` event, click counts, held buttons,
  timestamps, and enter and leave. SGR pixel reports outside the window are
  read as negative positions, with `Mouse.Outside`.

### Other changes

- Images are resampled with Catmull-Rom instead of nearest neighbour.
- A writer for control sequences the application sends itself.
- `NewOffscreenWindow`, for testing layout code against a snapshot of the
  staged frame.
- Faster rendering: panes filled a row at a time, ASCII measured without a
  table, cell strings interned.
- The window size comes from the kernel before the terminal, and a resize the
  terminal doesn't report in band is still picked up.
- Asking for a cell outside the screen returns instead of panicking.
- TTY paths are opened with `O_NOCTTY`.

Vaxis is a Terminal User Interface (TUI) library for go. Vaxis supports modern
terminal features, such as styled underlines and graphics. A widgets package is
provided with some useful widgets.

Vaxis is _blazingly_ fast at rendering. It might not be as fast or efficient as
[notcurses](https://notcurses.com/), but significant profiling has been done to
reduce all render bottlenecks while still maintaining the feature-set.

All input parsing is done using a real terminal parser, based on the excellent
state machine by [Paul Flo Williams](https://vt100.net/emu/dec_ansi_parser).
Some modifications have been made to allow for proper SGR parsing (':' separated
sub-parameters)

Vaxis **does not use terminfo**. Support for features is detected through
terminal queries. Vaxis assumes xterm-style escape codes everywhere else.

Contributions are welcome.

## Usage

### Minimal example

```go
package main

import "go.rockorager.dev/vaxis"

func main() {
	vx, err := vaxis.New(vaxis.Options{})
	if err != nil {
		panic(err)
	}
	defer vx.Close()
	for ev := range vx.Events() {
		switch ev := ev.(type) {
		case vaxis.Key:
			switch ev.String() {
			case "Ctrl+c":
				return
			}
		}
		win := vx.Window()
		win.Clear()
		win.Print(vaxis.Segment{Text: "Hello, World!"})
		vx.Render()
	}
}
```

### Primary-screen live region

By default Vaxis enters the alternate screen. For applications that should leave
output in the shell scrollback, create Vaxis with `PrimaryScreen`. In this mode
`Window` is the live region, and `Append`, `AppendString`, or `AppendWriter`
queue output to be written before that live region on the next `Render`.

```go
vx, err := vaxis.New(vaxis.Options{
	PrimaryScreen: &vaxis.PrimaryScreenOptions{RegionHeight: 1},
})
if err != nil {
	panic(err)
}
defer vx.Close()

vx.AppendString("command output\n")
win := vx.Window()
win.Clear()
win.Print(vaxis.Segment{Text: "status: running"})
vx.Render()
```

The primary screen is owned by the terminal, so existing shell scrollback may
reflow on resize. Vaxis repaints the live region after resize, but appended
content remains normal terminal output.
Vaxis leaves the final frame in place on `Close`; set `ClearOnExit` to erase the
live region instead.

Kitty images drawn with `PixelImage` move with the live region. Vaxis removes
them on `Suspend` and `Close`, even when the final frame's text stays.

The `ui` package can use the same mode. `WithDynamicPrimaryScreen` measures the
root widget and resizes the live region to the widget's preferred height each
frame:

```go
err := ui.Run(root, ui.WithDynamicPrimaryScreen())
```

`EventContext.AppendText` and `AppendTextLn` append styled inline `TextSpan`
values without doing widget layout, so the terminal can still wrap and reflow
the text naturally.
`EventContext.AppendWidget` can append a one-time rendered widget snapshot. It
is useful for tables, status records, and other fixed layouts, but wrapped text
is converted to hard line breaks at the current terminal width. Use
`AppendString`, `AppendWriter`, `AppendText`, or `AppendTextLn` for prose or
logs that should reflow naturally in terminal scrollback.

## Support

Questions are welcome in #vaxis on libera.chat, or on the [mailing list](mailto:~rockorager/vaxis@lists.sr.ht).

Issues can be reported on the [tracker](https://todo.sr.ht/~rockorager/vaxis).
