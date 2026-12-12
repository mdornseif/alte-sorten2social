package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newObstdocStub bildet den Resolver von obstdoc nach: /sorte?name=… leitet bei
// einem bekannten Namen auf /sorte/{id}/ weiter, sonst 404.
func newObstdocStub(known map[string]string, kanonisch map[string]string) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/sorte", func(w http.ResponseWriter, r *http.Request) {
		if id, ok := known[r.URL.Query().Get("name")]; ok {
			http.Redirect(w, r, "/sorte/"+id+"/", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/sorte/{id}/", func(w http.ResponseWriter, r *http.Request) {
		name := kanonisch[r.PathValue("id")]
		w.Write([]byte("<title>" + name + " &mdash; obstdoc</title><h1>" + name + "</h1>"))
	})
	return httptest.NewServer(mux)
}

func TestLookupObstdocTreffer(t *testing.T) {
	srv := newObstdocStub(map[string]string{"Adams Parmäne": "ybqzz0t52r"}, map[string]string{"ybqzz0t52r": "Adams Parmäne"})
	defer srv.Close()
	config := &Config{ObstdocBase: srv.URL}

	got, found := lookupObstdoc(config, "Adams Parmäne")
	if !found {
		t.Fatal("Sorte sollte gefunden werden")
	}
	if want := srv.URL + "/sorte/ybqzz0t52r/"; got.URL != want {
		t.Errorf("URL = %q, erwartet %q", got.URL, want)
	}
	if got.Name != "Adams Parmäne" {
		t.Errorf("Name = %q, erwartet %q", got.Name, "Adams Parmäne")
	}
}

// Der eigentliche Zweck des Seitenabrufs: Wird die Sorte über ein Synonym
// gefunden, nennt die Antwort den Namen, unter dem obstdoc sie führt — nicht
// den, mit dem wir gesucht haben.
func TestLookupObstdocSynonymLiefertKanonischenNamen(t *testing.T) {
	srv := newObstdocStub(
		map[string]string{"Peter Broich": "abc123"},
		map[string]string{"abc123": "Kaiser Wilhelm"},
	)
	defer srv.Close()
	config := &Config{ObstdocBase: srv.URL}

	got, found := lookupObstdoc(config, "Peter Broich")
	if !found {
		t.Fatal("Synonym sollte aufgelöst werden")
	}
	if got.Name != "Kaiser Wilhelm" {
		t.Errorf("Name = %q, erwartet den kanonischen %q", got.Name, "Kaiser Wilhelm")
	}
}

// Ohne brauchbaren Namen auf der Seite bleibt der Quell-Titel stehen, statt
// dass die Antwort ausfällt.
func TestLookupObstdocOhneNamenAufDerSeite(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sorte" {
			http.Redirect(w, r, "/sorte/xyz/", http.StatusFound)
			return
		}
		w.Write([]byte("<p>kein Titel, kein h1</p>"))
	}))
	defer srv.Close()
	config := &Config{ObstdocBase: srv.URL}

	got, found := lookupObstdoc(config, "Alkmene")
	if !found {
		t.Fatal("Treffer sollte trotzdem zählen")
	}
	if got.Name != "Alkmene" {
		t.Errorf("Name = %q, erwartet Rückfall auf den Quell-Titel", got.Name)
	}
}

func TestParseObstdocName(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"h1", "<h1>Adams Parmäne</h1>", "Adams Parmäne"},
		{"h1 mit Attribut", `<h1 class="x">Alkmene</h1>`, "Alkmene"},
		{"Entity", "<h1>Ruhm aus Kirchwerder &amp; Umgebung</h1>", "Ruhm aus Kirchwerder & Umgebung"},
		{"Leerraum", "<h1>\n  Roter\n  Härtling\n</h1>", "Roter Härtling"},
		{"title als Rückfall", "<title>Alkmene &mdash; obstdoc</title>", "Alkmene"},
		{"Geviertstrich im Namen", "<title>Anna — Maria — obstdoc</title>", "Anna — Maria"},
		{"nichts", "<p>leer</p>", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseObstdocName(tc.body); got != tc.want {
				t.Errorf("parseObstdocName() = %q, erwartet %q", got, tc.want)
			}
		})
	}
}

func TestLookupObstdocUnbekannteSorte(t *testing.T) {
	srv := newObstdocStub(nil, nil)
	defer srv.Close()
	config := &Config{ObstdocBase: srv.URL}

	if got, found := lookupObstdoc(config, "Lunterse Pippeling"); found {
		t.Errorf("unbekannte Sorte sollte nicht gefunden werden, bekam %+v", got)
	}
}

