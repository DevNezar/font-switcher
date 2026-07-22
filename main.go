package main

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/term"
)

type FontItem struct {
	Name string
}

type Group string

const (
	GroupFavorites Group = "favorites"
	GroupFancy     Group = "fancy"
	GroupOld       Group = "old"
	GroupPixelated Group = "pixelated"
	GroupModern    Group = "modern"
)

var groupsList = []Group{GroupFavorites, GroupFancy, GroupOld, GroupPixelated, GroupModern}
const FavsFilePath = "/etc/font-switcher-favs.txt"

func categorizeFont(name string) Group {
	nameLower := strings.ToLower(name)

	// Fancy: contains non-latin scripts or complex symbols/multilingual
	if strings.Contains(nameLower, "grk") ||
		strings.Contains(nameLower, "cyr") ||
		strings.Contains(nameLower, "arab") ||
		strings.Contains(nameLower, "heb") ||
		strings.Contains(nameLower, "viet") ||
		strings.Contains(nameLower, "thai") ||
		strings.Contains(nameLower, "el") ||
		strings.Contains(nameLower, "aply") ||
		strings.Contains(nameLower, "sunt") {
		return GroupFancy
	}

	// Pixelated: explicit dimensions, cp/ibm retro encodings, solar, alt, etc.
	if strings.Contains(nameLower, "8x") ||
		strings.Contains(nameLower, "12x") ||
		strings.Contains(nameLower, "14x") ||
		strings.Contains(nameLower, "16x") ||
		strings.Contains(nameLower, "solar") ||
		strings.Contains(nameLower, "alt") ||
		strings.Contains(nameLower, "cyber") ||
		strings.Contains(nameLower, "vga") {
		return GroupPixelated
	}

	// Modern: Latarcyrheb, Uni, Lat, etc.
	if strings.Contains(nameLower, "latar") ||
		strings.Contains(nameLower, "uni") ||
		strings.Contains(nameLower, "lat") ||
		strings.Contains(nameLower, "ter-") ||
		strings.Contains(nameLower, "eir") {
		return GroupModern
	}

	// Old: legacy, standard cp's, iso's
	if strings.Contains(nameLower, "cp") ||
		strings.Contains(nameLower, "iso") ||
		strings.Contains(nameLower, "dec") ||
		strings.Contains(nameLower, "sun") ||
		strings.Contains(nameLower, "std") ||
		strings.Contains(nameLower, "default") {
		return GroupOld
	}

	// Fallback based on typical characteristics
	if len(nameLower) <= 8 {
		return GroupOld
	}
	return GroupModern
}

