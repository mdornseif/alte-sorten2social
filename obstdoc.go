package main

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// defaultObstdocBase ist das Sortenverzeichnis, gegen das jede gepostete Sorte
// nachgeschlagen wird. Über config.json ("obstdoc_base") überschreibbar.
const defaultObstdocBase = "https://obstdoc.schnittsyndikat.de"

// defaultObstdocArchivBase ist das statische Archiv von obstdoc. Dort liegt
// neben jeder Sortenseite ihr maschinenlesbarer Export unter
// /sorten/{id}/data.json (Schema: ../obstdoc/schema/sorte.schema.json).
// Nur Rückfall: maßgeblich ist die archiv_url aus der obstdoc-Suche. Über
// config.json ("obstdoc_archiv_base") überschreibbar.
const defaultObstdocArchivBase = "https://treedoc.foxel.org"

// maxObstdocBody begrenzt, wieviel wir von einer Sortenseite lesen. Die Seiten
// liegen bei 10–30 kB; 1 MB ist reichlich Luft und schützt trotzdem davor, an
// einer unerwartet großen Antwort hängenzubleiben.
const maxObstdocBody = 1 << 20

// ObstdocSorte ist ein Treffer im Sortenverzeichnis.
type ObstdocSorte struct {
	URL        string   // kanonische URL, also .../sorte/{id}/
	Name       string   // kanonischer Name laut obstdoc (kann vom Quell-Titel abweichen)
	Fruchtart  string   // z.B. "Apfel"; leer, wenn obstdoc keine nennt
	Verwendung []string // z.B. ["Tafelobst", "Wirtschaftsobst"]
	Tags       []string // freie Tags, z.B. ["langlebig", "streuobstsorte-des-jahres"]
}

// obstdocBase liefert die konfigurierte obstdoc-Basis-URL ohne Slash am Ende.
func obstdocBase(config *Config) string {
	base := strings.TrimSpace(config.ObstdocBase)
	if base == "" {
		base = defaultObstdocBase
	}
	return strings.TrimSuffix(base, "/")
}

// obstdocArchivBase liefert die konfigurierte Archiv-Basis-URL ohne Slash am Ende.
func obstdocArchivBase(config *Config) string {
	base := strings.TrimSpace(config.ObstdocArchivBase)
	if base == "" {
		base = defaultObstdocArchivBase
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
	}

	// Name, Fruchtart, Verwendungen und Tags kommen aus dem JSON-Export.
	// Fehlt er (etwa weil das Archiv eine neue Sorte noch nicht gerendert
	// hat), bleibt es beim Namen von der Seite und die Antwort ohne Hashtags.
	id := strings.TrimSuffix(strings.TrimPrefix(final.Path, "/sorte/"), "/")
	if daten, err := ladeObstdocDaten(config, client, id, name); err != nil {
		fmt.Fprintf(os.Stderr, "Warnung: obstdoc-Daten für %s nicht lesbar: %v\n", id, err)
	} else {
		if daten.Name != "" {
			sorte.Name = daten.Name
		}
		sorte.Fruchtart = daten.Fruchtart
		for _, v := range daten.Verwendung {
			sorte.Verwendung = append(sorte.Verwendung, v.Name)
		}
		sorte.Tags = daten.Tags
	}
	return sorte, true
}

// obstdocDaten ist der Teil von data.json, den wir brauchen.
type obstdocDaten struct {
	Name       string `json:"name"`
	Fruchtart  string `json:"fruchtart"`
	Verwendung []struct {
		Name string `json:"name"`
	} `json:"verwendung"`
	Tags []string `json:"tags"`
}