// Ein nicht erreichbares obstdoc darf nur "nicht gefunden" bedeuten — das
// Posting selbst hängt nicht davon ab.
func TestLookupObstdocNichtErreichbar(t *testing.T) {
	srv := newObstdocStub(nil, nil)
	srv.Close()
	config := &Config{ObstdocBase: srv.URL}

	if _, found := lookupObstdoc(config, "Alkmene"); found {
		t.Error("bei nicht erreichbarem obstdoc darf nichts gefunden werden")
	}
}

func TestLookupObstdocLeererName(t *testing.T) {
	// Kein Name, keine Anfrage: der Stub würde jeden Aufruf mit 404 beantworten,
	// entscheidend ist, dass wir gar nicht erst losziehen.
	config := &Config{ObstdocBase: "http://ungueltig.invalid"}
	if _, found := lookupObstdoc(config, "   "); found {
		t.Error("leerer Name darf keinen Treffer liefern")
	}
}

func TestObstdocBaseDefault(t *testing.T) {
	if got := obstdocBase(&Config{}); got != defaultObstdocBase {
		t.Errorf("Default = %q, erwartet %q", got, defaultObstdocBase)
	}
	if got := obstdocBase(&Config{ObstdocBase: "https://example.org/"}); got != "https://example.org" {
		t.Errorf("Slash am Ende sollte entfernt werden, bekam %q", got)
	}
}

// TestPostObstdocReplyTreffer prüft die Antwort, die tatsächlich an die Instanz
// geht: öffentlich, als Reply auf das Sorten-Posting, mit dem obstdoc-Link.
func TestPostObstdocReplyTreffer(t *testing.T) {
	obstdoc := newObstdocStub(map[string]string{"Alkmene": "p66dev2khg"}, map[string]string{"p66dev2khg": "Alkmene"})
	defer obstdoc.Close()

	var gesendet MastodonStatus
	instanz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/statuses" {
			t.Errorf("unerwarteter Pfad %q", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&gesendet); err != nil {
			t.Fatalf("Request-Body: %v", err)
		}
		json.NewEncoder(w).Encode(map[string]string{"id": "reply-1"})
	}))
	defer instanz.Close()

	config := &Config{Instance: instanz.URL, ObstdocBase: obstdoc.URL, AccessToken: "token"}
	if err := postObstdocReply(config, &ApplePage{Title: "Alkmene"}, "status-42"); err != nil {
		t.Fatalf("postObstdocReply: %v", err)
	}

	if gesendet.InReplyToID != "status-42" {
		t.Errorf("in_reply_to_id = %q, erwartet %q", gesendet.InReplyToID, "status-42")
	}
	if gesendet.Visibility != "public" {
		t.Errorf("visibility = %q, erwartet public", gesendet.Visibility)
	}
	if !strings.Contains(gesendet.Status, obstdoc.URL+"/sorte/p66dev2khg/") {
		t.Errorf("Antworttext ohne obstdoc-Link: %q", gesendet.Status)
	}
	if len(gesendet.MediaIDs) != 0 {
		t.Errorf("Antwort soll keine Bilder tragen, hat %d", len(gesendet.MediaIDs))
	}
}

// Ohne Treffer darf gar nichts an die Instanz gehen.
func TestPostObstdocReplyOhneTreffer(t *testing.T) {
	obstdoc := newObstdocStub(nil, nil)
	defer obstdoc.Close()

	instanz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("es hätte nichts gepostet werden dürfen (%s)", r.URL.Path)
	}))
	defer instanz.Close()

	config := &Config{Instance: instanz.URL, ObstdocBase: obstdoc.URL, AccessToken: "token"}
	if err := postObstdocReply(config, &ApplePage{Title: "Lunterse Pippeling"}, "status-42"); err != nil {
		t.Fatalf("postObstdocReply: %v", err)
	}
}

func TestFormatObstdocReply(t *testing.T) {
	got := formatObstdocReply(ObstdocSorte{Name: "Alkmene", URL: "https://obstdoc.schnittsyndikat.de/sorte/p66dev2khg/"})
	for _, want := range []string{"Alkmene", "obstdoc", "https://obstdoc.schnittsyndikat.de/sorte/p66dev2khg/"} {
		if !strings.Contains(got, want) {
			t.Errorf("Antworttext %q enthält %q nicht", got, want)
		}
	}
}

// Auszug aus https://treedoc.foxel.org/sorten/gy06fssrcm/data.json
// (abgerufen 2026-12-12).
const obstdocDatenKaiserWilhelm = `{"id":"gy06fssrcm","name":"Peter Broich gen. Kaiser Wilhelm",
 "url":"https://treedoc.foxel.org/sorten/gy06fssrcm/","fruchtart":"Apfel","species":"Malus domestica",
 "verwendung":[{"name":"Tafelobst","wikidata":"Q130752177"},{"name":"Wirtschaftsobst"}],
 "tags":["langlebig","starkwüchsig","streuobstsorte-des-jahres"]}`