func main() {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Println("Error: Stdin is not a terminal. This interactive tool must be run in a terminal/TTY.")
		os.Exit(1)
	}

	// 1. Get original font at startup
	originalFont := readDefaultFont()
	if originalFont == "" {
		originalFont = "latarcyrheb-sun32" // Safe fallback
	}

	// 2. Load favorites from disk
	favorites := loadFavorites()

	// 3. Discover and group all fonts
	groupedFonts, err := discoverAndGroupFonts(favorites)
	if err != nil {
		fmt.Printf("Warning: Failed to discover fonts: %v\n", err)
	}

	// 4. Enter Alternate Screen Buffer & Raw Mode
	fmt.Print("\x1b[?1049h\x1b[H\x1b[2J\x1b[?25l")

	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		fmt.Print("\x1b[?1049l\x1b[?25h")
		fmt.Printf("Error entering raw terminal mode: %v\n", err)
		os.Exit(1)
	}

	// State variables
	currentGroupIdx := 0
	selectedIndex := 0
	scrollOffset := 0
	statusMsg := ""
	searchQuery := ""
	lastAppliedFont := ""

	// Confirmation state
	isConfirmingSave := false
	fontToSave := ""

	// Function to restore original font on cancellation
	restoreOriginal := func() {
		_ = term.Restore(int(os.Stdin.Fd()), oldState)
		fmt.Print("\x1b[?1049l\x1b[?25h")
		fmt.Printf("Restoring original font: %s...\n", originalFont)
		_ = runSetfont(originalFont)
	}

	// Start a single keyboard input reader goroutine
	inputChan := make(chan []byte, 20)
	go func() {
		b := make([]byte, 16)
		for {
			n, err := os.Stdin.Read(b)
			if err != nil {
				return
			}
			copied := make([]byte, n)
			copy(copied, b[:n])
			inputChan <- copied
		}
	}()

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	// Make sure we restore screen and cursor on exit
	defer func() {
		_ = term.Restore(int(os.Stdin.Fd()), oldState)
		fmt.Print("\x1b[?1049l\x1b[?25h")
	}()

	for {
		group := groupsList[currentGroupIdx]
		fonts := groupedFonts[group]

		// Filter fonts in the current group
		var filtered []FontItem
		for _, f := range fonts {
			if searchQuery == "" || strings.Contains(strings.ToLower(f.Name), strings.ToLower(searchQuery)) {
				filtered = append(filtered, f)
			}
		}

		// Keep index bounds
		if len(filtered) == 0 {
			selectedIndex = -1
		} else {
			if selectedIndex >= len(filtered) {
				selectedIndex = len(filtered) - 1
			}
			if selectedIndex < 0 {
				selectedIndex = 0
			}
		}

		// Calculate dynamically scaling sizes
		width, height, err := term.GetSize(int(os.Stdin.Fd()))
		if err != nil || width <= 0 || height <= 0 {
			width, height = 80, 24
		}
		reservedRows := 10
		viewportHeight := height - reservedRows
		if viewportHeight < 3 {
			viewportHeight = 3
		}

		if selectedIndex >= 0 {
			if selectedIndex < scrollOffset {
				scrollOffset = selectedIndex
			}
			if selectedIndex >= scrollOffset+viewportHeight {
				scrollOffset = selectedIndex - viewportHeight + 1
			}
		}

		// Render UI
		fmt.Print("\x1b[H\x1b[2J") // Clear alternate screen

		// Top Separator
		separator := strings.Repeat("=", width)
		fmt.Printf("\r\x1b[1;36m%s\x1b[0m\n", separator)

		// Centered Title
		title := "TTY Interactive Font Selector"
		titlePadding := (width - len(title)) / 2
		if titlePadding < 0 {
			titlePadding = 0
		}
		fmt.Printf("\r%s\x1b[1;37m%s\x1b[0m\n", strings.Repeat(" ", titlePadding), title)
		fmt.Printf("\r\x1b[1;36m%s\x1b[0m\n", separator)

		// Tab Bar (Groups) - Centered
		var tabStr strings.Builder
		for idx, g := range groupsList {
			label := " " + strings.ToUpper(string(g)) + " "
			if idx == currentGroupIdx {
				tabStr.WriteString(fmt.Sprintf("\x1b[1;32;7m%s\x1b[0m  ", label))
			} else {
				tabStr.WriteString(fmt.Sprintf("\x1b[1;30;47m%s\x1b[0m  ", label))
			}
		}
		visualTabLen := 0
		for _, g := range groupsList {
			visualTabLen += len(g) + 4
		}
		tabPadding := (width - visualTabLen) / 2
		if tabPadding < 0 {
			tabPadding = 0
		}
		fmt.Printf("\r%s%s\n", strings.Repeat(" ", tabPadding), tabStr.String())
		
		subSep := strings.Repeat("-", width)
		fmt.Printf("\r\x1b[1;36m%s\x1b[0m\n", subSep)

		// Search / Filter / Navigation Info or Save Confirmation Prompt
		if isConfirmingSave {
			fmt.Printf("\r\x1b[1;33mSave '%s' permanently to /etc/vconsole.conf? [y]es / [n]o\x1b[0m\n", fontToSave)
			fmt.Print("\r\x1b[1;32mPress 'y' to confirm persistent save, or 'n' to skip.\x1b[0m\n")
		} else {
			fmt.Printf("\rSearch (type to filter): \x1b[1;32m%s\x1b[0m\u2588\n", searchQuery)
			fmt.Print("\r\x1b[0mUse \x1b[1;33mLeft/Right\x1b[0m to switch groups, \x1b[1;33mUp/Down\x1b[0m to preview.\n")
			fmt.Print("\rPress \x1b[1;33m'f'\x1b[0m to toggle Favorite. \x1b[1;32mEnter\x1b[0m to select. \x1b[1;31mEsc\x1b[0m to cancel.\n")
		}
		fmt.Printf("\r\x1b[1;36m%s\x1b[0m\n", subSep)

		// Font List Viewport
		if len(filtered) == 0 {
			fmt.Print("\r  \x1b[1;31mNo matching fonts found in this category.\x1b[0m\n")
		} else {
			for i := 0; i < viewportHeight; i++ {
				idx := scrollOffset + i
				if idx >= len(filtered) {
					break
				}
				item := filtered[idx]
				prefix := "   "
				color := "\x1b[0m"
				if idx == selectedIndex {
					prefix = " \x1b[1;32m\u27a4 \x1b[0m"
					color = "\x1b[1;32;7m" // inverted green
				}
				
				favIndicator := ""
				if favorites[item.Name] {
					favIndicator = " [★]"
				}

				displayName := item.Name + favIndicator

				// Fill the row to look clean and premium
				fmt.Printf("\r%s%s %-*s%s\x1b[0m\n", prefix, color, width-6, displayName, "\x1b[0m")
			}
		}

		// Pad space to keep screen stable
		actualLines := len(filtered) - scrollOffset
		if actualLines < 0 {
			actualLines = 0
		}
		if actualLines < viewportHeight {
			for i := 0; i < viewportHeight-actualLines; i++ {
				fmt.Print("\r\n")
			}
		}

		// Footer Status
		fmt.Printf("\r\x1b[1;36m%s\x1b[0m\n", subSep)
		if statusMsg != "" {
			fmt.Printf("\rStatus: %s\n", statusMsg)
		} else {
			fmt.Print("\r\n")
		}

		// Apply hovered font immediately (only if not confirming save)
		if !isConfirmingSave && selectedIndex >= 0 && selectedIndex < len(filtered) {
			currentFont := filtered[selectedIndex].Name
			if currentFont != lastAppliedFont {
				err := runSetfont(currentFont)
				if err != nil {
					statusMsg = fmt.Sprintf("\x1b[1;31mFailed to apply %s: %v\x1b[0m", currentFont, err)
				} else {
					statusMsg = fmt.Sprintf("\x1b[1;32mApplied %s successfully\x1b[0m", currentFont)
					lastAppliedFont = currentFont
				}
			}
		}

		// Read key input
		var inputBytes []byte
		gotInput := false

		select {
		case inputBytes = <-inputChan:
			gotInput = true
		case <-ticker.C:
			// Refresh
		}

		if gotInput {
			if len(inputBytes) == 1 {
				char := inputBytes[0]
				
				// If we are in the confirmation stage, we only intercept y/n/Esc
				if isConfirmingSave {
					if char == 'y' || char == 'Y' {
						_ = term.Restore(int(os.Stdin.Fd()), oldState)
						fmt.Print("\x1b[?1049l\x1b[?25h") // Pop back
						
						err := updateVconsoleConf(fontToSave)
						if err != nil {
							fmt.Printf("\nError writing to /etc/vconsole.conf: %v\n", err)
						} else {
							fmt.Printf("\nPersistent font updated to %s in /etc/vconsole.conf successfully!\n", fontToSave)
							fmt.Println("Note: On Arch Linux, remember to run 'sudo mkinitcpio -P' to rebuild your initramfs so it loads at boot.")
						}
						return
					}
					if char == 'n' || char == 'N' || char == 27 {
						_ = term.Restore(int(os.Stdin.Fd()), oldState)
						fmt.Print("\x1b[?1049l\x1b[?25h") // Pop back
						fmt.Printf("\nFont %s applied for this session only.\n", fontToSave)
						return
					}
					continue
				}

				if char == 3 { // Ctrl+C
					restoreOriginal()
					return
				}
				if char == 27 { // Esc
					restoreOriginal()
					return
				}
				if char == 13 || char == 10 { // Enter
					if selectedIndex >= 0 && selectedIndex < len(filtered) {
						fontToSave = filtered[selectedIndex].Name
						isConfirmingSave = true
						statusMsg = "Waiting for save confirmation..."
						continue
					}
				}
				if char == 'q' || char == 'Q' {
					restoreOriginal()
					return
				}
				if char == 'f' || char == 'F' {
					// Toggle favorite
					if selectedIndex >= 0 && selectedIndex < len(filtered) {
						fontName := filtered[selectedIndex].Name
						if favorites[fontName] {
							delete(favorites, fontName)
						} else {
							favorites[fontName] = true
						}
						err := saveFavorites(favorites)
						if err != nil {
							statusMsg = fmt.Sprintf("\x1b[1;31mFailed to save Favorites: %v\x1b[0m", err)
						} else {
							if favorites[fontName] {
								statusMsg = fmt.Sprintf("\x1b[1;32mAdded %s to Favorites\x1b[0m", fontName)
							} else {
								statusMsg = fmt.Sprintf("\x1b[1;33mRemoved %s from Favorites\x1b[0m", fontName)
							}
						}

						// Re-populate grouped fonts to refresh lists in real time
						newGroupedFonts, groupErr := discoverAndGroupFonts(favorites)
						if groupErr == nil {
							groupedFonts = newGroupedFonts
						}
					}
				} else if char == 127 || char == 8 { // Backspace
					if len(searchQuery) > 0 {
						searchQuery = searchQuery[:len(searchQuery)-1]
						selectedIndex = 0
						scrollOffset = 0
					}
				} else if char >= 32 && char <= 126 {
					searchQuery += string(char)
					selectedIndex = 0
					scrollOffset = 0
				}
			} else if len(inputBytes) >= 3 && inputBytes[0] == 27 && inputBytes[1] == 91 {
				// Arrow keys are ignored if we are in save confirmation mode
				if isConfirmingSave {
					continue
				}

				switch inputBytes[2] {
				case 65: // Up Arrow
					if selectedIndex > 0 {
						selectedIndex--
					}
				case 66: // Down Arrow
					if selectedIndex < len(filtered)-1 {
						selectedIndex++
					}
				case 68: // Left Arrow -> previous group
					currentGroupIdx = (currentGroupIdx - 1 + len(groupsList)) % len(groupsList)
					selectedIndex = 0
					scrollOffset = 0
				case 67: // Right Arrow -> next group
					currentGroupIdx = (currentGroupIdx + 1) % len(groupsList)
					selectedIndex = 0
					scrollOffset = 0
				}
			}
		}
	}
}

