// main.go
// Hauptlogik der Anwendung: Verwaltet Cache, Konfiguration, OAuth-Authentifizierung
// und koordiniert das Laden von Apfel-Seiten sowie das Posten zu Mastodon.
// Unterstützt einen Test-Modus, der Postings nur auf der Konsole ausgibt.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"math/rand"
)

const (
	cacheMaxAge = 24 * time.Hour // Cache ist 24 Stunden gültig
)

var (
	cacheFile = "apple_links_cache.json" // Wird in main() basierend auf Working Directory gesetzt
)

type Source string

const (
	SourceWURNL Source = "wurnl"
	SourceLemgo Source = "lemgo"
)

type MastodonStatus struct {
	Status      string   `json:"status"`
	MediaIDs    []string `json:"media_ids,omitempty"`
	SpoilerText string   `json:"spoiler_text,omitempty"`
	Visibility  string   `json:"visibility,omitempty"`
	Sensitive   bool     `json:"sensitive,omitempty"`
	InReplyToID string   `json:"in_reply_to_id,omitempty"`
}

type ApplePage struct {
	URL       string
	ImageURL  string   // Einzelnes Bild (für WURNL)
	ImageURLs []string // Mehrere Bilder (für Lemgo)
	Title     string
	Text      string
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
	// ObstdocBase ist die Basis-URL des obstdoc-Sortenverzeichnisses; leer
	// bedeutet defaultObstdocBase.
	ObstdocBase string `json:"obstdoc_base,omitempty"`
	// ObstdocArchivBase ist die Basis-URL des statischen obstdoc-Archivs mit
	// den data.json-Exporten; leer bedeutet defaultObstdocArchivBase.
	ObstdocArchivBase string `json:"obstdoc_archiv_base,omitempty"`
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
	testMode := flag.Bool("test", false, "Test-Modus: Posting wird nur auf Konsole ausgegeben, nicht zu Mastodon gesendet")
	dryRun := flag.Bool("dry-run", false, "Dry-Run-Modus: Posting wird nur auf Konsole ausgegeben, nicht zu Mastodon gesendet (Alias für -test)")
	sourceFlag := flag.String("source", "", "Quelle: 'wurnl' oder 'lemgo' (leer = zufällig)")
	flag.Parse()
	globalConfigPath = *configPath

	// Kombiniere test und dry-run Flags
	dryRunMode := *testMode || *dryRun

	// Setze Cache-Datei basierend auf Working Directory
	workDir, err := os.Getwd()
	if err == nil {
		cacheFile = filepath.Join(workDir, "apple_links_cache.json")
	}

	rand.Seed(time.Now().UnixNano())

	// Bestimme Quelle
	var source Source
	if *sourceFlag != "" {
		source = Source(*sourceFlag)
		if source != SourceWURNL && source != SourceLemgo {
			fmt.Fprintf(os.Stderr, "Ungültige Quelle: %s. Verwende 'wurnl' oder 'lemgo'\n", *sourceFlag)
			os.Exit(1)
		}
	} else {
		// Zufällige Auswahl
		if rand.Intn(2) == 0 {
			source = SourceWURNL
		} else {
			source = SourceLemgo
		}
	}

	fmt.Fprintf(os.Stderr, "Verwende Quelle: %s\n", source)

	var applePage *ApplePage
	var selectedLink string

	if source == SourceWURNL {
		// WURNL-Logik
		cacheFile = filepath.Join(workDir, "apple_links_cache_wurnl.json")
		var links []string
		links, err = loadLinksFromCache()
	if err != nil || len(links) == 0 {
		fmt.Fprintf(os.Stderr, "Cache nicht gefunden oder abgelaufen, lade Links von den Index-Seiten...\n")

		// Lade alle Index-Seiten und extrahiere alle Apfel-Seiten-Links
		var allLinks []string
			indexURLs := []string{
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
		for _, indexURL := range indexURLs {
			fmt.Fprintf(os.Stderr, "Durchsuche %s...\n", indexURL)
				pageLinks, err := ExtractAppleLinks(indexURL)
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

		// Wiederhole, bis eine Seite mit Bild gefunden wird
		maxAttempts := 10
		for attempt := 0; attempt < maxAttempts; attempt++ {
			// Wähle einen zufälligen Link
			selectedLink = links[rand.Intn(len(links))]
			fmt.Fprintf(os.Stderr, "Ausgewählte Seite: %s\n", selectedLink)

			// Lade die ausgewählte Seite
			applePage, err = FetchApplePage(selectedLink)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Fehler beim Laden der Apfel-Seite: %v\n", err)
				continue
			}

			// Prüfe, ob ein Bild vorhanden ist
			if applePage.ImageURL != "" {
				break // Bild gefunden, beende Schleife
			}

			fmt.Fprintf(os.Stderr, "Kein Bild gefunden, versuche erneut...\n")
			applePage = nil
		}

		if applePage == nil || applePage.ImageURL == "" {
			fmt.Fprintf(os.Stderr, "Fehler: Nach %d Versuchen keine Seite mit Bild gefunden\n", maxAttempts)
			os.Exit(1)
		}
	} else {
		// Lemgo-Logik
		cacheFile = filepath.Join(workDir, "apple_links_cache_lemgo.json")
		links, err := loadLinksFromCache()
		if err != nil || len(links) == 0 {
			fmt.Fprintf(os.Stderr, "Cache nicht gefunden oder abgelaufen, lade Links von der Index-Seite...\n")

			links, err = ExtractFruitLinks()
	if err != nil {
				fmt.Fprintf(os.Stderr, "Fehler beim Laden der Links: %v\n", err)
		os.Exit(1)
	}

			if len(links) == 0 {
				fmt.Fprintf(os.Stderr, "Keine Sorten-Links gefunden\n")
		os.Exit(1)
	}

			// Entferne Duplikate
			uniqueLinks := make(map[string]bool)
			uniqueLinksList := []string{}
			for _, link := range links {
				if !uniqueLinks[link] {
					uniqueLinks[link] = true
					uniqueLinksList = append(uniqueLinksList, link)
				}
			}
			links = uniqueLinksList

			fmt.Fprintf(os.Stderr, "Gesamt: %d eindeutige Sorten-Seiten gefunden\n", len(links))

			// Speichere Links im Cache
			if err := saveLinksToCache(links); err != nil {
				fmt.Fprintf(os.Stderr, "Warnung: Fehler beim Speichern des Caches: %v\n", err)
			} else {
				fmt.Fprintf(os.Stderr, "Links im Cache gespeichert\n")
			}
		} else {
			fmt.Fprintf(os.Stderr, "Links aus Cache geladen: %d eindeutige Sorten-Seiten\n", len(links))
		}

		// Wiederhole, bis eine Seite mit Bild gefunden wird
		maxAttempts := 10
		for attempt := 0; attempt < maxAttempts; attempt++ {
			// Wähle einen zufälligen Link
			selectedLink = links[rand.Intn(len(links))]
			fmt.Fprintf(os.Stderr, "Ausgewählte Seite: %s\n", selectedLink)

			// Lade die ausgewählte Seite
			applePage, err = FetchFruitPage(selectedLink)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Fehler beim Laden der Sorten-Seite: %v\n", err)
				continue
			}

			// Prüfe, ob ein Bild vorhanden ist (kein PDF)
			hasValidImage := false
			if len(applePage.ImageURLs) > 0 {
				// Prüfe, ob mindestens ein Bild kein PDF ist
				for _, imgURL := range applePage.ImageURLs {
					if !strings.HasSuffix(strings.ToLower(imgURL), ".pdf") {
						hasValidImage = true
						break
					}
				}
			} else if applePage.ImageURL != "" && !strings.HasSuffix(strings.ToLower(applePage.ImageURL), ".pdf") {
				hasValidImage = true
			}
			
			if hasValidImage {
				break // Bild gefunden, beende Schleife
			}

			fmt.Fprintf(os.Stderr, "Kein Bild gefunden, versuche erneut...\n")
			applePage = nil
		}

		if applePage == nil || applePage.ImageURL == "" {
			fmt.Fprintf(os.Stderr, "Fehler: Nach %d Versuchen keine Seite mit Bild gefunden\n", maxAttempts)
			os.Exit(1)
		}
	}

	// Lade Config (nur wenn nicht im Dry-Run-Modus)
	var config *Config
	if !dryRunMode {
		var err error
		config, err = loadConfig(*configPath)
	if err != nil {
			fmt.Fprintf(os.Stderr, "Fehler beim Laden der Config: %v\n", err)
			fmt.Fprintf(os.Stderr, "Bitte erstelle eine config.json-Datei basierend auf config.example.json\n")
			fmt.Fprintf(os.Stderr, "Hinweis: Im Test-Modus wird keine Config benötigt\n")
			os.Exit(1)
		}
					} else {
		// Erstelle eine leere Config für Test-Modus
		config = &Config{}
	}

	// Poste zu GoToSocial/Mastodon oder zeige im Dry-Run-Modus an
	if err := postToMastodon(config, applePage, dryRunMode); err != nil {
		fmt.Fprintf(os.Stderr, "Fehler beim Posten: %v\n", err)
		os.Exit(1)
	}

	if dryRunMode {
		fmt.Fprintf(os.Stderr, "Dry-Run-Modus: Posting wurde auf Konsole ausgegeben (nicht gesendet)\n")
			} else {
		fmt.Fprintf(os.Stderr, "Erfolgreich gepostet!\n")
	}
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
