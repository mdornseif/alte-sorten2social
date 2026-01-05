package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"math/rand"

	"golang.org/x/net/html"
	"golang.org/x/text/encoding/charmap"
)

const (
	baseURL     = "https://library.wur.nl/speccol/fruitvrij/aepfel/"
	cacheMaxAge = 24 * time.Hour // Cache ist 24 Stunden gültig
)

var (
	cacheFile = "apple_links_cache.json" // Wird in main() basierend auf Working Directory gesetzt
)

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

type MastodonStatus struct {
	Status      string   `json:"status"`
	MediaIDs    []string `json:"media_ids,omitempty"`
	SpoilerText string   `json:"spoiler_text,omitempty"`
	Visibility  string   `json:"visibility,omitempty"`
	Sensitive   bool     `json:"sensitive,omitempty"`
}

type ApplePage struct {
	URL      string
	ImageURL string
	Title    string
	Text     string
}

type LinkCache struct {
	Links     []string  `json:"links"`
	Timestamp time.Time `json:"timestamp"`
}

type Config struct {
	Instance     string `json:"instance"`
	Username     string `json:"username"`
	Email        string `json:"email,omitempty"`
	Password     string `json:"password"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	AccessToken  string `json:"access_token"`
}

type OAuthApp struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Secret string `json:"secret"`
}

type OAuthToken struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	Scope       string `json:"scope"`
	CreatedAt   int64  `json:"created_at"`
}

type MediaAttachment struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	URL         string `json:"url"`
	PreviewURL  string `json:"preview_url"`
	TextURL     string `json:"text_url"`
	Description string `json:"description"`
}

var globalConfigPath string

func main() {
	// Parse command line flags
	configPath := flag.String("config", "config.json", "Pfad zur Konfigurationsdatei")
	flag.Parse()
	globalConfigPath = *configPath

	// Setze Cache-Datei basierend auf Working Directory
	workDir, err := os.Getwd()
	if err == nil {
		cacheFile = filepath.Join(workDir, "apple_links_cache.json")
	}

	rand.Seed(time.Now().UnixNano())

	// Versuche, Links aus dem Cache zu laden
	links, err := loadLinksFromCache()
	if err != nil || len(links) == 0 {
		fmt.Fprintf(os.Stderr, "Cache nicht gefunden oder abgelaufen, lade Links von den Index-Seiten...\n")

		// Lade alle Index-Seiten und extrahiere alle Apfel-Seiten-Links
		var allLinks []string
		for _, indexURL := range indexURLs {
			fmt.Fprintf(os.Stderr, "Durchsuche %s...\n", indexURL)
			pageLinks, err := extractAppleLinks(indexURL)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Warnung: Fehler beim Laden von %s: %v\n", indexURL, err)
				continue
			}
			allLinks = append(allLinks, pageLinks...)
			fmt.Fprintf(os.Stderr, "  %d Links gefunden\n", len(pageLinks))
		}

		if len(allLinks) == 0 {
			fmt.Fprintf(os.Stderr, "Keine Apfel-Links gefunden\n")
			os.Exit(1)
		}

		// Entferne Duplikate
		uniqueLinks := make(map[string]bool)
		links = []string{}
		for _, link := range allLinks {
			if !uniqueLinks[link] {
				uniqueLinks[link] = true
				links = append(links, link)
			}
		}

		fmt.Fprintf(os.Stderr, "Gesamt: %d eindeutige Apfel-Seiten gefunden\n", len(links))

		// Speichere Links im Cache
		if err := saveLinksToCache(links); err != nil {
			fmt.Fprintf(os.Stderr, "Warnung: Fehler beim Speichern des Caches: %v\n", err)
		} else {
			fmt.Fprintf(os.Stderr, "Links im Cache gespeichert\n")
		}
	} else {
		fmt.Fprintf(os.Stderr, "Links aus Cache geladen: %d eindeutige Apfel-Seiten\n", len(links))
	}

	// Wähle einen zufälligen Link
	selectedLink := links[rand.Intn(len(links))]
	fmt.Fprintf(os.Stderr, "Ausgewählte Seite: %s\n", selectedLink)

	// Lade die ausgewählte Seite
	applePage, err := fetchApplePage(selectedLink)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Fehler beim Laden der Apfel-Seite: %v\n", err)
		os.Exit(1)
	}

	// Lade Config
	config, err := loadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Fehler beim Laden der Config: %v\n", err)
		fmt.Fprintf(os.Stderr, "Bitte erstelle eine config.json-Datei basierend auf config.example.json\n")
		os.Exit(1)
	}

	// Poste zu GoToSocial/Mastodon
	if err := postToMastodon(config, applePage); err != nil {
		fmt.Fprintf(os.Stderr, "Fehler beim Posten: %v\n", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stderr, "Erfolgreich gepostet!\n")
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

func truncateStatusText(text string, maxLength int) string {
	if len(text) <= maxLength {
		return text
	}

	// Finde und trenne die URL vom Rest (URL muss IMMER erhalten bleiben)
	paragraphs := strings.Split(text, "\n\n")
	var urlPara string
	var contentParagraphs []string
	
	// Suche nach URL (letzter Absatz, der mit http beginnt)
	for i := len(paragraphs) - 1; i >= 0; i-- {
		trimmed := strings.TrimSpace(paragraphs[i])
		if strings.HasPrefix(trimmed, "http") {
			urlPara = paragraphs[i]
			contentParagraphs = paragraphs[:i]
			break
		}
	}
	
	// Falls keine URL gefunden, behandle alle Absätze als Content
	if urlPara == "" {
		contentParagraphs = paragraphs
	}

	// Reihenfolge der zu entfernenden Absätze
	paragraphsToRemove := []string{
		"**Literatur und Synonyme**",
		"**Literatur und Synonyme:**",
		"**Schale**",
		"**Schale:**",
		"**Stiel**",
		"**Stiel:**",
		"**Kelch**",
		"**Kelch:**",
		"**Kernhaus**",
		"**Kernhaus:**",
		"**Fleisch**",
		"**Fleisch:**",
		"**Gestalt**",
		"**Gestalt:**",
	}
	
	// Entferne Absätze in der angegebenen Reihenfolge (nur aus Content, nicht aus URL)
	for _, marker := range paragraphsToRemove {
		var filteredParagraphs []string
		skipNext := false
		for _, para := range contentParagraphs {
			trimmed := strings.TrimSpace(para)
			
			// Leere Absätze überspringen, wenn skipNext aktiv ist
			if skipNext && trimmed == "" {
				continue
			}
			
			// Prüfe, ob dieser Absatz mit dem Marker beginnt
			if strings.HasPrefix(trimmed, marker) {
				// Überspringe diesen Absatz und markiere, dass der nächste auch übersprungen werden soll (falls es eine Liste ist)
				skipNext = true
				continue
			}
			
			// Wenn der vorherige Absatz entfernt wurde, prüfe ob dieser eine Liste ist
			if skipNext {
				// Prüfe, ob dieser Absatz eine nummerierte Liste ist (beginnt mit Zahl)
				if len(trimmed) > 0 {
					firstChar := trimmed[0]
					if firstChar >= '0' && firstChar <= '9' {
						// Dies ist eine Liste, überspringe sie auch
						continue
					}
				}
				// Wenn eine neue Überschrift (beginnt mit **), stoppe das Überspringen
				if strings.HasPrefix(trimmed, "**") {
					skipNext = false
				} else {
					// Weiterhin überspringen, da dies noch zum vorherigen Abschnitt gehört
					continue
				}
			}
			
			filteredParagraphs = append(filteredParagraphs, para)
		}
		contentParagraphs = filteredParagraphs
		
		// Rekonstruiere Text mit URL
		if urlPara != "" {
			text = strings.Join(contentParagraphs, "\n\n") + "\n\n" + urlPara
		} else {
			text = strings.Join(contentParagraphs, "\n\n")
		}
		
		// Prüfe nach jeder Entfernung, ob der Text kurz genug ist
		if len(text) <= maxLength {
			break
		}
	}

	// Wenn immer noch zu lang, entferne Absätze vom Ende (URL bleibt IMMER erhalten)
	if len(text) > maxLength {
		// Berechne verfügbaren Platz für Content (URL muss Platz haben)
		urlLen := 0
		if urlPara != "" {
			urlLen = len(urlPara) + 2 // +2 für \n\n
		}
		availableLength := maxLength - urlLen
		
		// Entferne Absätze vom Ende, bis der Text kurz genug ist
		for len(contentParagraphs) > 0 {
			// Rekonstruiere Text mit aktuellen Absätzen
			var testText string
			if urlPara != "" {
				testText = strings.Join(contentParagraphs, "\n\n") + "\n\n" + urlPara
			} else {
				testText = strings.Join(contentParagraphs, "\n\n")
			}
			
			if len(testText) <= maxLength {
				text = testText
				break
			}
			
			// Text ist noch zu lang, entferne letzten Content-Absatz
			if len(contentParagraphs) > 1 {
				contentParagraphs = contentParagraphs[:len(contentParagraphs)-1]
			} else {
				// Nur noch ein Absatz übrig, kürze ihn
				if availableLength > 0 && len(contentParagraphs[0]) > availableLength {
					contentParagraphs[0] = contentParagraphs[0][:availableLength-3] + "..."
				}
				// Rekonstruiere finalen Text (URL wird immer hinzugefügt)
				if urlPara != "" {
					text = strings.Join(contentParagraphs, "\n\n") + "\n\n" + urlPara
				} else {
					text = strings.Join(contentParagraphs, "\n\n")
					if len(text) > maxLength {
						text = text[:maxLength]
					}
				}
				break
			}
		}
		
		// Finale Rekonstruktion: Stelle sicher, dass URL IMMER enthalten ist
		if urlPara != "" {
			if len(contentParagraphs) > 0 {
				text = strings.Join(contentParagraphs, "\n\n") + "\n\n" + urlPara
			} else {
				// Keine Content-Absätze mehr, nur URL (muss erhalten bleiben)
				text = urlPara
			}
			
			// Falls immer noch zu lang, kürze Content weiter (aber behalte URL)
			if len(text) > maxLength {
				availableLength = maxLength - urlLen
				if availableLength > 0 && len(contentParagraphs) > 0 {
					// Kürze den letzten Absatz
					lastIdx := len(contentParagraphs) - 1
					if len(contentParagraphs[lastIdx]) > availableLength {
						contentParagraphs[lastIdx] = contentParagraphs[lastIdx][:availableLength-3] + "..."
					}
					text = strings.Join(contentParagraphs, "\n\n") + "\n\n" + urlPara
				} else {
					// Kein Platz für Content, nur URL (muss erhalten bleiben)
					text = urlPara
					if len(text) > maxLength {
						text = text[:maxLength]
					}
				}
			}
		} else {
			// Keine URL, kürze einfach
			if len(text) > maxLength {
				text = text[:maxLength]
			}
		}
	}
	
	// Finale Sicherheitsprüfung: URL muss IMMER enthalten sein, wenn sie ursprünglich vorhanden war
	if urlPara != "" && !strings.Contains(text, urlPara) {
		// URL fehlt - füge sie wieder hinzu
		urlLen := len(urlPara) + 2
		availableLength := maxLength - urlLen
		if availableLength > 0 {
			if len(text) > availableLength {
				text = text[:availableLength-3] + "..."
			}
			text = text + "\n\n" + urlPara
		} else {
			text = urlPara
			if len(text) > maxLength {
				text = text[:maxLength]
			}
		}
	}

	return text
}

func removeDuplicateLinesInLiteraturSection(text string) string {
	// Finde den "Literatur und Synonyme:" Abschnitt
	literaturMarker := "**Literatur und Synonyme**"
	literaturMarkerAlt := "**Literatur und Synonyme:**"
	
	var markerIdx int = -1
	var markerLen int
	
	// Suche nach dem Marker
	if idx := strings.Index(text, literaturMarker); idx != -1 {
		markerIdx = idx
		markerLen = len(literaturMarker)
	} else if idx := strings.Index(text, literaturMarkerAlt); idx != -1 {
		markerIdx = idx
		markerLen = len(literaturMarkerAlt)
	}
	
	if markerIdx == -1 {
		return text
	}
	
	// Teile den Text in Teile vor und nach dem Marker
	beforeLiteratur := text[:markerIdx+markerLen]
	afterMarker := text[markerIdx+markerLen:]
	
	// Finde das Ende des Abschnitts (nächste Überschrift)
	lines := strings.Split(afterMarker, "\n")
	var literaturLines []string
	var afterLiteratur []string
	inLiteratur := true
	
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		
		// Prüfe, ob dies eine neue Überschrift ist (beginnt mit "**" und ist nicht "Literatur")
		if inLiteratur && trimmed != "" && strings.HasPrefix(trimmed, "**") && !strings.Contains(trimmed, "Literatur") {
			// Neue Überschrift gefunden, Abschnitt endet hier
			inLiteratur = false
		}
		
		if inLiteratur {
			literaturLines = append(literaturLines, line)
		} else {
			afterLiteratur = append(afterLiteratur, line)
		}
	}
	
	if len(literaturLines) == 0 {
		return text
	}
	
	// Entferne Duplikate aus literaturLines (behalte Reihenfolge)
	var deduplicatedLines []string
	seen := make(map[string]bool)
	
	// Hilfsfunktion zum Normalisieren einer Zeile (entfernt führende Nummern)
	normalizeLine := func(line string) string {
		trimmed := strings.TrimSpace(line)
		// Entferne führende Nummerierung (z.B. "1. ", "2. ", etc.)
		if len(trimmed) > 0 {
			// Prüfe auf Muster wie "1. ", "2. ", "10. " etc.
			parts := strings.SplitN(trimmed, ". ", 2)
			if len(parts) == 2 {
				// Prüfe, ob der erste Teil nur Ziffern enthält
				if len(parts[0]) > 0 && len(parts[0]) <= 3 {
					allDigits := true
					for _, r := range parts[0] {
						if r < '0' || r > '9' {
							allDigits = false
							break
						}
					}
					if allDigits {
						return strings.TrimSpace(parts[1])
					}
				}
			}
		}
		return trimmed
	}
	
	for _, line := range literaturLines {
		trimmed := strings.TrimSpace(line)
		// Leere Zeilen immer behalten
		if trimmed == "" {
			deduplicatedLines = append(deduplicatedLines, line)
			continue
		}
		// Normalisiere die Zeile für den Vergleich
		normalized := normalizeLine(trimmed)
		// Für nicht-leere Zeilen: nur hinzufügen, wenn noch nicht gesehen
		if !seen[normalized] {
			seen[normalized] = true
			deduplicatedLines = append(deduplicatedLines, line)
		}
	}
	
	// Rekonstruiere den Text
	literaturSection := strings.Join(deduplicatedLines, "\n")
	afterSection := strings.Join(afterLiteratur, "\n")
	
	result := beforeLiteratur + literaturSection
	if afterSection != "" {
		result += "\n" + afterSection
	}
	
	return result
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

func loadLinksFromCache() ([]string, error) {
	data, err := os.ReadFile(cacheFile)
	if err != nil {
		return nil, err
	}

	var cache LinkCache
	if err := json.Unmarshal(data, &cache); err != nil {
		return nil, err
	}

	// Prüfe, ob der Cache noch gültig ist
	if time.Since(cache.Timestamp) > cacheMaxAge {
		return nil, fmt.Errorf("Cache abgelaufen")
	}

	return cache.Links, nil
}

func saveLinksToCache(links []string) error {
	cache := LinkCache{
		Links:     links,
		Timestamp: time.Now(),
	}

	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return fmt.Errorf("Fehler beim Marshalling des Caches: %w", err)
	}

	if err := os.WriteFile(cacheFile, data, 0644); err != nil {
		return fmt.Errorf("Fehler beim Schreiben der Cache-Datei: %w", err)
	}

	return nil
}

func loadConfig(configPath string) (*Config, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("Fehler beim Lesen der Config-Datei: %w", err)
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("Fehler beim Parsen der Config-Datei: %w", err)
	}

	if config.Instance == "" || config.Username == "" {
		return nil, fmt.Errorf("Config-Datei unvollständig: instance und username müssen gesetzt sein")
	}

	return &config, nil
}

func ensureAccessToken(config *Config) error {
	if config.AccessToken != "" {
		return nil
	}

	// Erstelle OAuth-App falls nicht vorhanden
	if config.ClientID == "" || config.ClientSecret == "" {
		app, err := createOAuthApp(config)
		if err != nil {
			return fmt.Errorf("Fehler beim Erstellen der OAuth-App: %w", err)
		}
		config.ClientID = app.ID
		config.ClientSecret = app.Secret
		if err := saveConfig(config, globalConfigPath); err != nil {
			fmt.Fprintf(os.Stderr, "Warnung: Fehler beim Speichern der Config: %v\n", err)
		}
	}

	// Hole Authorization URL
	authURL, err := getAuthorizationURL(config)
	if err != nil {
		return fmt.Errorf("Fehler beim Erstellen der Authorization URL: %w", err)
	}

	fmt.Fprintf(os.Stderr, "\n=== OAuth-Authentifizierung erforderlich ===\n")
	fmt.Fprintf(os.Stderr, "1. Öffne diese URL in deinem Browser:\n")
	fmt.Fprintf(os.Stderr, "   %s\n\n", authURL)
	fmt.Fprintf(os.Stderr, "2. Melde dich an und autorisiere die Anwendung\n")
	fmt.Fprintf(os.Stderr, "3. Kopiere den Authorization Code aus der URL oder der angezeigten Seite\n")
	fmt.Fprintf(os.Stderr, "4. Gib den Code hier ein:\n")
	fmt.Fprintf(os.Stderr, "Authorization Code: ")

	var authCode string
	fmt.Scanln(&authCode)

	if authCode == "" {
		return fmt.Errorf("Kein Authorization Code eingegeben")
	}

	// Tausche Code gegen Token
	token, err := getAccessToken(config, authCode)
	if err != nil {
		return fmt.Errorf("Fehler beim Abrufen des Access Tokens: %w", err)
	}

	config.AccessToken = token.AccessToken

	// Speichere Config mit Token
	if err := saveConfig(config, globalConfigPath); err != nil {
		fmt.Fprintf(os.Stderr, "Warnung: Fehler beim Speichern der Config: %v\n", err)
	}

	fmt.Fprintf(os.Stderr, "Access Token erfolgreich gespeichert!\n\n")
	return nil
}

func createOAuthApp(config *Config) (*OAuthApp, error) {
	appURL := strings.TrimSuffix(config.Instance, "/") + "/api/v1/apps"

	formData := url.Values{}
	formData.Set("client_name", "alte-sorten2social")
	formData.Set("redirect_uris", "urn:ietf:wg:oauth:2.0:oob")
	formData.Set("scopes", "read write")

	resp, err := http.PostForm(appURL, formData)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("HTTP-Status nicht OK: %d, Body: %s", resp.StatusCode, string(body))
	}

	var app OAuthApp
	if err := json.NewDecoder(resp.Body).Decode(&app); err != nil {
		return nil, err
	}

	return &app, nil
}

func getAuthorizationURL(config *Config) (string, error) {
	authURL := strings.TrimSuffix(config.Instance, "/") + "/oauth/authorize"

	params := url.Values{}
	params.Set("response_type", "code")
	params.Set("client_id", config.ClientID)
	params.Set("redirect_uri", "urn:ietf:wg:oauth:2.0:oob")
	params.Set("scope", "read write")

	return authURL + "?" + params.Encode(), nil
}

func getAccessToken(config *Config, authCode string) (*OAuthToken, error) {
	tokenURL := strings.TrimSuffix(config.Instance, "/") + "/oauth/token"

	formData := url.Values{}
	formData.Set("grant_type", "authorization_code")
	formData.Set("client_id", config.ClientID)
	formData.Set("client_secret", config.ClientSecret)
	formData.Set("code", authCode)
	formData.Set("redirect_uri", "urn:ietf:wg:oauth:2.0:oob")

	resp, err := http.PostForm(tokenURL, formData)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("HTTP-Status nicht OK: %d, Body: %s", resp.StatusCode, string(body))
	}

	var token OAuthToken
	if err := json.NewDecoder(resp.Body).Decode(&token); err != nil {
		return nil, err
	}

	return &token, nil
}

func saveConfig(config *Config, configPath string) error {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(configPath, data, 0600)
}

func uploadMedia(config *Config, imageURL string) (string, error) {
	// Lade das Bild
	resp, err := http.Get(imageURL)
	if err != nil {
		return "", fmt.Errorf("Fehler beim Laden des Bildes: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP-Status nicht OK beim Laden des Bildes: %d", resp.StatusCode)
	}

	imageData, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("Fehler beim Lesen der Bilddaten: %w", err)
	}

	// Erstelle multipart/form-data Request
	var requestBody bytes.Buffer
	writer := multipart.NewWriter(&requestBody)

	// Füge Datei hinzu
	part, err := writer.CreateFormFile("file", filepath.Base(imageURL))
	if err != nil {
		return "", err
	}
	if _, err := part.Write(imageData); err != nil {
		return "", err
	}

	// Optional: Beschreibung
	writer.WriteField("description", "Apfel-Sorte")

	if err := writer.Close(); err != nil {
		return "", err
	}

	// POST zu /api/v1/media
	mediaURL := strings.TrimSuffix(config.Instance, "/") + "/api/v1/media"
	req, err := http.NewRequest("POST", mediaURL, &requestBody)
	if err != nil {
		return "", err
	}

	req.Header.Set("Authorization", "Bearer "+config.AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := &http.Client{Timeout: 30 * time.Second}
	resp2, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK && resp2.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(resp2.Body)
		return "", fmt.Errorf("HTTP-Status nicht OK beim Upload: %d, Body: %s", resp2.StatusCode, string(body))
	}

	var media MediaAttachment
	if err := json.NewDecoder(resp2.Body).Decode(&media); err != nil {
		return "", err
	}

	return media.ID, nil
}

func postToMastodon(config *Config, applePage *ApplePage) error {
	// Stelle sicher, dass wir ein Access Token haben
	if err := ensureAccessToken(config); err != nil {
		return err
	}

	// Baue Status-Text in Markdown-Format
	var statusBuilder strings.Builder

	// Titel als Überschrift
	if applePage.Title != "" {
		statusBuilder.WriteString("## ")
		statusBuilder.WriteString(applePage.Title)
		statusBuilder.WriteString("\n\n")
	}

	// Text (bereits mit Absätzen formatiert)
	if applePage.Text != "" {
		// Entferne den Titel am Anfang des Textes, falls vorhanden
		text := applePage.Text
		if applePage.Title != "" {
			// Entferne den Titel, wenn er am Anfang des Textes steht
			titleLower := strings.ToLower(strings.TrimSpace(applePage.Title))
			textLower := strings.ToLower(text)

			// Prüfe verschiedene Varianten: mit/ohne Punkt, mit/ohne Leerzeichen
			titleWithDot := titleLower + "."
			titleWithDotSpace := titleLower + ". "

			// Entferne Titel-Varianten
			if strings.HasPrefix(textLower, titleWithDotSpace) {
				text = strings.TrimSpace(text[len(titleWithDotSpace):])
			} else if strings.HasPrefix(textLower, titleWithDot) {
				text = strings.TrimSpace(text[len(titleWithDot):])
			} else if strings.HasPrefix(textLower, titleLower+" ") {
				text = strings.TrimSpace(text[len(titleLower)+1:])
			} else if strings.HasPrefix(textLower, titleLower) {
				text = strings.TrimSpace(text[len(titleLower):])
			}

			// Entferne auch mögliche Referenz-Zeile(n) danach
			lines := strings.Split(text, "\n\n")
			var filteredLines []string
			skipUntilContent := true
			for _, line := range lines {
				lineTrimmed := strings.TrimSpace(line)
				if skipUntilContent {
					if isHeaderReference(lineTrimmed) || lineTrimmed == "" {
						continue
					}
					skipUntilContent = false
				}
				filteredLines = append(filteredLines, line)
			}
			text = strings.Join(filteredLines, "\n\n")
		}

		if text != "" {
			statusBuilder.WriteString(text)
			statusBuilder.WriteString("\n\n")
		}
	}

	// Link am Ende
	statusBuilder.WriteString(applePage.URL)

	statusText := statusBuilder.String()
	
	// Kürze den Text auf maximal 500 Zeichen
	statusText = truncateStatusText(statusText, 500)

	status := MastodonStatus{
		Status:     statusText,
		Visibility: "public", // Öffentlich, boostbar und quotierbar
		Sensitive:  false,    // Keine Content-Warnung
	}

	// Lade und upload Bild, falls vorhanden
	if applePage.ImageURL != "" {
		fmt.Fprintf(os.Stderr, "Lade Bild von %s...\n", applePage.ImageURL)
		mediaID, err := uploadMedia(config, applePage.ImageURL)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warnung: Fehler beim Upload des Bildes: %v\n", err)
		} else {
			status.MediaIDs = []string{mediaID}
			fmt.Fprintf(os.Stderr, "Bild erfolgreich hochgeladen (ID: %s)\n", mediaID)
		}
	}

	// POST Status
	statusURL := strings.TrimSuffix(config.Instance, "/") + "/api/v1/statuses"
	jsonData, err := json.Marshal(status)
	if err != nil {
		return fmt.Errorf("Fehler beim Marshalling des Status: %w", err)
	}

	req, err := http.NewRequest("POST", statusURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}

	req.Header.Set("Authorization", "Bearer "+config.AccessToken)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP-Status nicht OK beim Posten: %d, Body: %s", resp.StatusCode, string(body))
	}

	var postedStatus map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&postedStatus); err != nil {
		return err
	}

	if id, ok := postedStatus["id"].(string); ok {
		fmt.Fprintf(os.Stderr, "Status gepostet: %s/statuses/%s\n", config.Instance, id)
	}

	return nil
}