func discoverAndGroupFonts(favorites map[string]bool) (map[Group][]FontItem, error) {
	dir := "/usr/share/kbd/consolefonts"
	grouped := make(map[Group][]FontItem)
	for _, g := range groupsList {
		grouped[g] = []FontItem{}
	}

	visited := make(map[string]bool)

	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		clean := cleanFontName(name)
		if clean == "" || strings.HasPrefix(clean, "README") {
			return nil
		}
		lower := strings.ToLower(clean)
		if !visited[lower] {
			visited[lower] = true
			group := categorizeFont(clean)
			grouped[group] = append(grouped[group], FontItem{Name: clean})
		}
		return nil
	})

	// Add favorites to their own group
	for name := range favorites {
		grouped[GroupFavorites] = append(grouped[GroupFavorites], FontItem{Name: name})
	}

	// Sort alphabetically in each group
	for _, g := range groupsList {
		sort.Slice(grouped[g], func(i, j int) bool {
			return strings.ToLower(grouped[g][i].Name) < strings.ToLower(grouped[g][j].Name)
		})
	}

	return grouped, nil
}

func cleanFontName(filename string) string {
	name := filename
	suffixes := []string{".psfu.gz", ".psf.gz", ".fnt.gz", ".gz", ".psfu", ".psf", ".fnt"}
	for _, s := range suffixes {
		if strings.HasSuffix(name, s) {
			name = strings.TrimSuffix(name, s)
			break
		}
	}
	return name
}

