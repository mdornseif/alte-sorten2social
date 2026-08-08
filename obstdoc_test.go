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
// geht: unlisted, als Reply auf das Sorten-Posting, mit dem obstdoc-Link.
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
	if gesendet.Visibility != "unlisted" {
		t.Errorf("visibility = %q, erwartet unlisted", gesendet.Visibility)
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
