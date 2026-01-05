package main

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestCleanTitle(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Titel mit ** und ††",
			input:    "Muscat Reinette. ** †† Winter.",
			expected: "Muscat Reinette",
		},
		{
			name:     "Titel mit Referenz",
			input:    "Röthliche Reinette ** †† Winter",
			expected: "Röthliche Reinette",
		},
		{
			name:     "Titel mit Diel Referenz",
			input:    "Grüner Fürstenapfel. Diel VII. 1; Luc. XV. 1. b; Hogg. III. 1. A. †† Jan., Sommer.",
			expected: "Grüner Fürstenapfel",
		},
		{
			name:     "Einfacher Titel",
			input:    "Alter Nonpareil.",
			expected: "Alter Nonpareil",
		},
		{
			name:     "Titel mit nur Punkt",
			input:    "Apfel.",
			expected: "Apfel",
		},
		{
			name:     "Titel mit Winter",
			input:    "Muscat Reinette. ** †† Winter.",
			expected: "Muscat Reinette",
		},
		{
			name:     "Titel mit mehrzeiligem Text",
			input:    "Muscat\nReinette.\n\n**\n†† Winter.",
			expected: "Muscat Reinette",
		},
		{
			name:     "Titel mit HTML-Format",
			input:    `<p align="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">** †† Winter.</font></p>`,
			expected: "",
		},
		{
			name:     "Titel mit HTML und Text davor",
			input:    `Muscat Reinette. <p align="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">** †† Winter.</font></p>`,
			expected: "Muscat Reinette",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := cleanTitle(tt.input)
			if result != tt.expected {
				t.Errorf("cleanTitle(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestExtractTitleFromHTML(t *testing.T) {
	htmlInput := `<p ALIGN="CENTER" style="text-indent: 0; line-height: 200%; margin: 0"><font SIZE="6">Geflammter
weisser Cardinal.</font></p>

<p ALIGN="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">Diel
III. 2; Luc. VI. 2. a; Hogg. III. 1. B.</font></p>
<p ALIGN="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">*
†† Winter.</font></p>
<div align="center">
  <center>
  <table border="2" width="85%" height="24" bordercolordark="#CCFFCC" bordercolorlight="#CCFFCC" bordercolor="#CCFFCC" cellspacing="1">
    <tr>
      <td width="25%" height="24" align="center">
      <b>
      <a href="../Hauptmen.htm">
      HAUPTMENU</a></b>
      <td width="25%" height="24" align="center">
      <b>
      <a href="../Strtbest/SortAlf.htm">
      SORTENVERZEICHNIS</a></b>
      <td width="25%" height="24" align="center">
      <a href="Ae006.htm"><b>VORIGE</b></a>
      <td width="25%" height="24" align="center">
        <p align="center"><a href="../Aepf1/Ae008.htm"><b>NÄCHSTE</b></a></td>
    </tr>
  </table>
  </center>
</div>`

	doc, err := html.Parse(strings.NewReader(htmlInput))
	if err != nil {
		t.Fatalf("Failed to parse HTML: %v", err)
	}

	result := extractTitle(doc)
	expected := "Geflammter weisser Cardinal"

	if result != expected {
		t.Errorf("extractTitle() = %q, want %q", result, expected)
		t.Logf("Actual result contains newlines: %v", strings.Contains(result, "\n"))
		t.Logf("Actual result bytes: %v", []byte(result))
	}

	// Prüfe auch, dass keine Newlines im Ergebnis sind
	if strings.Contains(result, "\n") {
		t.Errorf("extractTitle() contains newlines: %q", result)
	}
}

func TestExtractStructuredText(t *testing.T) {
	htmlInput := `<html><body>
<p ALIGN="CENTER" style="text-indent: 0; line-height: 200%; margin: 0"><font SIZE="6">Edelreinette.</font></p>
<p ALIGN="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">Diel IV. l; Luc. VIII. l. a; Hogg III. 2. A.</font></p>
<p ALIGN="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">** †† December bis April.</font></p>
<div align="center">
  <table border="2">
    <tr>
      <td><a href="../Hauptmen.htm">HAUPTMENU</a></td>
      <td><a href="../Strtbest/SortAlf.htm">SORTENVERZEICHNIS</a></td>
      <td><a href="Ae084.htm">VORIGE</a></td>
      <td><a href="Ae086.htm">NÄCHSTE</a></td>
    </tr>
  </table>
</div>
<p><img src="../Aepf2/Images/Pl85.jpg"></p>
<p><img src="../images/Kapit.gif"></p>
<p style="line-height: 150%; margin: 0"><font size="4"><b>eimath und Vorkommen: </b>eine der ältesten französischen Sorten.</font></p>
<p style="line-height: 150%; margin: 0"><font size="4"><b>Literatur und Synonyme:</b></font></p>
<ol>
  <li><p><font size="4">De Reinette (Charles Etienne, Seminarium et plantorum fructifiarum praesertim arborum, quae post hortos conseri solent, 1540, S. 54).</font></li>
  <li><p><font size="4">Reinette blanche (la Quintinye, Instruction pour die jardins fruitiers et potagers, 1690, I. S. 389).</font></li>
</ol>
<p style="line-height: 150%; margin: 0"><font size="4"><b>Gestalt:</b> mittelgrosse, kegelförmige Frucht.</font></p>
</body></html>`

	doc, err := html.Parse(strings.NewReader(htmlInput))
	if err != nil {
		t.Fatalf("Failed to parse HTML: %v", err)
	}

	result := extractStructuredText(doc)

	// Prüfe wichtige Elemente
	if !strings.Contains(result, "**Heimath und Vorkommen**") {
		t.Errorf("Missing 'Heimath und Vorkommen' heading. Got: %q", result)
	}
	if !strings.Contains(result, "**Literatur und Synonyme**") && !strings.Contains(result, "**Literatur und Synonyme:**") {
		t.Errorf("Missing 'Literatur und Synonyme' heading. Got: %q", result)
	}
	if !strings.Contains(result, "1. De Reinette") {
		t.Errorf("Missing numbered list item. Got: %q", result)
	}
	if strings.Contains(result, "(Charles Etienne") {
		t.Errorf("Should not contain literature reference in parentheses. Got: %q", result)
	}
	if !strings.Contains(result, "**Gestalt**") && !strings.Contains(result, "**Gestalt:**") {
		t.Errorf("Missing 'Gestalt' heading. Got: %q", result)
	}

	t.Logf("Extracted text:\n%s", result)
}

func TestIsHeaderReference(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{
			name:     "Referenz mit Diel und Monat",
			input:    "Diel IV. l; Luc. VIII. 2. b (a); Hogg III. l A. ** †† Januar, Mai.",
			expected: true,
		},
		{
			name:     "Referenz mit Winter",
			input:    "** †† Winter",
			expected: true,
		},
		{
			name:     "Referenz mit Diel und Semikolon",
			input:    "Diel VII. 1; Luc. XV. 1. b; Hogg. III. 1. A.",
			expected: true,
		},
		{
			name:     "Normaler Text",
			input:    "eimath und Vorkommen: über die Herkunft",
			expected: false,
		},
		{
			name:     "Titel mit Referenz",
			input:    "Muscat Reinette. ** †† Winter.",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isHeaderReference(tt.input)
			if result != tt.expected {
				t.Errorf("isHeaderReference(%q) = %v, want %v", tt.input, result, tt.expected)
			}
		})
	}
}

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