// ladeObstdocDaten holt den JSON-Export einer Sorte aus dem Archiv. Wo der
// liegt, sagt die Namenssuche von obstdoc (archiv_url des Treffers mit dieser
// ID); data.json liegt neben der Archivseite. Nennt die Suche die Sorte nicht,
// gilt die konfigurierte Archivbasis.
func ladeObstdocDaten(config *Config, client *http.Client, id, name string) (obstdocDaten, error) {
	var daten obstdocDaten
	if id == "" || strings.Contains(id, "/") {
		return daten, fmt.Errorf("unbrauchbare Sorten-ID %q", id)
	}
	archiv := obstdocArchivURL(config, client, id, name)
	if archiv == "" {
		archiv = obstdocArchivBase(config) + "/sorten/" + url.PathEscape(id) + "/"
	}
	resp, err := client.Get(strings.TrimSuffix(archiv, "/") + "/data.json")
	if err != nil {
		return daten, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return daten, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, maxObstdocBody)).Decode(&daten)
	return daten, err
}

// obstdocArchivURL fragt GET /api/sorten/suche nach dem Namen und liefert die
// archiv_url des Treffers mit der gesuchten ID. Leer heißt: nicht ermittelbar
// (Suche fehlgeschlagen, ID nicht unter den Treffern, ältere obstdoc-Version
// ohne archiv_url).
func obstdocArchivURL(config *Config, client *http.Client, id, name string) string {
	resp, err := client.Get(obstdocBase(config) + "/api/sorten/suche?n=50&q=" + url.QueryEscape(name))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warnung: obstdoc-Suche für %q fehlgeschlagen: %v\n", name, err)
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var antwort struct {
		Treffer []struct {
			ID        string `json:"id"`
			ArchivURL string `json:"archiv_url"`
		} `json:"treffer"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxObstdocBody)).Decode(&antwort); err != nil {
		return ""
	}
	for _, t := range antwort.Treffer {
		if t.ID == id {
			return t.ArchivURL
		}
	}
	return ""
}

var (
	obstdocH1Re    = regexp.MustCompile(`(?is)<h1[^>]*>(.*?)</h1>`)
	obstdocTitleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	htmlTagRe      = regexp.MustCompile(`(?s)<[^>]*>`)
)

// hashtag macht aus einem Begriff einen Hashtag: Wörter werden zusammengezogen
// und jeweils großgeschrieben ("Apfel und Birne" → "#ApfelUndBirne"), alles
// außer Buchstaben und Ziffern fällt weg. Umlaute bleiben erhalten; Mastodon
// und GoToSocial erlauben sie in Hashtags. Leerer Rückgabewert, wenn nichts
// übrig bleibt.
func hashtag(s string) string {
	var b strings.Builder
	for _, wort := range strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		r := []rune(wort)
		r[0] = unicode.ToUpper(r[0])
		b.WriteString(string(r))
	}
	if b.Len() == 0 {
		return ""
	}
	return "#" + b.String()
}

// obstdocHashtags liefert die Hashtags für die Antwort: erst die Fruchtart,
// dann die Verwendungen, dann die freien Tags, ohne Doppelte (Groß/Klein egal).
func obstdocHashtags(sorte ObstdocSorte) []string {
	var tags []string
	gesehen := map[string]bool{}
	for _, s := range append(append([]string{sorte.Fruchtart}, sorte.Verwendung...), sorte.Tags...) {
		t := hashtag(s)
		if t == "" || gesehen[strings.ToLower(t)] {
			continue
		}
		gesehen[strings.ToLower(t)] = true
		tags = append(tags, t)
	}
	return tags
}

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

// formatObstdocReply baut den Text der öffentlichen Antwort auf das Sorten-Posting.
// Fruchtart, Verwendungen und Tags hängen als Hashtags in einer eigenen Zeile an.
func formatObstdocReply(sorte ObstdocSorte) string {
	text := fmt.Sprintf("Die Sorte „%s“ findet sich auch in obstdoc unter %s", sorte.Name, sorte.URL)
	if tags := obstdocHashtags(sorte); len(tags) > 0 {
		text += "\n\n" + strings.Join(tags, " ")
	}
	return text
}
