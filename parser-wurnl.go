// parser-wurnl.go
// HTML-Parsing und Datenextraktion: Lädt und parst HTML-Seiten von der WUR-Bibliothek,
// extrahiert Links zu Apfel-Seiten, Titel, Bilder und strukturierten Text-Content.
// Konvertiert Windows-1252 Encoding zu UTF-8 und wandelt HTML in Markdown um.
package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/text/encoding/charmap"
)

const baseURL = "https://library.wur.nl/speccol/fruitvrij/aepfel/"

var indexURLs = []string{
	"https://library.wur.nl/speccol/fruitvrij/aepfel/Strtbest/SortAlf.htm",
	"https://library.wur.nl/speccol/fruitvrij/aepfel/Strtbest/SortAlf2.htm",
	"https://library.wur.nl/speccol/fruitvrij/aepfel/Strtbest/SortAlf3.htm",
	"https://library.wur.nl/speccol/fruitvrij/aepfel/Strtbest/SortAlf4.htm",
	"https://library.wur.nl/speccol/fruitvrij/aepfel/Strtbest/SortAlf5.htm",
	"https://library.wur.nl/speccol/fruitvrij/aepfel/Strtbest/SortAlf6.htm",
	"https://library.wur.nl/speccol/fruitvrij/aepfel/Strtbest/SortAlf7.htm",
	"https://library.wur.nl/speccol/fruitvrij/aepfel/Strtbest/SortAlf8.htm",
	"https://library.wur.nl/speccol/fruitvrij/aepfel/Strtbest/SortAlf9.htm",
	"https://library.wur.nl/speccol/fruitvrij/aepfel/Strtbest/SortAlf10.htm",
	"https://library.wur.nl/speccol/fruitvrij/aepfel/Strtbest/SortAlf11.htm",
}