func TestHashtag(t *testing.T) {
	for in, want := range map[string]string{
		"Apfel":                     "#Apfel",
		"Dörrobst":                  "#Dörrobst",
		"streuobstsorte-des-jahres": "#StreuobstsorteDesJahres",
		"Apfel und Birne":           "#ApfelUndBirne",
		" · ":                       "",
	} {
		if got := hashtag(in); got != want {
			t.Errorf("hashtag(%q) = %q, erwartet %q", in, got, want)
		}
	}
}

// newObstdocStubMitDaten bildet Resolver, Sortenseite, Suche und Archiv in
// einem Server nach; daten ist der Inhalt von data.json, leer heißt 404. Die
// Suche verweist auf das Archiv unter /archiv/, die konfigurierte
// Archivbasis zeigt absichtlich ins Leere: gelesen werden muss, was die Suche
// nennt.
func newObstdocStubMitDaten(t *testing.T, daten string) (*httptest.Server, *Config) {
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/api/sorten/suche", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"q":"x","treffer":[{"id":"andere","archiv_url":"` + srv.URL + `/falsch/"},` +
			`{"id":"gy06fssrcm","url":"/sorte/gy06fssrcm/","archiv_url":"` + srv.URL + `/archiv/sorten/gy06fssrcm/"}]}`))
	})
	mux.HandleFunc("/sorte", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/sorte/gy06fssrcm/", http.StatusFound)
	})
	mux.HandleFunc("/sorte/{id}/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<h1>Name von der Seite</h1>"))
	})
	mux.HandleFunc("/archiv/sorten/{id}/data.json", func(w http.ResponseWriter, r *http.Request) {
		if daten == "" || r.PathValue("id") != "gy06fssrcm" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(daten))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &Config{ObstdocBase: srv.URL, ObstdocArchivBase: srv.URL + "/gibtsnicht"}
}

func TestLookupObstdocLiestDatenJSON(t *testing.T) {
	srv, config := newObstdocStubMitDaten(t, obstdocDatenKaiserWilhelm)

	got, found := lookupObstdoc(config, "Kaiser Wilhelm")
	if !found {
		t.Fatal("Sorte sollte gefunden werden")
	}
	want := "Die Sorte „Peter Broich gen. Kaiser Wilhelm“ findet sich auch in obstdoc unter " +
		srv.URL + "/sorte/gy06fssrcm/\n\n#Apfel #Tafelobst #Wirtschaftsobst #Langlebig #Starkwüchsig #StreuobstsorteDesJahres"
	if reply := formatObstdocReply(got); reply != want {
		t.Errorf("Antwort = %q, erwartet %q", reply, want)
	}
}

// Fehlt data.json, wird trotzdem geantwortet: mit dem Namen von der Seite,
// ohne Hashtags.
func TestLookupObstdocOhneDatenJSON(t *testing.T) {
	_, config := newObstdocStubMitDaten(t, "")

	got, found := lookupObstdoc(config, "Kaiser Wilhelm")
	if !found {
		t.Fatal("Sorte sollte trotz fehlendem data.json gefunden werden")
	}
	if got.Name != "Name von der Seite" {
		t.Errorf("Name = %q, erwartet den von der Seite", got.Name)
	}
	if reply := formatObstdocReply(got); strings.Contains(reply, "#") {
		t.Errorf("ohne data.json keine Hashtags erwartet: %q", reply)
	}
}

func TestFormatObstdocReplyOhneDoppelte(t *testing.T) {
	got := formatObstdocReply(ObstdocSorte{Name: "X", URL: "u", Fruchtart: "Birne",
		Verwendung: []string{"Mostobst"}, Tags: []string{"mostobst", "selten"}})
	if !strings.HasSuffix(got, "\n\n#Birne #Mostobst #Selten") {
		t.Errorf("Hashtags falsch: %q", got)
	}
}

// Ältere obstdoc-Versionen nennen keine archiv_url: dann gilt die
// konfigurierte Archivbasis.
func TestLookupObstdocArchivbasisAlsRueckfall(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/sorte", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/sorte/gy06fssrcm/", http.StatusFound)
	})
	mux.HandleFunc("/sorte/{id}/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<h1>Name von der Seite</h1>"))
	})
	mux.HandleFunc("/api/sorten/suche", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"q":"x","treffer":[{"id":"gy06fssrcm","url":"/sorte/gy06fssrcm/"}]}`))
	})
	mux.HandleFunc("/sorten/gy06fssrcm/data.json", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(obstdocDatenKaiserWilhelm))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	got, found := lookupObstdoc(&Config{ObstdocBase: srv.URL, ObstdocArchivBase: srv.URL}, "Kaiser Wilhelm")
	if !found || got.Fruchtart != "Apfel" {
		t.Errorf("Daten über die Archivbasis erwartet, bekommen %+v", got)
	}
}
