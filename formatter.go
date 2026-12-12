// formatter.go
// Text-Aufbereitung und Mastodon-Posting: Formatiert extrahierte Daten für Mastodon,
// entfernt Duplikate in der "Literatur und Synonyme"-Sektion, kürzt Texte auf maximal
// 500 Zeichen durch selektive Entfernung von Absätzen, lädt Bilder hoch und postet
// Status-Updates zu Mastodon/GoToSocial.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"math/rand"
)

func RemoveDuplicateLinesInLiteraturSection(text string) string {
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

func formatStatusText(applePage *ApplePage) string {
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

			// Entferne Titel-Varianten (auch mit Markdown-Formatierung)
			// Prüfe zuerst auf **Titel** oder **Titel**:
			boldTitle := "**" + applePage.Title + "**"
			boldTitleColon := "**" + applePage.Title + "**"
			if strings.HasPrefix(text, boldTitleColon+":") {
				text = strings.TrimSpace(text[len(boldTitleColon)+1:])
			} else if strings.HasPrefix(text, boldTitle) {
				text = strings.TrimSpace(text[len(boldTitle):])
			} else if strings.HasPrefix(textLower, titleWithDotSpace) {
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
					// Prüfe auch auf **Titel** in der Zeile
					lineLower := strings.ToLower(lineTrimmed)
					// Prüfe, ob die Zeile nur der Titel ist (mit oder ohne Markdown)
					lineTitleLower := strings.ToLower(strings.TrimSpace(strings.Trim(lineTrimmed, "*")))
					if lineTrimmed == boldTitle || lineTrimmed == boldTitleColon ||
						strings.HasPrefix(lineLower, strings.ToLower(boldTitle)) ||
						lineTitleLower == titleLower || lineTrimmed == "" {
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

	return statusText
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

func postToMastodon(config *Config, applePage *ApplePage, testMode bool) error {
	// Stelle sicher, dass wir ein Access Token haben (nur im normalen Modus)
	if !testMode {
		if err := ensureAccessToken(config); err != nil {
			return err
		}
	}

	// Formatiere Status-Text
	statusText := formatStatusText(applePage)

	status := MastodonStatus{
		Status:     statusText,
		Visibility: "public", // Öffentlich, boostbar und quotierbar
		Sensitive:  false,    // Keine Content-Warnung
	}

	// Lade und upload Bild(er), falls vorhanden
	var imageURLsToUpload []string
	if len(applePage.ImageURLs) > 0 {
		// Verwende alle Bilder von Lemgo, aber maximal 6 (zufällige Auswahl)
		maxImages := 6
		if len(applePage.ImageURLs) > maxImages {
			// Erstelle eine Kopie der Liste für zufällige Auswahl
			allImages := make([]string, len(applePage.ImageURLs))
			copy(allImages, applePage.ImageURLs)
			
			// Mische die Liste zufällig
			rand.Shuffle(len(allImages), func(i, j int) {
				allImages[i], allImages[j] = allImages[j], allImages[i]
			})
			
			// Nimm die ersten 6 (nach dem Mischen)
			imageURLsToUpload = allImages[:maxImages]
			fmt.Fprintf(os.Stderr, "Hinweis: %d Bilder gefunden, verwende zufällige Auswahl von %d\n", len(applePage.ImageURLs), maxImages)
		} else {
			imageURLsToUpload = applePage.ImageURLs
		}
	} else if applePage.ImageURL != "" {
		// Verwende einzelnes Bild von WURNL
		imageURLsToUpload = []string{applePage.ImageURL}
	}

	if len(imageURLsToUpload) > 0 {
		if testMode {
			totalImages := len(imageURLsToUpload)
			if len(applePage.ImageURLs) > 6 {
				fmt.Fprintf(os.Stderr, "[TEST-MODUS] %d Bilder gefunden, %d würden geladen werden (zufällige Auswahl, max. 6):\n", len(applePage.ImageURLs), totalImages)
			} else {
				fmt.Fprintf(os.Stderr, "[TEST-MODUS] %d Bild(er) würden geladen werden:\n", totalImages)
			}
			for i, imgURL := range imageURLsToUpload {
				fmt.Fprintf(os.Stderr, "  [%d] %s\n", i+1, imgURL)
			}
		} else {
			var mediaIDs []string
			for i, imgURL := range imageURLsToUpload {
				fmt.Fprintf(os.Stderr, "Lade Bild %d/%d von %s...\n", i+1, len(imageURLsToUpload), imgURL)
				mediaID, err := uploadMedia(config, imgURL)
				if err != nil {
					fmt.Fprintf(os.Stderr, "Warnung: Fehler beim Upload des Bildes %d: %v\n", i+1, err)
				} else {
					mediaIDs = append(mediaIDs, mediaID)
					fmt.Fprintf(os.Stderr, "Bild %d erfolgreich hochgeladen (ID: %s)\n", i+1, mediaID)
				}
			}
			if len(mediaIDs) > 0 {
				status.MediaIDs = mediaIDs
			}
		}
	}

	// Im Test-Modus: Ausgabe auf Konsole
	if testMode {
		fmt.Println("=== TEST-MODUS: Posting würde folgendermaßen aussehen ===")
		fmt.Println()
		fmt.Println(statusText)
		fmt.Println()
		if len(imageURLsToUpload) > 0 {
			if len(applePage.ImageURLs) > 6 {
				fmt.Printf("Bild-URLs (%d gefunden, %d werden verwendet, zufällige Auswahl, max. 6):\n", len(applePage.ImageURLs), len(imageURLsToUpload))
			} else {
				fmt.Printf("Bild-URLs (%d):\n", len(imageURLsToUpload))
			}
			for i, imgURL := range imageURLsToUpload {
				fmt.Printf("  [%d] %s\n", i+1, imgURL)
			}
		} else if applePage.ImageURL != "" {
			fmt.Printf("Bild-URL: %s\n", applePage.ImageURL)
		}
		fmt.Println()
		fmt.Println("=== JSON, das zu GoToSocial gepostet würde ===")
		jsonData, err := json.MarshalIndent(status, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Fehler beim Marshalling des JSON: %v\n", err)
		} else {
			fmt.Println(string(jsonData))
		}
		fmt.Println()
		fmt.Println("=== obstdoc-Nachschlag ===")
		if sorte, found := lookupObstdoc(config, applePage.Title); found {
			fmt.Printf("Sorte %q in obstdoc gefunden als %q: %s\n", applePage.Title, sorte.Name, sorte.URL)
			fmt.Println("Öffentliche Antwort, die gepostet würde:")
			fmt.Println(formatObstdocReply(sorte))
		} else {
			fmt.Printf("Sorte %q nicht in obstdoc gefunden, es würde keine Antwort gepostet\n", applePage.Title)
		}
		fmt.Println("=== ENDE TEST-MODUS ===")
		return nil
	}

	// POST Status
	statusID, err := postStatus(config, status)
	if err != nil {
		return err
	}
	if statusID != "" {
		fmt.Fprintf(os.Stderr, "Status gepostet: %s/statuses/%s\n", config.Instance, statusID)
	}

	// Verweis auf obstdoc als öffentliche Antwort anhängen. Schlägt das fehl,
	// bleibt das eigentliche Posting trotzdem stehen.
	if statusID != "" {
		if err := postObstdocReply(config, applePage, statusID); err != nil {
			fmt.Fprintf(os.Stderr, "Warnung: obstdoc-Antwort konnte nicht gepostet werden: %v\n", err)
		}
	}

	return nil
}

// postStatus sendet einen Status an die Instanz und liefert dessen ID zurück.
func postStatus(config *Config, status MastodonStatus) (string, error) {
	statusURL := strings.TrimSuffix(config.Instance, "/") + "/api/v1/statuses"
	jsonData, err := json.Marshal(status)
	if err != nil {
		return "", fmt.Errorf("Fehler beim Marshalling des Status: %w", err)
	}

	req, err := http.NewRequest("POST", statusURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", err
	}

	req.Header.Set("Authorization", "Bearer "+config.AccessToken)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("HTTP-Status nicht OK beim Posten: %d, Body: %s", resp.StatusCode, string(body))
	}

	var postedStatus map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&postedStatus); err != nil {
		return "", err
	}

	id, _ := postedStatus["id"].(string)
	return id, nil
}

// postObstdocReply schlägt die gepostete Sorte in obstdoc nach und hängt bei
// einem Treffer eine öffentliche Antwort mit dem Link an das Posting.
func postObstdocReply(config *Config, applePage *ApplePage, inReplyTo string) error {
	sorte, found := lookupObstdoc(config, applePage.Title)
	if !found {
		fmt.Fprintf(os.Stderr, "Sorte %q nicht in obstdoc gefunden, keine Antwort\n", applePage.Title)
		return nil
	}

	fmt.Fprintf(os.Stderr, "Sorte %q in obstdoc gefunden als %q: %s\n", applePage.Title, sorte.Name, sorte.URL)
	replyID, err := postStatus(config, MastodonStatus{
		Status:      formatObstdocReply(sorte),
		Visibility:  "public", // öffentlich, damit die Hashtags gefunden werden
		InReplyToID: inReplyTo,
	})
	if err != nil {
		return err
	}
	if replyID != "" {
		fmt.Fprintf(os.Stderr, "obstdoc-Antwort gepostet: %s/statuses/%s\n", config.Instance, replyID)
	}
	return nil
}