func extractAppleLinks(indexURL string) ([]string, error) {
	resp, err := http.Get(indexURL)
	if err != nil {
		return nil, fmt.Errorf("HTTP-Request fehlgeschlagen: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP-Status nicht OK: %d", resp.StatusCode)
	}

	doc, err := html.Parse(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("HTML-Parsing fehlgeschlagen: %w", err)
	}

	var links []string
	var traverse func(*html.Node)

	traverse = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, attr := range n.Attr {
				if attr.Key == "href" {
					href := attr.Val
					// Filtere nur Links zu Apfel-Seiten (z.B. ../Aepf1/Ae001.htm oder ../Aepf2/Ae071.htm)
					if strings.HasPrefix(href, "../Aepf") && strings.HasSuffix(href, ".htm") {
						// Konvertiere relativen Link zu absolutem Link
						absURL := resolveURL(indexURL, href)
						links = append(links, absURL)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}

	traverse(doc)

	return links, nil
}

func resolveURL(base, relative string) string {
	// Entferne ../ vom Anfang
	relative = strings.TrimPrefix(relative, "../")
	// Entferne Strtbest/ vom baseURL-Pfad und füge den relativen Pfad hinzu
	baseURLParsed, _ := url.Parse(base)
	basePath := baseURLParsed.Path
	basePath = strings.TrimSuffix(basePath, "/Strtbest/SortAlf.htm")
	return baseURL + relative
}

func fetchApplePage(pageURL string) (*ApplePage, error) {
	resp, err := http.Get(pageURL)
	if err != nil {
		return nil, fmt.Errorf("HTTP-Request fehlgeschlagen: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP-Status nicht OK: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("Lesen des Response-Body fehlgeschlagen: %w", err)
	}

	// Konvertiere von Windows-1252 zu UTF-8 (die Seite verwendet Windows-1252 Encoding)
	decoder := charmap.Windows1252.NewDecoder()
	utf8Body, err := decoder.Bytes(body)
	if err != nil {
		// Falls Dekodierung fehlschlägt, verwende Original
		utf8Body = body
	}

	doc, err := html.Parse(strings.NewReader(string(utf8Body)))
	if err != nil {
		return nil, fmt.Errorf("HTML-Parsing fehlgeschlagen: %w", err)
	}

	applePage := &ApplePage{
		URL: pageURL,
	}

	// Extrahiere Bild-URL
	applePage.ImageURL = extractImageURL(doc, pageURL)

	// Extrahiere Titel (erster h1, h2 oder h3, oder erster Text in <b>)
	applePage.Title = extractTitle(doc)

	// Extrahiere Text-Content als strukturiertes Markdown
	applePage.Text = extractStructuredText(doc)

	return applePage, nil
}

func extractImageURL(doc *html.Node, pageURL string) string {
	var imgURL string
	var traverse func(*html.Node, bool)

	traverse = func(n *html.Node, inTable bool) {
		if imgURL != "" {
			return
		}

		// Erkenne Navigationstabelle
		if n.Type == html.ElementNode && n.Data == "table" {
			var hasNavText func(*html.Node) bool
			hasNavText = func(node *html.Node) bool {
				for c := node.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == html.TextNode {
						text := strings.ToUpper(strings.TrimSpace(c.Data))
						if strings.Contains(text, "HAUPTMENU") || strings.Contains(text, "VORIGE") {
							return true
						}
					}
					if hasNavText(c) {
						return true
					}
				}
				return false
			}
			if hasNavText(n) {
				inTable = true
			}
		}

		if n.Type == html.ElementNode && n.Data == "img" && !inTable {
			for _, attr := range n.Attr {
				if attr.Key == "src" {
					src := attr.Val
					// Überspringe Navigations-Bilder
					if strings.Contains(src, "streepje") || strings.Contains(src, "pijl") ||
						strings.Contains(src, "arrow") || strings.Contains(src, "nav") ||
						strings.Contains(src, "Kapit") {
						break
					}
					// Konvertiere relative URLs zu absoluten URLs
					if strings.HasPrefix(src, "../") || strings.HasPrefix(src, "/") || !strings.HasPrefix(src, "http") {
						baseURLParsed, _ := url.Parse(pageURL)
						resolved, _ := baseURLParsed.Parse(src)
						imgURL = resolved.String()
					} else {
						imgURL = src
					}
					return
				}
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c, inTable)
		}
	}

	traverse(doc, false)
	return imgURL
}

func extractTitle(doc *html.Node) string {
	// Finde den body
	var bodyNode *html.Node
	var findBody func(*html.Node)
	findBody = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "body" {
			bodyNode = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findBody(c)
		}
	}
	findBody(doc)

	if bodyNode == nil {
		return ""
	}

	// Finde den ersten Paragraph nach der Navigationstabelle
	var title string
	var inNavTable bool
	var pastNavTable bool
	var traverse func(*html.Node)

	traverse = func(n *html.Node) {
		if title != "" {
			return
		}

		if n.Type == html.ElementNode && n.Data == "table" {
			inNavTable = true
		}

		if n.Type == html.ElementNode && n.Data == "p" && pastNavTable {
			text := extractTextFromNode(n)
			text = strings.TrimSpace(text)
			// Überspringe leere Absätze und Navigations-Texte
			if text != "" &&
				!strings.EqualFold(text, "HAUPTMENU") &&
				!strings.EqualFold(text, "SORTENVERZEICHNIS") &&
				!strings.EqualFold(text, "VORIGE") &&
				!strings.EqualFold(text, "NÄCHSTE") &&
				len(text) < 200 {
				title = text
				return
			}
		}

		// Nach der Tabelle sind wir vorbei an der Navigation
		if inNavTable && n.Type == html.ElementNode && n.Data == "table" {
			var checkChildren func(*html.Node) bool
			checkChildren = func(node *html.Node) bool {
				for c := node.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == html.ElementNode && c.Data == "table" {
						return checkChildren(c)
					}
					if c.Type == html.TextNode {
						text := strings.TrimSpace(c.Data)
						if strings.Contains(text, "HAUPTMENU") || strings.Contains(text, "VORIGE") {
							return true
						}
					}
					if checkChildren(c) {
						return true
					}
				}
				return false
			}
			if checkChildren(n) {
				// Diese Tabelle ist die Navigation
			} else {
				pastNavTable = true
			}
		}

		// Wenn wir nach der Tabelle sind, markiere es
		if inNavTable {
			var hasNavText func(*html.Node) bool
			hasNavText = func(node *html.Node) bool {
				for c := node.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == html.TextNode {
						text := strings.ToUpper(strings.TrimSpace(c.Data))
						if strings.Contains(text, "HAUPTMENU") || strings.Contains(text, "VORIGE") {
							return true
						}
					}
					if hasNavText(c) {
						return true
					}
				}
				return false
			}
			if !hasNavText(n) && n.Type == html.ElementNode && n.Data != "table" {
				pastNavTable = true
				inNavTable = false
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}

	// Einfacherer Ansatz: Finde den ersten Paragraph, der nicht in einer Tabelle ist
	var firstPara *html.Node
	var findFirstPara func(*html.Node, bool)
	findFirstPara = func(n *html.Node, inTable bool) {
		if firstPara != nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == "table" {
			inTable = true
		}
		if n.Type == html.ElementNode && n.Data == "p" && !inTable {
			text := extractTextFromNode(n)
			text = strings.TrimSpace(text)
			if text != "" && len(text) < 200 &&
				!strings.EqualFold(text, "HAUPTMENU") &&
				!strings.EqualFold(text, "SORTENVERZEICHNIS") {
				firstPara = n
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findFirstPara(c, inTable)
		}
	}
	findFirstPara(bodyNode, false)

	if firstPara != nil {
		title = extractTextFromNode(firstPara)
		// Normalisiere Newlines zu Leerzeichen, bevor cleanTitle aufgerufen wird
		title = strings.ReplaceAll(title, "\n", " ")
		title = strings.ReplaceAll(title, "\r", " ")
		title = strings.TrimSpace(title)
		// Entferne Referenz-Teile aus dem Titel
		title = cleanTitle(title)
	}

	return title
}

func cleanTitle(title string) string {
	// Entferne HTML-Tags (einfache Regex-Ersetzung)
	// Entferne alle Tags zwischen < und >
	for strings.Contains(title, "<") && strings.Contains(title, ">") {
		start := strings.Index(title, "<")
		end := strings.Index(title[start:], ">")
		if end != -1 {
			title = title[:start] + title[start+end+1:]
		} else {
			break
		}
	}

	// Normalisiere Whitespace und verbinde Zeilen
	title = strings.TrimSpace(title)
	title = strings.ReplaceAll(title, "\n", " ")
	title = strings.ReplaceAll(title, "\r", " ")
	// Normalisiere mehrfache Leerzeichen
	title = strings.Join(strings.Fields(title), " ")

	// Wenn der Text nur aus Referenz-Mustern besteht (ohne Titel davor), gib leeren String zurück
	if isHeaderReference(title) && !hasTitleBeforeReference(title) {
		return ""
	}

	// Suche nach dem ersten Auftreten eines Referenz-Musters
	// Priorität: ** oder ††, dann Diel/Luc/Hogg, dann Monate/Jahreszeiten

	upperTitle := strings.ToUpper(title)

	// 1. Suche nach ** oder ††
	starIndex := strings.Index(title, "**")
	if starIndex == -1 {
		starIndex = strings.Index(title, "††")
	}

	// 2. Suche nach Diel/Luc/Hogg
	dielIndex := strings.Index(upperTitle, "DIEL")
	lucIndex := strings.Index(upperTitle, "LUC.")
	hoggIndex := strings.Index(upperTitle, "HOGG")

	// 3. Suche nach Monaten und Jahreszeiten
	monthIndices := []int{
		strings.Index(upperTitle, "JANUAR"), strings.Index(upperTitle, "FEBRUAR"),
		strings.Index(upperTitle, "MÄRZ"), strings.Index(upperTitle, "APRIL"),
		strings.Index(upperTitle, "MAI"), strings.Index(upperTitle, "JUNI"),
		strings.Index(upperTitle, "JULI"), strings.Index(upperTitle, "AUGUST"),
		strings.Index(upperTitle, "SEPTEMBER"), strings.Index(upperTitle, "OKTOBER"),
		strings.Index(upperTitle, "NOVEMBER"), strings.Index(upperTitle, "DEZEMBER"),
		strings.Index(upperTitle, "JAN."), strings.Index(upperTitle, "FEB."),
		strings.Index(upperTitle, "MÄR."), strings.Index(upperTitle, "APR."),
		strings.Index(upperTitle, "JUN."), strings.Index(upperTitle, "JUL."),
		strings.Index(upperTitle, "AUG."), strings.Index(upperTitle, "SEP."),
		strings.Index(upperTitle, "OKT."), strings.Index(upperTitle, "NOV."),
		strings.Index(upperTitle, "DEZ."),
		strings.Index(upperTitle, "SOMMER"), strings.Index(upperTitle, "WINTER"),
		strings.Index(upperTitle, "FRÜHJAHR"), strings.Index(upperTitle, "HERBST"),
	}

	// Finde den kleinsten Index (frühestes Auftreten)
	minIndex := len(title)
	if starIndex != -1 && starIndex < minIndex {
		minIndex = starIndex
	}
	if dielIndex != -1 && dielIndex < minIndex {
		minIndex = dielIndex
	}
	if lucIndex != -1 && lucIndex < minIndex {
		minIndex = lucIndex
	}
	if hoggIndex != -1 && hoggIndex < minIndex {
		minIndex = hoggIndex
	}
	for _, idx := range monthIndices {
		if idx != -1 && idx < minIndex {
			minIndex = idx
		}
	}

	// Wenn ein Referenz-Muster gefunden wurde, behalte nur den Teil davor
	if minIndex < len(title) {
		title = strings.TrimSpace(title[:minIndex])
	}

	// Entferne Punkt am Ende, falls vorhanden
	title = strings.TrimSuffix(title, ".")

	return strings.TrimSpace(title)
}

func hasTitleBeforeReference(text string) bool {
	// Prüfe, ob vor dem ersten Referenz-Muster ein sinnvoller Titel steht
	upperText := strings.ToUpper(text)

	// Finde das erste Referenz-Muster
	starIndex := strings.Index(text, "**")
	if starIndex == -1 {
		starIndex = strings.Index(text, "††")
	}
	dielIndex := strings.Index(upperText, "DIEL")
	lucIndex := strings.Index(upperText, "LUC.")
	hoggIndex := strings.Index(upperText, "HOGG")

	minIndex := len(text)
	if starIndex != -1 && starIndex < minIndex {
		minIndex = starIndex
	}
	if dielIndex != -1 && dielIndex < minIndex {
		minIndex = dielIndex
	}
	if lucIndex != -1 && lucIndex < minIndex {
		minIndex = lucIndex
	}
	if hoggIndex != -1 && hoggIndex < minIndex {
		minIndex = hoggIndex
	}

	// Wenn kein Referenz-Muster gefunden, ist es kein reiner Referenz-Text
	if minIndex == len(text) {
		return true
	}

	// Prüfe, ob vor dem Referenz-Muster ein sinnvoller Text steht (mindestens 3 Zeichen)
	beforeRef := strings.TrimSpace(text[:minIndex])
	return len(beforeRef) >= 3
}

func extractStructuredText(doc *html.Node) string {
	var result strings.Builder

	// Finde den body
	var bodyNode *html.Node
	var findBody func(*html.Node)
	findBody = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "body" {
			bodyNode = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findBody(c)
		}
	}
	findBody(doc)

	if bodyNode == nil {
		return ""
	}

	// Durchlaufe alle Kind-Knoten des body
	var processNode func(*html.Node, bool)
	var inNavTable bool
	var pastNavTable bool
	var listCounter int

	processNode = func(n *html.Node, skip bool) {
		if skip {
			return
		}

		// Erkenne Navigationstabelle
		if n.Type == html.ElementNode && n.Data == "table" {
			var hasNavText func(*html.Node) bool
			hasNavText = func(node *html.Node) bool {
				for c := node.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == html.TextNode {
						text := strings.ToUpper(strings.TrimSpace(c.Data))
						if strings.Contains(text, "HAUPTMENU") || strings.Contains(text, "VORIGE") {
							return true
						}
					}
					if hasNavText(c) {
						return true
					}
				}
				return false
			}
			if hasNavText(n) {
				inNavTable = true
				skip = true
			}
		}

		// Nach der Navigationstabelle beginnen wir mit dem Inhalt
		if inNavTable && n.Type == html.ElementNode && n.Data != "table" {
			if n.Parent != nil && n.Parent.Data == "body" {
				pastNavTable = true
				inNavTable = false
			}
		}

		// Überspringe Navigations-Elemente und Bilder (außer dem Hauptbild)
		if n.Type == html.ElementNode {
			if n.Data == "img" {
				// Prüfe, ob es ein Navigations-Bild ist
				for _, attr := range n.Attr {
					if attr.Key == "src" {
						src := attr.Val
						if strings.Contains(src, "Kapit") || strings.Contains(src, "streepje") {
							skip = true
						}
						// Hauptbild überspringen (wird separat extrahiert)
						if strings.Contains(src, "Pl") && strings.HasSuffix(src, ".jpg") {
							skip = true
						}
					}
				}
				if skip {
					return
				}
			}
		}

		// Verarbeite nur nach der Navigationstabelle
		if !pastNavTable {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				processNode(c, skip)
			}
			return
		}

		// Überspringe Referenz-Paragraphen (Diel, Luc., Hogg, etc.)
		if n.Type == html.ElementNode && n.Data == "p" {
			text := extractTextFromNode(n)
			text = strings.TrimSpace(text)
			if isHeaderReference(text) {
				skip = true
			}
		}

		if skip {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				processNode(c, skip)
			}
			return
		}

		// Verarbeite nummerierte Listen
		if n.Type == html.ElementNode && n.Data == "ol" {
			// Starte eine neue Liste
			listCounter = 0
			// Verarbeite alle <li> Elemente in dieser Liste
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode && c.Data == "li" {
					listCounter++
					text := extractListItemText(c)
					if text != "" {
						result.WriteString(fmt.Sprintf("%d. %s\n", listCounter, text))
					}
				}
			}
			if listCounter > 0 {
				result.WriteString("\n")
			}
			return // Überspringe rekursive Verarbeitung der Kinder, da wir sie bereits verarbeitet haben
		}

		// Verarbeite Absätze (nur wenn nicht in einer Liste)
		if n.Type == html.ElementNode && n.Data == "p" {
			// Prüfe, ob dieser Paragraph Teil einer Liste ist
			parent := n.Parent
			isInList := false
			for parent != nil {
				if parent.Type == html.ElementNode && parent.Data == "ol" {
					isInList = true
					break
				}
				parent = parent.Parent
			}

			if !isInList {
				text := extractParagraphText(n)
				if text != "" {
					// Prüfe, ob der Absatz eine Überschrift enthält (fett formatiert)
					if hasBoldHeading(n) {
						heading := extractBoldHeading(n)
						content := extractParagraphContent(n)
						if heading != "" {
							result.WriteString(fmt.Sprintf("**%s**", heading))
							if content != "" {
								result.WriteString(": " + content)
							} else {
								result.WriteString(":")
							}
							result.WriteString("\n\n")
						}
					} else {
						if text != "" && !isHeaderReference(text) {
							result.WriteString(text)
							result.WriteString("\n\n")
						}
					}
				}
			}
		}

		// Rekursiv durch Kind-Knoten
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			processNode(c, false)
		}
	}

	processNode(bodyNode, false)

	text := strings.TrimSpace(result.String())
	// Normalisiere mehrfache Leerzeilen
	text = strings.ReplaceAll(text, "\n\n\n", "\n\n")

	// Entferne Duplikate im "Literatur und Synonyme:" Abschnitt
	text = removeDuplicateLinesInLiteraturSection(text)

	// Begrenze die Länge
	if len(text) > 4000 {
		text = text[:4000] + "..."
	}

	return text
}

