# TTY Font Switcher (Go CLI)

An interactive, user-friendly terminal utility written in Go for selecting, previewing, and persisting console fonts in Linux TTY environments. Optimized for modern, high-DPI displays.

## Features

- **Interactive UI**: Fully scrollable interface with dynamic layout scaling that fits any screen size (tested on 1080p high-DPI screens).
- **Instant Preview**: Hovering over any font automatically applies it immediately to the TTY session so you can see how it looks.
- **Categorization**: Discovered fonts are automatically organized into five semantic tabs:
  - `FAVORITES`: Your hand-picked fonts.
  - `FANCY`: Non-Latin, multilingual, or decorative scripts (Greek, Cyrillic, Hebrew, Arabic, etc.).
  - `OLD`: Legacy IBM PC, standard code-pages, and classic DEC terminal formats.
  - `PIXELATED`: Retro grid-based font styles (e.g. `8x16`, `8x8`).
  - `MODERN`: Highly readable Unicode standard fonts (like Terminus or Latarcyrheb).
- **Persistent Favorites**: Save your favorite fonts to a file (`/etc/font-switcher-favs.txt`) that persists across reboots.
- **Clean Restorations**: Exiting the tool via **Esc**, **Q**, or **Ctrl+C** immediately restores your console's original font.
- **Safe Persistence**: Updates `/etc/vconsole.conf` safely by replacing only the `FONT=` line without wiping out other system configurations (like keymaps or keyboard layouts).

## Key Bindings

| Key | Action |
| --- | --- |
| **Up / Down Arrows** | Scroll through the fonts in the current category |
| **Left / Right Arrows** | Switch between font categories / tabs |
| **`f` / `F`** | Add or remove the highlighted font to/from Favorites |
| **Type Characters** | Instantly search and filter fonts in the active category |
| **Backspace** | Delete search characters |
| **Enter** | Select font and open the prompt to save persistently |
| **Esc / `q` / Ctrl+C** | Quit the program and restore your original font |

## Installation & Running

### Requirements
- A real Linux TTY terminal (e.g., `Ctrl+Alt+F3`).
- Go compiler (if compiling from source).

### Run from Source
1. Compile the Go binary:
   ```bash
   go build -o font-switcher
   ```
2. Run with root privileges (required to apply and configure console fonts):
   ```bash
   sudo ./font-switcher
   ```

### Arch Linux Persistence Note
On systemd/Arch Linux, console fonts are loaded early during the initramfs stage. To ensure your saved font is loaded at boot time, make sure the `consolefont` hook is present in `/etc/mkinitcpio.conf` and rebuild your initramfs:
```bash
sudo mkinitcpio -P
```

## Running Tests
Run the unit test suite:
```bash
go test -v ./...
```
