// parser-lemgo.go
// HTML-Parsing und Datenextraktion: Lädt und parst HTML-Seiten von der BUND-Lemgo
// Obstsortendatenbank, extrahiert Links zu Sorten-Seiten, Titel, Bilder und
// strukturierten Text-Content. Wählt zufällig eine Abbildung von der Sortenseite aus.
package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/text/encoding/charmap"
)

const lemgoBaseURL = "http://www.obstsortendatenbank.de/"

var lemgoIndexURL = "http://www.obstsortendatenbank.de/sorten.htm"

// ExtractFruitLinks extrahiert alle Links zu Sorten-Seiten von der Lemgo-Index-Seite
func ExtractFruitLinks() ([]string, error) {
	resp, err := http.Get(lemgoIndexURL)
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

	// Konvertiere von Windows-1252 zu UTF-8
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

	var links []string
	var traverse func(*html.Node)

	traverse = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, attr := range n.Attr {
				if attr.Key == "href" {
					href := attr.Val
					// Filtere Links zu Sorten-Seiten (z.B. abbe_fetel.htm, aber nicht index.php, impressum.htm, etc.)
					if strings.HasSuffix(href, ".htm") && !strings.Contains(href, "index.php") &&
						!strings.Contains(href, "impressum") && !strings.Contains(href, "datenschutz") &&
						!strings.Contains(href, "copyright") && !strings.Contains(href, "home") &&
						!strings.Contains(href, "sitemap") && !strings.Contains(href, "datenbank") &&
						!strings.Contains(href, "sorten") && !strings.Contains(href, "baeume") &&
						!strings.Contains(href, "blueten") && !strings.Contains(href, "fruechte") &&
						!strings.Contains(href, "fruchtkoerbe") && !strings.Contains(href, "pomologen") &&
						!strings.Contains(href, "obstwiesen") && !strings.Contains(href, "links") &&
						!strings.Contains(href, "plakate") && !strings.Contains(href, "sow") &&
						!strings.Contains(href, "sowt") && !strings.Contains(href, "and") &&
						!strings.Contains(href, "anr") && !strings.Contains(href, "ber") &&
						!strings.Contains(href, "bos") && !strings.Contains(href, "cal") &&
						!strings.Contains(href, "dko") && !strings.Contains(href, "eng") &&
						!strings.Contains(href, "gau") && !strings.Contains(href, "wat") &&
						!strings.Contains(href, "goe") && !strings.Contains(href, "gue") &&
						!strings.Contains(href, "ham") && !strings.Contains(href, "hin") &&
						!strings.Contains(href, "jun") && !strings.Contains(href, "reb") &&
						!strings.Contains(href, "kol") && !strings.Contains(href, "deu") &&
						!strings.Contains(href, "lan") && !strings.Contains(href, "lau") &&
						!strings.Contains(href, "lij") && !strings.Contains(href, "eos") &&
						!strings.Contains(href, "loe") && !strings.Contains(href, "luc") &&
						!strings.Contains(href, "tih") && !strings.Contains(href, "ih") &&
						!strings.Contains(href, "pom") && !strings.Contains(href, "mat") &&
						!strings.Contains(href, "mit") && !strings.Contains(href, "fra") &&
						!strings.Contains(href, "do") && !strings.Contains(href, "erf") &&
						!strings.Contains(href, "nda") && !strings.Contains(href, "sob") &&
						!strings.Contains(href, "ubd") && !strings.Contains(href, "ott") &&
						!strings.Contains(href, "pfs") && !strings.Contains(href, "fru") &&
						!strings.Contains(href, "san") && !strings.Contains(href, "sch") &&
						!strings.Contains(href, "poe") && !strings.Contains(href, "sei") &&
						!strings.Contains(href, "sic") && !strings.Contains(href, "sto") &&
						!strings.Contains(href, "sot") {
						// Konvertiere relativen Link zu absolutem Link
						var absURL string
						if strings.HasPrefix(href, "http") {
							absURL = href
						} else {
							absURL = lemgoBaseURL + href
						}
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

// FetchFruitPage lädt eine Sortenseite von Lemgo und extrahiert Titel, Text und Bilder
func FetchFruitPage(pageURL string) (*ApplePage, error) {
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

	// Extrahiere Titel
	applePage.Title = ExtractLemgoTitle(doc)

	// Extrahiere alle Bild-URLs (keine PDFs)
	applePage.ImageURLs = ExtractLemgoImageURLs(doc, pageURL)
	
	// Setze ImageURL auf das erste Bild für Kompatibilität
	if len(applePage.ImageURLs) > 0 {
		applePage.ImageURL = applePage.ImageURLs[0]
	}

	// Extrahiere Text-Content
	applePage.Text = ExtractLemgoStructuredText(doc)

	return applePage, nil
}

// ExtractLemgoTitle extrahiert den Titel der Sorte von der Lemgo-Seite
func ExtractLemgoTitle(doc *html.Node) string {
	var title string
	var traverse func(*html.Node)

	traverse = func(n *html.Node) {
		if title != "" {
			return
		}

		// Suche nach dem ersten h1 oder h2 Tag
		if n.Type == html.ElementNode && (n.Data == "h1" || n.Data == "h2") {
			text := extractTextFromNode(n)
			text = strings.TrimSpace(text)
			if text != "" && !strings.Contains(strings.ToLower(text), "synonyme") &&
				!strings.Contains(strings.ToLower(text), "sortenbeschreibungen") &&
				!strings.Contains(strings.ToLower(text), "fotos") {
				title = text
				return
			}
		}

		// Alternativ: Suche nach dem ersten großen Text-Block nach der Navigation
		if n.Type == html.ElementNode && n.Data == "p" {
			text := extractTextFromNode(n)
			text = strings.TrimSpace(text)
			// Wenn der Text mit einer Zahl beginnt (wie "1. Synonyme"), überspringe
			if text != "" && !strings.HasPrefix(text, "1.") && !strings.HasPrefix(text, "2.") &&
				!strings.HasPrefix(text, "3.") && len(text) > 5 && len(text) < 100 {
				// Prüfe, ob es nicht nur Navigation ist
				textLower := strings.ToLower(text)
				if !strings.Contains(textLower, "impressum") && !strings.Contains(textLower, "copyright") &&
					!strings.Contains(textLower, "datenschutz") && !strings.Contains(textLower, "homepage") {
					title = text
					return
				}
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}

	traverse(doc)

	// Falls kein Titel gefunden, extrahiere aus URL
	if title == "" {
		// Versuche, den Titel aus dem ersten großen Text-Block zu extrahieren
		var firstPara *html.Node
		var findFirstPara func(*html.Node)
		findFirstPara = func(n *html.Node) {
			if firstPara != nil {
				return
			}
			if n.Type == html.ElementNode && n.Data == "p" {
				text := extractTextFromNode(n)
				text = strings.TrimSpace(text)
				if text != "" && len(text) > 5 && len(text) < 100 {
					firstPara = n
					return
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				findFirstPara(c)
			}
		}
		findFirstPara(doc)
		if firstPara != nil {
			title = extractTextFromNode(firstPara)
			title = strings.TrimSpace(title)
		}
	}

	return strings.TrimSpace(title)
}

// ExtractLemgoImageURLs extrahiert alle Bild-URLs von der Lemgo-Seite (keine PDFs)
// Folgt den Links zu den Bildern und sucht nach größeren Versionen
func ExtractLemgoImageURLs(doc *html.Node, pageURL string) []string {
	var imageLinks []string // Links, die zu Bildern führen
	seen := make(map[string]bool) // Verhindere Duplikate
	var traverse func(*html.Node)

	// Erste Durchlauf: Finde alle Links, die zu Bildern führen könnten
	traverse = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, attr := range n.Attr {
				if attr.Key == "href" {
					href := attr.Val
					// Suche nach Links zu Bildern (KEINE PDFs)
					if (strings.HasSuffix(href, ".jpg") || strings.HasSuffix(href, ".jpeg") ||
						strings.HasSuffix(href, ".png") || strings.HasSuffix(href, ".gif") ||
						strings.HasSuffix(href, ".webp")) && !strings.HasSuffix(href, ".pdf") {
						var absURL string
						if strings.HasPrefix(href, "http") {
							absURL = href
						} else if strings.HasPrefix(href, "/") {
							absURL = lemgoBaseURL + strings.TrimPrefix(href, "/")
						} else {
							baseURLParsed, _ := url.Parse(pageURL)
							resolved, _ := baseURLParsed.Parse(href)
							absURL = resolved.String()
						}
						// Füge nur hinzu, wenn noch nicht vorhanden
						if !seen[absURL] {
							seen[absURL] = true
							imageLinks = append(imageLinks, absURL)
						}
					}
				}
			}
		}

		// Suche auch nach img-Tags innerhalb von Links
		if n.Type == html.ElementNode && n.Data == "img" {
			// Prüfe, ob das img in einem Link ist
			parent := n.Parent
			for parent != nil {
				if parent.Type == html.ElementNode && parent.Data == "a" {
					for _, attr := range parent.Attr {
						if attr.Key == "href" {
							href := attr.Val
							// Wenn der Link zu einer Seite führt (nicht direkt zu einem Bild)
							if !strings.HasSuffix(href, ".jpg") && !strings.HasSuffix(href, ".jpeg") &&
								!strings.HasSuffix(href, ".png") && !strings.HasSuffix(href, ".gif") &&
								!strings.HasSuffix(href, ".webp") && !strings.HasSuffix(href, ".pdf") {
								var absURL string
								if strings.HasPrefix(href, "http") {
									absURL = href
								} else if strings.HasPrefix(href, "/") {
									absURL = lemgoBaseURL + strings.TrimPrefix(href, "/")
								} else {
									baseURLParsed, _ := url.Parse(pageURL)
									resolved, _ := baseURLParsed.Parse(href)
									absURL = resolved.String()
								}
								if !seen[absURL] {
									seen[absURL] = true
									imageLinks = append(imageLinks, absURL)
								}
							}
							break
						}
					}
					break
				}
				parent = parent.Parent
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}

	traverse(doc)

	// Zweite Durchlauf: Folge den Links und suche nach größeren Bildern
	var finalImageURLs []string
	for _, link := range imageLinks {
		// Wenn der Link direkt zu einem Bild führt, verwende ihn
		if strings.HasSuffix(strings.ToLower(link), ".jpg") || strings.HasSuffix(strings.ToLower(link), ".jpeg") ||
			strings.HasSuffix(strings.ToLower(link), ".png") || strings.HasSuffix(strings.ToLower(link), ".gif") ||
			strings.HasSuffix(strings.ToLower(link), ".webp") {
			finalImageURLs = append(finalImageURLs, link)
		} else {
			// Folge dem Link und suche nach größeren Bildern
			largerImage := findLargerImageOnPage(link)
			if largerImage != "" {
				finalImageURLs = append(finalImageURLs, largerImage)
			} else {
				// Falls kein größeres Bild gefunden, verwende den ursprünglichen Link
				// (falls er zu einem Bild führt)
				finalImageURLs = append(finalImageURLs, link)
			}
		}
	}

	return finalImageURLs
}

// findLargerImageOnPage folgt einem Link und sucht nach größeren Bildern
func findLargerImageOnPage(pageURL string) string {
	resp, err := http.Get(pageURL)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ""
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ""
	}

	// Konvertiere von Windows-1252 zu UTF-8
	decoder := charmap.Windows1252.NewDecoder()
	utf8Body, err := decoder.Bytes(body)
	if err != nil {
		utf8Body = body
	}

	doc, err := html.Parse(strings.NewReader(string(utf8Body)))
	if err != nil {
		return ""
	}

	var largestImage string
	var largestSize int64 = 0

	// Suche nach allen Bildern auf der Seite
	var traverse func(*html.Node)
	traverse = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "img" {
			for _, attr := range n.Attr {
				if attr.Key == "src" {
					src := attr.Val
					if src != "" && !strings.Contains(src, "spacer") && !strings.Contains(src, "pixel") &&
						!strings.HasSuffix(strings.ToLower(src), ".pdf") {
						var absURL string
						if strings.HasPrefix(src, "http") {
							absURL = src
						} else if strings.HasPrefix(src, "/") {
							absURL = lemgoBaseURL + strings.TrimPrefix(src, "/")
						} else {
							baseURLParsed, _ := url.Parse(pageURL)
							resolved, _ := baseURLParsed.Parse(src)
							absURL = resolved.String()
						}

						// Prüfe die Größe des Bildes (durch HTTP HEAD Request)
						if size := getImageSize(absURL); size > largestSize {
							largestSize = size
							largestImage = absURL
						}
					}
				}
			}
		}

		// Suche auch nach Links zu Bildern
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, attr := range n.Attr {
				if attr.Key == "href" {
					href := attr.Val
					if (strings.HasSuffix(href, ".jpg") || strings.HasSuffix(href, ".jpeg") ||
						strings.HasSuffix(href, ".png") || strings.HasSuffix(href, ".gif") ||
						strings.HasSuffix(href, ".webp")) && !strings.HasSuffix(href, ".pdf") {
						var absURL string
						if strings.HasPrefix(href, "http") {
							absURL = href
						} else if strings.HasPrefix(href, "/") {
							absURL = lemgoBaseURL + strings.TrimPrefix(href, "/")
						} else {
							baseURLParsed, _ := url.Parse(pageURL)
							resolved, _ := baseURLParsed.Parse(href)
							absURL = resolved.String()
						}

						// Prüfe die Größe des Bildes
						if size := getImageSize(absURL); size > largestSize {
							largestSize = size
							largestImage = absURL
						}
					}
				}
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}

	traverse(doc)

	return largestImage
}

// getImageSize macht einen HEAD Request, um die Größe eines Bildes zu ermitteln
func getImageSize(imageURL string) int64 {
	req, err := http.NewRequest("HEAD", imageURL, nil)
	if err != nil {
		return 0
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0
	}

	return resp.ContentLength
}

// ExtractLemgoStructuredText extrahiert strukturierten Text von der Lemgo-Seite
func ExtractLemgoStructuredText(doc *html.Node) string {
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
	var pastNav bool

	processNode = func(n *html.Node, skip bool) {
		if skip {
			return
		}

		// Überspringe Navigation
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, attr := range n.Attr {
				if attr.Key == "href" {
					href := attr.Val
					if strings.Contains(href, "impressum") || strings.Contains(href, "home") ||
						strings.Contains(href, "sitemap") || strings.Contains(href, "copyright") {
						skip = true
					}
				}
			}
		}

		// Nach der Navigation beginnen wir mit dem Inhalt
		if !pastNav {
			text := extractTextFromNode(n)
			textLower := strings.ToLower(text)
			if strings.Contains(textLower, "synonyme") || strings.Contains(textLower, "sortenbeschreibungen") {
				pastNav = true
			}
		}

		if !pastNav {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				processNode(c, skip)
			}
			return
		}

		// Überspringe Überschriften für Navigation
		if n.Type == html.ElementNode && (n.Data == "h1" || n.Data == "h2") {
			text := extractTextFromNode(n)
			textLower := strings.ToLower(text)
			if strings.Contains(textLower, "synonyme") || strings.Contains(textLower, "sortenbeschreibungen") ||
				strings.Contains(textLower, "fotos") {
				// Überspringe diese Überschriften
			} else {
				text = strings.TrimSpace(text)
				if text != "" {
					result.WriteString("**")
					result.WriteString(text)
					result.WriteString("**\n\n")
				}
			}
		}

		// Verarbeite Absätze
		if n.Type == html.ElementNode && n.Data == "p" {
			text := extractTextFromNode(n)
			text = strings.TrimSpace(text)
			if text != "" && !strings.HasPrefix(text, "1.") && !strings.HasPrefix(text, "2.") &&
				!strings.HasPrefix(text, "3.") && len(text) > 10 {
				// Prüfe, ob es nicht Navigation ist
				textLower := strings.ToLower(text)
				if !strings.Contains(textLower, "impressum") && !strings.Contains(textLower, "copyright") &&
					!strings.Contains(textLower, "datenschutz") && !strings.Contains(textLower, "homepage") &&
					!strings.Contains(textLower, "suchbegriff") {
					result.WriteString(text)
					result.WriteString("\n\n")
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

	return text
}