func extractListItemText(liNode *html.Node) string {
	var textBuilder strings.Builder
	var traverse func(*html.Node)

	traverse = func(n *html.Node) {
		// Überspringe <p> Tags innerhalb von <li>
		if n.Type == html.ElementNode && n.Data == "p" {
			// Verarbeite nur den Inhalt des <p>
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				traverse(c)
			}
			return
		}
		if n.Type == html.TextNode {
			textBuilder.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}

	traverse(liNode)

	text := textBuilder.String()
	// Normalisiere Zeilenumbrüche zu Leerzeichen
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.ReplaceAll(text, "\r", " ")
	// Normalisiere mehrfache Leerzeichen
	text = strings.Join(strings.Fields(text), " ")
	text = strings.TrimSpace(text)

	// Entferne Literaturverweise in Klammern am Ende
	// Suche nach dem letzten Vorkommen von "(" und entferne alles danach bis zum schließenden ")"
	lastOpen := strings.LastIndex(text, "(")
	if lastOpen != -1 {
		lastClose := strings.LastIndex(text, ")")
		if lastClose > lastOpen {
			// Prüfe, ob es ein Literaturverweis ist (enthält typische Muster)
			refText := text[lastOpen : lastClose+1]
			if strings.Contains(refText, "S.") || strings.Contains(refText, "p.") ||
				strings.Contains(refText, "No.") || strings.Contains(refText, ",") ||
				strings.Contains(refText, "1540") || strings.Contains(refText, "1690") ||
				strings.Contains(refText, "1768") || strings.Contains(refText, "1875") {
				text = strings.TrimSpace(text[:lastOpen])
			}
		}
	}

	return text
}

