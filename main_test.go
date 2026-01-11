package main

import (
	"strings"
	"testing"
)

func TestTruncateStatusText(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		maxLen   int
		expected string
		checks   []func(*testing.T, string) // Zusätzliche Checks
	}{
		{
			name:     "Text bereits kurz genug",
			input:    "## Titel\n\nKurzer Text\n\nhttps://example.com",
			maxLen:   500,
			expected: "## Titel\n\nKurzer Text\n\nhttps://example.com",
		},
		{
			name:   "Entferne Literatur und Synonyme",
			input:  "## Apfel\n\n**Heimath und Vorkommen:** " + strings.Repeat("Sehr langer Text der viele Zeichen benötigt. ", 15) + "\n\n**Literatur und Synonyme:**\n\n1. Synonym 1\n2. Synonym 2\n\n**Gestalt:** " + strings.Repeat("Beschreibung die auch lang ist. ", 15) + "\n\nhttps://example.com",
			maxLen: 500,
			checks: []func(*testing.T, string){
				func(t *testing.T, result string) {
					if strings.Contains(result, "**Literatur und Synonyme**") || strings.Contains(result, "**Literatur und Synonyme:**") {
						t.Error("Should not contain 'Literatur und Synonyme'")
					}
					if strings.Contains(result, "1. Synonym") {
						t.Error("Should not contain list items from Literatur section")
					}
					// URL sollte immer erhalten bleiben
					if !strings.Contains(result, "https://example.com") {
						t.Error("Should still contain URL")
					}
					if len(result) > 500 {
						t.Errorf("Result length %d exceeds max length 500", len(result))
					}
				},
			},
		},
		{
			name:   "Entferne mehrere Absätze in Reihenfolge",
			input:  "## Apfel\n\n**Heimath:** " + strings.Repeat("Sehr langer Text der viele Zeichen benötigt. ", 20) + "\n\n**Literatur und Synonyme:**\n\n1. Synonym\n\n**Schale:** " + strings.Repeat("Beschreibung die auch sehr lang ist. ", 20) + "\n\n**Stiel:** " + strings.Repeat("Text der ebenfalls lang ist. ", 20) + "\n\n**Kelch:** " + strings.Repeat("Text der auch lang ist. ", 20) + "\n\n**Kernhaus:** " + strings.Repeat("Text der lang ist. ", 20) + "\n\n**Fleisch:** " + strings.Repeat("Text der lang ist. ", 20) + "\n\n**Gestalt:** " + strings.Repeat("Text der lang ist. ", 20) + "\n\nhttps://example.com",
			maxLen: 500,
			checks: []func(*testing.T, string){
				func(t *testing.T, result string) {
					// Sollte Literatur, Schale, Stiel, Kelch, Kernhaus, Fleisch entfernen
					if strings.Contains(result, "**Literatur und Synonyme**") || strings.Contains(result, "**Literatur und Synonyme:**") {
						t.Error("Should not contain 'Literatur und Synonyme'")
					}
					if strings.Contains(result, "**Schale:**") {
						t.Error("Should not contain 'Schale'")
					}
					if strings.Contains(result, "**Stiel:**") {
						t.Error("Should not contain 'Stiel'")
					}
					if strings.Contains(result, "**Kelch:**") {
						t.Error("Should not contain 'Kelch'")
					}
					if strings.Contains(result, "**Kernhaus:**") {
						t.Error("Should not contain 'Kernhaus'")
					}
					if strings.Contains(result, "**Fleisch:**") {
						t.Error("Should not contain 'Fleisch'")
					}
					// URL sollte immer erhalten bleiben
					if !strings.Contains(result, "https://example.com") {
						t.Error("Should still contain URL")
					}
					if len(result) > 500 {
						t.Errorf("Result length %d exceeds max length 500", len(result))
					}
				},
			},
		},
		{
			name:   "Entferne Absätze vom Ende wenn immer noch zu lang",
			input:  "## Sehr langer Titel\n\n**Heimath und Vorkommen:** " + strings.Repeat("Sehr langer Text. ", 50) + "\n\n**Reife und Nutzung:** " + strings.Repeat("Text. ", 30) + "\n\n**Eigenschaften:** " + strings.Repeat("Text. ", 30) + "\n\nhttps://example.com/very/long/url/path",
			maxLen: 500,
			checks: []func(*testing.T, string){
				func(t *testing.T, result string) {
					if len(result) > 500 {
						t.Errorf("Result length %d exceeds max length 500", len(result))
					}
					if !strings.Contains(result, "https://example.com") {
						t.Error("Should still contain URL")
					}
					if !strings.Contains(result, "## Sehr langer Titel") {
						t.Error("Should still contain title")
					}
				},
			},
		},
		{
			name:     "Leerer Text",
			input:    "",
			maxLen:   500,
			expected: "",
		},
		{
			name:     "Nur URL",
			input:    "https://example.com",
			maxLen:   500,
			expected: "https://example.com",
		},
		{
			name:   "Text mit Liste nach Literatur",
			input:  "## Apfel\n\n" + strings.Repeat("Langer Text der viele Zeichen hat. ", 15) + "\n\n**Literatur und Synonyme:**\n\n1. Pigeonartige Reinette\n2. Pigeonartige Reinette\n3. Pigeonartige Reinette\n\n**Gestalt:** " + strings.Repeat("Text der auch lang ist. ", 15) + "\n\nhttps://example.com",
			maxLen: 500,
			checks: []func(*testing.T, string){
				func(t *testing.T, result string) {
					if strings.Contains(result, "**Literatur und Synonyme**") || strings.Contains(result, "**Literatur und Synonyme:**") {
						t.Error("Should not contain 'Literatur und Synonyme'")
					}
					if strings.Contains(result, "1. Pigeonartige") || strings.Contains(result, "2. Pigeonartige") || strings.Contains(result, "3. Pigeonartige") {
						t.Error("Should not contain list items")
					}
					// URL sollte immer erhalten bleiben
					if !strings.Contains(result, "https://example.com") {
						t.Error("Should still contain URL")
					}
					if len(result) > 500 {
						t.Errorf("Result length %d exceeds max length 500", len(result))
					}
				},
			},
		},
		{
			name:   "Marker mit und ohne Doppelpunkt",
			input:  "## Apfel\n\n" + strings.Repeat("Langer Text. ", 30) + "\n\n**Literatur und Synonyme**\n\n1. Item\n\n**Schale**\n\n" + strings.Repeat("Text. ", 20) + "\n\nhttps://example.com",
			maxLen: 500,
			checks: []func(*testing.T, string){
				func(t *testing.T, result string) {
					if strings.Contains(result, "**Literatur und Synonyme**") {
						t.Error("Should not contain 'Literatur und Synonyme' (without colon)")
					}
					if strings.Contains(result, "**Schale**") {
						t.Error("Should not contain 'Schale' (without colon)")
					}
					if len(result) > 500 {
						t.Errorf("Result length %d exceeds max length 500", len(result))
					}
				},
			},
		},
		{
			name:   "Sehr langer Text - alle Absätze entfernt außer Titel und URL",
			input:  "## Apfel\n\n**Heimath:** " + strings.Repeat("Sehr langer Text. ", 100) + "\n\n**Literatur und Synonyme:**\n\n1. Item\n\n**Schale:** " + strings.Repeat("Text. ", 50) + "\n\n**Stiel:** " + strings.Repeat("Text. ", 50) + "\n\n**Kelch:** " + strings.Repeat("Text. ", 50) + "\n\n**Kernhaus:** " + strings.Repeat("Text. ", 50) + "\n\n**Fleisch:** " + strings.Repeat("Text. ", 50) + "\n\n**Gestalt:** " + strings.Repeat("Text. ", 50) + "\n\nhttps://example.com",
			maxLen: 500,
			checks: []func(*testing.T, string){
				func(t *testing.T, result string) {
					if len(result) > 500 {
						t.Errorf("Result length %d exceeds max length 500", len(result))
					}
					if !strings.Contains(result, "## Apfel") {
						t.Error("Should still contain title")
					}
					if !strings.Contains(result, "https://example.com") {
						t.Error("Should still contain URL")
					}
				},
			},
		},
		{
			name:   "Text ohne URL",
			input:  "## Apfel\n\n**Heimath:** Text.\n\n**Literatur und Synonyme:**\n\n1. Item\n\n**Gestalt:** Text.",
			maxLen: 500,
			checks: []func(*testing.T, string){
				func(t *testing.T, result string) {
					if len(result) > 500 {
						t.Errorf("Result length %d exceeds max length 500", len(result))
					}
				},
			},
		},
		{
			name:   "Nur Titel und URL",
			input:  "## Sehr langer Titel der alleine schon sehr viel Platz einnimmt\n\nhttps://example.com/very/long/url/path/that/takes/up/space",
			maxLen: 500,
			checks: []func(*testing.T, string){
				func(t *testing.T, result string) {
					if len(result) > 500 {
						t.Errorf("Result length %d exceeds max length 500", len(result))
					}
					if !strings.Contains(result, "## Sehr langer Titel") {
						t.Error("Should still contain title")
					}
					if !strings.Contains(result, "https://example.com") {
						t.Error("Should still contain URL")
					}
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := truncateStatusText(tt.input, tt.maxLen)

			if tt.expected != "" {
				if result != tt.expected {
					t.Errorf("truncateStatusText() = %q, want %q", result, tt.expected)
				}
			}

			// Führe zusätzliche Checks aus
			for _, check := range tt.checks {
				check(t, result)
			}

			// Allgemeiner Check: Ergebnis sollte nie länger als maxLen sein
			if len(result) > tt.maxLen {
				t.Errorf("Result length %d exceeds max length %d", len(result), tt.maxLen)
			}
		})
	}
}
