package main

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestExtractTitleFromHTML(t *testing.T) {
	htmlInput := `<html><body>
<p ALIGN="CENTER" style="text-indent: 0; line-height: 200%; margin: 0"><font SIZE="6">Geflammter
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
</div>
</body></html>`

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

func TestExtractTitleRotherHerbstCalvill(t *testing.T) {
	// Test für https://library.wur.nl/speccol/fruitvrij/aepfel/Aepf1/Ae006.htm
	// Der Titel sollte "Rother Herbst-Calvill" sein, nicht nur "Rother"
	htmlInput := `<html><body>
<p ALIGN="CENTER" style="text-indent: 0; line-height: 200%; margin: 0"><font SIZE="6">Rother Herbst-Calvill</font></p>

<p ALIGN="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">Diel I. 1; Luc. I. 2. b; Hogg. II. 1. C.</font></p>

<p ALIGN="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">* †† October, Neujahr.</font></p>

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
      <a href="Ae005.htm"><b>VORIGE</b></a>
      <td width="25%" height="24" align="center">
        <p align="center"><a href="../Aepf1/Ae007.htm"><b>NÄCHSTE</b></a></td>
    </tr>
  </table>
  </center>
</div>
</body></html>`

	doc, err := html.Parse(strings.NewReader(htmlInput))
	if err != nil {
		t.Fatalf("Failed to parse HTML: %v", err)
	}

	result := extractTitle(doc)
	expected := "Rother Herbst-Calvill"

	if result != expected {
		t.Errorf("extractTitle() = %q, want %q", result, expected)
		t.Logf("Actual result length: %d, expected length: %d", len(result), len(expected))
	}

	// Prüfe auch, dass keine Newlines im Ergebnis sind
	if strings.Contains(result, "\n") {
		t.Errorf("extractTitle() contains newlines: %q", result)
	}
}

func TestExtractTitleEdelreinette(t *testing.T) {
	// Test für https://library.wur.nl/speccol/fruitvrij/aepfel/Aepf2/Ae085.htm
	htmlInput := `<html><body>
<p ALIGN="CENTER" style="text-indent: 0; line-height: 200%; margin: 0"><font SIZE="6">Edelreinette.</font></p>

<p ALIGN="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">Diel IV. l; Luc. VIII. l. a; Hogg III. 2. A.</font></p>

<p ALIGN="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">* †† December bis April.</font></p>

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
      <a href="Ae084.htm"><b>VORIGE</b></a>
      <td width="25%" height="24" align="center">
        <p align="center"><a href="Ae086.htm"><b>NÄCHSTE</b></a></td>
    </tr>
  </table>
  </center>
</div>
</body></html>`

	doc, err := html.Parse(strings.NewReader(htmlInput))
	if err != nil {
		t.Fatalf("Failed to parse HTML: %v", err)
	}

	result := extractTitle(doc)
	expected := "Edelreinette"

	if result != expected {
		t.Errorf("extractTitle() = %q, want %q", result, expected)
	}

	if strings.Contains(result, "\n") {
		t.Errorf("extractTitle() contains newlines: %q", result)
	}
}

func TestExtractTitleRoethlicheReinette(t *testing.T) {
	// Test für https://library.wur.nl/speccol/fruitvrij/aepfel/Aepf1/Ae042.htm
	htmlInput := `<html><body>
<p ALIGN="CENTER" style="text-indent: 0; line-height: 200%; margin: 0"><font SIZE="6">Röthliche Reinette.</font></p>

<p ALIGN="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">Diel IV. 2; Luc. X. 2. b; Hogg. III. 1. B.</font></p>

<p ALIGN="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">* †† Winter.</font></p>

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
      <a href="Ae041.htm"><b>VORIGE</b></a>
      <td width="25%" height="24" align="center">
        <p align="center"><a href="../Aepf1/Ae043.htm"><b>NÄCHSTE</b></a></td>
    </tr>
  </table>
  </center>
</div>
</body></html>`

	doc, err := html.Parse(strings.NewReader(htmlInput))
	if err != nil {
		t.Fatalf("Failed to parse HTML: %v", err)
	}

	result := extractTitle(doc)
	expected := "Röthliche Reinette"

	if result != expected {
		t.Errorf("extractTitle() = %q, want %q", result, expected)
	}

	if strings.Contains(result, "\n") {
		t.Errorf("extractTitle() contains newlines: %q", result)
	}
}

func TestExtractTitleSommerParmaene(t *testing.T) {
	// Test für https://library.wur.nl/speccol/fruitvrij/aepfel/Aepf1/Ae020.htm
	htmlInput := `<html><body>
<p ALIGN="CENTER" style="text-indent: 0; line-height: 200%; margin: 0"><font SIZE="6">Sommer - Parmaene.</font></p>

<p ALIGN="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">Diel IV. 2; Luc. X. 2. a (b); Hogg. II. 2. B.</font></p>

<p ALIGN="center" style="text-indent: 0; line-height: 150%; margin: 0"><font size="3">* †† September, October.</font></p>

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
      <a href="Ae019.htm"><b>VORIGE</b></a>
      <td width="25%" height="24" align="center">
        <p align="center"><a href="../Aepf1/Ae021.htm"><b>NÄCHSTE</b></a></td>
    </tr>
  </table>
  </center>
</div>
</body></html>`

	doc, err := html.Parse(strings.NewReader(htmlInput))
	if err != nil {
		t.Fatalf("Failed to parse HTML: %v", err)
	}

	result := extractTitle(doc)
	expected := "Sommer - Parmaene"

	if result != expected {
		t.Errorf("extractTitle() = %q, want %q", result, expected)
	}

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
