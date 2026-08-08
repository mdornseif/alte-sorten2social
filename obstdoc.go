package main

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// defaultObstdocBase ist das Sortenverzeichnis, gegen das jede gepostete Sorte
// nachgeschlagen wird. Über config.json ("obstdoc_base") überschreibbar.
const defaultObstdocBase = "https://obstdoc.schnittsyndikat.de"

// maxObstdocBody begrenzt, wieviel wir von einer Sortenseite lesen. Die Seiten
// liegen bei 10–30 kB; 1 MB ist reichlich Luft und schützt trotzdem davor, an
// einer unerwartet großen Antwort hängenzubleiben.
const maxObstdocBody = 1 << 20

// ObstdocSorte ist ein Treffer im Sortenverzeichnis.
type ObstdocSorte struct {
	URL  string // kanonische URL, also .../sorte/{id}/
	Name string // kanonischer Name laut obstdoc (kann vom Quell-Titel abweichen)
}

// obstdocBase liefert die konfigurierte obstdoc-Basis-URL ohne Slash am Ende.
func obstdocBase(config *Config) string {
	base := strings.TrimSpace(config.ObstdocBase)
	if base == "" {
		base = defaultObstdocBase
	}
	return strings.TrimSuffix(base, "/")
}

// lookupObstdoc schlägt einen Sortennamen im obstdoc-Verzeichnis nach.
//
// Genutzt wird der Resolver-Endpunkt /sorte?name=…: obstdoc löst den Namen über
// obst_key() auf — tolerant gegenüber Schreibweisen, Synonymen und
// Klammer-Varianten — und leitet bei einem Treffer auf /sorte/{id}/ weiter.
// Eine unbekannte Sorte endet auf einer 404-Seite. Wir folgen der Weiterleitung
// also einfach und werten den Endpunkt aus: HTTP 200 unter /sorte/… heißt
// Treffer, alles andere heißt "nicht im Verzeichnis".
//
// Weil der Treffer auch über ein Synonym zustandekommen kann, nehmen wir den
// Namen von der Zielseite statt den, mit dem wir gesucht haben.
//
// Der Nachschlag ist reine Zusatzinformation: Jeder Fehler (obstdoc offline,
// Timeout, …) wird als "nicht gefunden" behandelt und darf das Posting nicht
// aufhalten.
func lookupObstdoc(config *Config, name string) (ObstdocSorte, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return ObstdocSorte{}, false
	}

	lookupURL := obstdocBase(config) + "/sorte?name=" + url.QueryEscape(name)
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(lookupURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warnung: obstdoc-Nachschlag für %q fehlgeschlagen: %v\n", name, err)
		return ObstdocSorte{}, false
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxObstdocBody))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warnung: obstdoc-Antwort für %q nicht lesbar: %v\n", name, err)
		return ObstdocSorte{}, false
	}

	if resp.StatusCode != http.StatusOK {
		return ObstdocSorte{}, false
	}

	// resp.Request ist nach dem Folgen der Weiterleitung die letzte Anfrage,
	// ihre URL also die kanonische Sorten-URL.
	final := resp.Request.URL
	if final == nil || !strings.HasPrefix(final.Path, "/sorte/") {
		return ObstdocSorte{}, false
	}

	sorte := ObstdocSorte{URL: final.String(), Name: name}
	if kanonisch := parseObstdocName(string(body)); kanonisch != "" {
		sorte.Name = kanonisch
	} else {
		fmt.Fprintf(os.Stderr, "Warnung: kein Name auf %s gefunden, verwende %q\n", sorte.URL, name)
	}
	return sorte, true
}

var (
	obstdocH1Re    = regexp.MustCompile(`(?is)<h1[^>]*>(.*?)</h1>`)
	obstdocTitleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	htmlTagRe      = regexp.MustCompile(`(?s)<[^>]*>`)
)

// parseObstdocName zieht den kanonischen Sortennamen aus einer obstdoc-Seite.
// Die Vorlage schreibt ihn als <h1>{{.S.Name}}</h1>; als Rückfall dient
// <title>{{.S.Name}} — obstdoc</title>. Leerer Rückgabewert heißt: nichts
// Brauchbares gefunden, der Aufrufer bleibt beim Quell-Titel.
func parseObstdocName(body string) string {
	if m := obstdocH1Re.FindStringSubmatch(body); m != nil {
		if name := bereinigeHTML(m[1]); name != "" {
			return name
		}
	}
	if m := obstdocTitleRe.FindStringSubmatch(body); m != nil {
		name := bereinigeHTML(m[1])
		// " — obstdoc" abschneiden; der Trenner ist ein Geviertstrich.
		if i := strings.LastIndex(name, "—"); i > 0 {
			name = strings.TrimSpace(name[:i])
		}
		return name
	}
	return ""
}

// bereinigeHTML entfernt Tags, löst Entities auf und normalisiert Leerraum.
func bereinigeHTML(s string) string {
	s = htmlTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return strings.Join(strings.Fields(s), " ")
}

// formatObstdocReply baut den Text der unlisted Antwort auf das Sorten-Posting.
func formatObstdocReply(sorte ObstdocSorte) string {
	return fmt.Sprintf("Die Sorte „%s“ findet sich auch in obstdoc unter %s", sorte.Name, sorte.URL)
}
