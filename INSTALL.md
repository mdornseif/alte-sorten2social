# Installation auf Debian/Ubuntu

Dieses Installationsskript installiert `alte-sorten2social` als systemd-Service mit einem täglichen Timer.

## Voraussetzungen

- Debian/Ubuntu-System mit systemd
- Root-Zugriff (sudo)
- Internet-Verbindung

## Installation

1. Klone oder kopiere das Repository auf dein System

2. Führe das Installationsskript aus:
   ```bash
   sudo ./install.sh
   ```

Das Skript:
- Installiert Go (falls nicht vorhanden)
- Kompiliert die Anwendung
- Installiert die Binärdatei nach `/usr/local/bin/`
- Erstellt eine systemd-Service-Datei
- Erstellt einen systemd-Timer für tägliche Ausführung um 8:00 Uhr
- Erstellt eine Config-Datei unter `/etc/alte-sorten2social/config.json`

## Konfiguration

1. Bearbeite die Config-Datei:
   ```bash
   sudo nano /etc/alte-sorten2social/config.json
   ```

2. Trage deine GoToSocial/Mastodon-Zugangsdaten ein:
   ```json
   {
     "instance": "https://deine-instanz.de",
     "username": "dein-benutzername",
     "email": "deine-email@example.com",
     "password": "dein-passwort",
     "client_id": "",
     "client_secret": "",
     "access_token": ""
   }
   ```

3. Teste die Anwendung manuell:
   ```bash
   sudo /usr/local/bin/alte-sorten2social -config /etc/alte-sorten2social/config.json
   ```

   Beim ersten Start wird die OAuth-Authentifizierung durchgeführt. Folge den Anweisungen auf dem Bildschirm.

## Timer-Verwaltung

### Timer-Status prüfen
```bash
sudo systemctl status alte-sorten2social.timer
```

### Timer manuell starten
```bash
sudo systemctl start alte-sorten2social.timer
```

### Timer stoppen
```bash
sudo systemctl stop alte-sorten2social.timer
```

### Timer deaktivieren
```bash
sudo systemctl disable alte-sorten2social.timer
```

### Nächste Ausführung anzeigen
```bash
sudo systemctl list-timers alte-sorten2social.timer
```

## Logs anzeigen

### Service-Logs
```bash
sudo journalctl -u alte-sorten2social.service -f
```

### Timer-Logs
```bash
sudo journalctl -u alte-sorten2social.timer -f
```

### Letzte Ausführung
```bash
sudo journalctl -u alte-sorten2social.service -n 50
```

## Cache-Verwaltung

Der Cache wird in `/var/lib/alte-sorten2social/apple_links_cache.json` gespeichert.

Um den Cache zu löschen und neu zu laden:
```bash
sudo rm /var/lib/alte-sorten2social/apple_links_cache.json
sudo systemctl start alte-sorten2social.service
```

## Deinstallation

1. Stoppe und deaktiviere den Timer:
   ```bash
   sudo systemctl stop alte-sorten2social.timer
   sudo systemctl disable alte-sorten2social.timer
   ```

2. Entferne die Service-Dateien:
   ```bash
   sudo rm /etc/systemd/system/alte-sorten2social.service
   sudo rm /etc/systemd/system/alte-sorten2social.timer
   sudo systemctl daemon-reload
   ```

3. Entferne die Binärdatei:
   ```bash
   sudo rm /usr/local/bin/alte-sorten2social
   ```

4. (Optional) Entferne Config und Cache:
   ```bash
   sudo rm -r /etc/alte-sorten2social
   sudo rm -r /var/lib/alte-sorten2social
   ```

## Anpassung der Ausführungszeit

Um die tägliche Ausführungszeit zu ändern, bearbeite die Timer-Datei:
```bash
sudo nano /etc/systemd/system/alte-sorten2social.timer
```

Ändere die Zeile:
```
OnCalendar=*-*-* 08:00:00
```

zu deiner gewünschten Zeit (z.B. `12:00:00` für Mittag).

Dann lade systemd neu:
```bash
sudo systemctl daemon-reload
sudo systemctl restart alte-sorten2social.timer
```

