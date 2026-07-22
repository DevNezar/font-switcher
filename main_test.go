package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanFontName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"latarcyrheb-sun32.psfu.gz", "latarcyrheb-sun32"},
		{"solar24x32.psf.gz", "solar24x32"},
		{"LatGrkCyr-12x22.gz", "LatGrkCyr-12x22"},
		{"sun12x22", "sun12x22"},
		{"cp1250.psfu", "cp1250"},
		{"aply16.psf", "aply16"},
		{"arm8.fnt.gz", "arm8"},
		{"test.fnt", "test"},
	}

	for _, tt := range tests {
		actual := cleanFontName(tt.input)
		if actual != tt.expected {
			t.Errorf("cleanFontName(%q) = %q; expected %q", tt.input, actual, tt.expected)
		}
	}
}

func TestCategorizeFont(t *testing.T) {
	tests := []struct {
		fontName string
		expected Group
	}{
		{"latarcyrheb-sun32", GroupFancy},
		{"Uni2-Terminus16", GroupModern},
		{"lat0-16", GroupModern},
		{"default8x16", GroupPixelated},
		{"sun12x22", GroupPixelated},
		{"cp850-8x16", GroupPixelated},
		{"alt-8x8", GroupPixelated},
		{"solar24x32", GroupPixelated},
		{"LatGrkCyr-12x22", GroupFancy},
		{"aply16", GroupFancy},
	}

	for _, tt := range tests {
		actual := categorizeFont(tt.fontName)
		if actual != tt.expected {
			t.Errorf("categorizeFont(%q) = %v; expected %v", tt.fontName, actual, tt.expected)
		}
	}
}

func TestUpdateVconsoleConfPath(t *testing.T) {
	// Create temporary directory for test config file
	tempDir, err := os.MkdirTemp("", "vconsole-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	confPath := filepath.Join(tempDir, "vconsole.conf")

	// Case 1: File does not exist yet
	err = updateVconsoleConfPath(confPath, "my-test-font")
	if err != nil {
		t.Fatalf("Failed to write new config: %v", err)
	}

	contentBytes, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatalf("Failed to read config: %v", err)
	}
	content := string(contentBytes)
	if !strings.Contains(content, "FONT=my-test-font") {
		t.Errorf("Expected FONT=my-test-font, got content: %s", content)
	}

	// Case 2: File exists and has other options + FONT already exists
	originalConfig := "KEYMAP=us\nFONT=my-test-font\nXKBLAYOUT=us\n"
	err = os.WriteFile(confPath, []byte(originalConfig), 0644)
	if err != nil {
		t.Fatalf("Failed to set up existing config: %v", err)
	}

	err = updateVconsoleConfPath(confPath, "new-test-font")
	if err != nil {
		t.Fatalf("Failed to update config: %v", err)
	}

	contentBytes, err = os.ReadFile(confPath)
	if err != nil {
		t.Fatalf("Failed to read updated config: %v", err)
	}
	content = string(contentBytes)

	// Check FONT line updated
	if !strings.Contains(content, "FONT=new-test-font") {
		t.Errorf("FONT line was not updated: %s", content)
	}
	// Check KEYMAP and XKBLAYOUT are preserved
	if !strings.Contains(content, "KEYMAP=us") || !strings.Contains(content, "XKBLAYOUT=us") {
		t.Errorf("Other config lines were deleted: %s", content)
	}
}
