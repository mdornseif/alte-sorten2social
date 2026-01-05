package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/text/encoding/charmap"
	"math/rand"
)

const (
	baseURL      = "https://library.wur.nl/speccol/fruitvrij/aepfel/"
	cacheFile    = "apple_links_cache.json"
	cacheMaxAge  = 24 * time.Hour // Cache ist 24 Stunden gültig
	configFile   = "config.json"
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
	Instance    string `json:"instance"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	ClientID    string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	AccessToken string `json:"access_token"`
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

func main() {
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
	config, err := loadConfig()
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

	// Extrahiere Text-Content (alle Text-Knoten, aufgeräumt)
	applePage.Text = extractText(doc)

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
		title = strings.TrimSpace(extractTextFromNode(firstPara))
	}

	return title
}

func extractText(doc *html.Node) string {
	var textBuilder strings.Builder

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

	// Sammle Text aus Absätzen, die nicht in Tabellen sind
	var collectText func(*html.Node, bool)
	var inNavTable bool
	var foundContent bool

	collectText = func(n *html.Node, inTable bool) {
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
				inTable = true
			}
		}

		// Wenn wir nach der Navigationstabelle sind, sammle Text
		if !inNavTable || foundContent {
			foundContent = true
			if n.Type == html.ElementNode && (n.Data == "p" || n.Data == "li") && !inTable {
				text := extractTextFromNode(n)
				text = strings.TrimSpace(text)
				// Überspringe leere Absätze und Navigations-Texte
				if text != "" &&
				   !strings.EqualFold(text, "HAUPTMENU") &&
				   !strings.EqualFold(text, "SORTENVERZEICHNIS") &&
				   !strings.EqualFold(text, "VORIGE") &&
				   !strings.EqualFold(text, "NÄCHSTE") {
					textBuilder.WriteString(text)
					textBuilder.WriteString(" ")
				}
			}
		}

		// Setze inTable-Flag zurück nach der Tabelle
		if inNavTable && n.Type == html.ElementNode && n.Data != "table" && n.Parent != nil {
			if n.Parent.Data == "body" || (n.Parent.Parent != nil && n.Parent.Parent.Data == "body") {
				inTable = false
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			collectText(c, inTable)
		}
	}

	collectText(bodyNode, false)

	text := strings.TrimSpace(textBuilder.String())
	// Entferne überflüssige Leerzeichen
	text = strings.Join(strings.Fields(text), " ")

	// Begrenze die Länge (Mastodon hat ein Limit von 5000 Zeichen)
	if len(text) > 2000 {
		text = text[:2000] + "..."
	}

	return text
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

func loadConfig() (*Config, error) {
	data, err := os.ReadFile(configFile)
	if err != nil {
		return nil, fmt.Errorf("Fehler beim Lesen der Config-Datei: %w", err)
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("Fehler beim Parsen der Config-Datei: %w", err)
	}

	if config.Instance == "" || config.Username == "" || config.Password == "" {
		return nil, fmt.Errorf("Config-Datei unvollständig: instance, username und password müssen gesetzt sein")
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
	}

	// Hole Access Token
	token, err := getAccessToken(config)
	if err != nil {
		return fmt.Errorf("Fehler beim Abrufen des Access Tokens: %w", err)
	}

	config.AccessToken = token.AccessToken

	// Speichere Config mit Token
	if err := saveConfig(config); err != nil {
		fmt.Fprintf(os.Stderr, "Warnung: Fehler beim Speichern der Config: %v\n", err)
	}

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

func getAccessToken(config *Config) (*OAuthToken, error) {
	tokenURL := strings.TrimSuffix(config.Instance, "/") + "/oauth/token"

	formData := url.Values{}
	formData.Set("grant_type", "password")
	formData.Set("client_id", config.ClientID)
	formData.Set("client_secret", config.ClientSecret)
	formData.Set("username", config.Username)
	formData.Set("password", config.Password)
	formData.Set("scope", "read write")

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

func saveConfig(config *Config) error {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(configFile, data, 0600)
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

	// Baue Status-Text
	var statusBuilder strings.Builder
	if applePage.Title != "" {
		statusBuilder.WriteString(applePage.Title)
		statusBuilder.WriteString("\n\n")
	}
	if applePage.Text != "" {
		statusBuilder.WriteString(applePage.Text)
		statusBuilder.WriteString("\n\n")
	}
	statusBuilder.WriteString(applePage.URL)

	status := MastodonStatus{
		Status:     statusBuilder.String(),
		Visibility: "public",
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