func runSetfont(fontName string) error {
	cmd := exec.Command("setfont", fontName)
	return cmd.Run()
}

func readDefaultFont() string {
	file, err := os.Open("/etc/vconsole.conf")
	if err != nil {
		return ""
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "FONT=") {
			font := strings.TrimPrefix(line, "FONT=")
			font = strings.Trim(font, "\"'")
			return font
		}
	}
	return ""
}

func loadFavorites() map[string]bool {
	favs := make(map[string]bool)
	file, err := os.Open(FavsFilePath)
	if err != nil {
		return favs
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			favs[line] = true
		}
	}
	return favs
}

func saveFavorites(favs map[string]bool) error {
	var lines []string
	for f := range favs {
		lines = append(lines, f)
	}
	sort.Strings(lines)
	return os.WriteFile(FavsFilePath, []byte(strings.Join(lines, "\n")+"\n"), 0644)
}

func updateVconsoleConf(fontName string) error {
	return updateVconsoleConfPath("/etc/vconsole.conf", fontName)
}

func updateVconsoleConfPath(path string, fontName string) error {
	var lines []string
	found := false
	file, err := os.Open(path)
	if err == nil {
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "FONT=") {
				lines = append(lines, fmt.Sprintf("FONT=%s", fontName))
				found = true
			} else {
				lines = append(lines, line)
			}
		}
		file.Close()
	}

	if !found {
		lines = append(lines, fmt.Sprintf("FONT=%s", fontName))
	}

	content := strings.Join(lines, "\n") + "\n"
	return os.WriteFile(path, []byte(content), 0644)
}