func hasBoldHeading(pNode *html.Node) bool {
	var hasBold bool
	var traverse func(*html.Node)

	traverse = func(n *html.Node) {
		if n.Type == html.ElementNode && (n.Data == "b" || n.Data == "strong") {
			text := extractTextFromNode(n)
			text = strings.TrimSpace(text)
			// Prüfe, ob es eine Überschrift ist (endet mit Doppelpunkt)
			if text != "" && strings.HasSuffix(text, ":") {
				hasBold = true
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}

	traverse(pNode)
	return hasBold
}

func extractBoldHeading(pNode *html.Node) string {
	var heading strings.Builder

	// Finde fett formatierten Text
	var traverse func(*html.Node)
	var foundHeading bool

	traverse = func(n *html.Node) {
		if foundHeading {
			return
		}
		if n.Type == html.ElementNode && (n.Data == "b" || n.Data == "strong") {
			text := extractTextFromNode(n)
			text = strings.TrimSpace(text)
			if text != "" {
				// Prüfe auf "eimath" - dann fehlt das "H" am Anfang
				lowerText := strings.ToLower(text)
				if strings.HasPrefix(lowerText, "eimath") {
					heading.WriteString("H")
				}
				// Entferne Doppelpunkt am Ende
				text = strings.TrimSuffix(text, ":")
				heading.WriteString(text)
				foundHeading = true
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}

	traverse(pNode)
	return strings.TrimSpace(heading.String())
}

func extractParagraphContent(pNode *html.Node) string {
	var content strings.Builder
	var inHeading bool
	var traverse func(*html.Node)

	traverse = func(n *html.Node) {
		// Überspringe fett formatierte Überschriften
		if n.Type == html.ElementNode && (n.Data == "b" || n.Data == "strong") {
			text := extractTextFromNode(n)
			if strings.HasSuffix(strings.TrimSpace(text), ":") {
				inHeading = true
			}
		}
		if n.Type == html.TextNode && !inHeading {
			content.WriteString(n.Data)
		}
		// Überspringe IMG-Elemente (Buchstaben-Bilder und Navigations-Bilder)
		if n.Type == html.ElementNode && n.Data == "img" {
			// Überspringe alle Bilder
		} else {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				traverse(c)
			}
		}
		if n.Type == html.ElementNode && (n.Data == "b" || n.Data == "strong") {
			text := extractTextFromNode(n)
			if strings.HasSuffix(strings.TrimSpace(text), ":") {
				inHeading = false
			}
		}
	}

	traverse(pNode)
	text := content.String()
	// Normalisiere Zeilenumbrüche zu Leerzeichen
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.ReplaceAll(text, "\r", " ")
	// Normalisiere mehrfache Leerzeichen
	text = strings.Join(strings.Fields(text), " ")
	return strings.TrimSpace(text)
}

func extractParagraphText(pNode *html.Node) string {
	text := extractTextFromNode(pNode)
	// Normalisiere Zeilenumbrüche zu Leerzeichen
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.ReplaceAll(text, "\r", " ")
	// Normalisiere mehrfache Leerzeichen
	text = strings.Join(strings.Fields(text), " ")
	return strings.TrimSpace(text)
}

func isHeaderReference(text string) bool {
	// Prüfe auf Muster wie "Diel IV. l; Luc. VIII. 2. b (a); Hogg III. l A. ** †† Januar, Mai."
	upperText := strings.ToUpper(text)

	// Enthält typische Referenz-Muster
	hasDiel := strings.Contains(upperText, "DIEL")
	hasLuc := strings.Contains(upperText, "LUC.")
	hasHogg := strings.Contains(upperText, "HOGG")
	hasStars := strings.Contains(text, "**") || strings.Contains(text, "††")

	// Monate und Jahreszeiten (auch abgekürzt)
	hasMonth := strings.Contains(upperText, "JANUAR") || strings.Contains(upperText, "FEBRUAR") ||
		strings.Contains(upperText, "MÄRZ") || strings.Contains(upperText, "APRIL") ||
		strings.Contains(upperText, "MAI") || strings.Contains(upperText, "JUNI") ||
		strings.Contains(upperText, "JULI") || strings.Contains(upperText, "AUGUST") ||
		strings.Contains(upperText, "SEPTEMBER") || strings.Contains(upperText, "OKTOBER") ||
		strings.Contains(upperText, "NOVEMBER") || strings.Contains(upperText, "DEZEMBER") ||
		strings.Contains(upperText, "JAN.") || strings.Contains(upperText, "FEB.") ||
		strings.Contains(upperText, "MÄR.") || strings.Contains(upperText, "APR.") ||
		strings.Contains(upperText, "JUN.") || strings.Contains(upperText, "JUL.") ||
		strings.Contains(upperText, "AUG.") || strings.Contains(upperText, "SEP.") ||
		strings.Contains(upperText, "OKT.") || strings.Contains(upperText, "NOV.") ||
		strings.Contains(upperText, "DEZ.") ||
		strings.Contains(upperText, "SOMMER") || strings.Contains(upperText, "WINTER") ||
		strings.Contains(upperText, "FRÜHJAHR") || strings.Contains(upperText, "HERBST")

	// Wenn Sterne mit Monaten/Jahreszeiten vorhanden sind, ist es eine Referenz
	if hasStars && hasMonth {
		return true
	}

	// Wenn mehrere dieser Muster vorhanden sind, ist es wahrscheinlich eine Referenz
	if (hasDiel || hasLuc || hasHogg) && (hasStars || hasMonth) {
		return true
	}

	// Auch wenn nur Diel/Luc/Hogg mit römischen Zahlen und Semikolon vorhanden ist
	if (hasDiel || hasLuc || hasHogg) && strings.Contains(text, ";") {
		// Prüfe auf römische Zahlen (I, II, III, IV, V, VI, VII, VIII, IX, X, etc.)
		if strings.Contains(upperText, " I.") || strings.Contains(upperText, " II.") ||
			strings.Contains(upperText, " III.") || strings.Contains(upperText, " IV.") ||
			strings.Contains(upperText, " V.") || strings.Contains(upperText, " VI.") ||
			strings.Contains(upperText, " VII.") || strings.Contains(upperText, " VIII.") ||
			strings.Contains(upperText, " IX.") || strings.Contains(upperText, " X.") ||
			strings.Contains(upperText, " XI.") || strings.Contains(upperText, " XII.") ||
			strings.Contains(upperText, " XIII.") || strings.Contains(upperText, " XIV.") ||
			strings.Contains(upperText, " XV.") {
			return true
		}
	}

	return false
}

func extractTextFromNode(n *html.Node) string {
	var textBuilder strings.Builder
	var traverse func(*html.Node)

	traverse = func(node *html.Node) {
		if node.Type == html.TextNode {
			textBuilder.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}

	traverse(n)
	return textBuilder.String()
}
