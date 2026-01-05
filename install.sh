#!/bin/bash

set -e

# Farben für Ausgabe
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Prüfe, ob als root ausgeführt
if [ "$EUID" -ne 0 ]; then 
    echo -e "${RED}Fehler: Dieses Skript muss als root ausgeführt werden${NC}"
    echo "Verwende: sudo $0"
    exit 1
fi

# Prüfe, ob systemd verfügbar ist
if ! command -v systemctl &> /dev/null; then
    echo -e "${RED}Fehler: systemd ist nicht verfügbar${NC}"
    exit 1
fi

echo -e "${GREEN}=== Installation von alte-sorten2social ===${NC}"

# Installiere Go, falls nicht vorhanden
if ! command -v go &> /dev/null; then
    echo -e "${YELLOW}Go wird installiert...${NC}"
    apt-get update
    apt-get install -y golang-go
else
    echo -e "${GREEN}Go ist bereits installiert${NC}"
fi

# Bestimme Installationsverzeichnis
INSTALL_DIR="/usr/local/bin"
SERVICE_DIR="/etc/systemd/system"
CONFIG_DIR="/etc/alte-sorten2social"
WORK_DIR="/var/lib/alte-sorten2social"

# Erstelle Verzeichnisse
echo -e "${YELLOW}Erstelle Verzeichnisse...${NC}"
mkdir -p "$CONFIG_DIR"
mkdir -p "$WORK_DIR"

# Kompiliere die Anwendung
echo -e "${YELLOW}Kompiliere die Anwendung...${NC}"
cd "$(dirname "$0")"
go build -o alte-sorten2social .

# Kopiere Binärdatei
echo -e "${YELLOW}Installiere Binärdatei...${NC}"
cp alte-sorten2social "$INSTALL_DIR/"
chmod +x "$INSTALL_DIR/alte-sorten2social"

# Erstelle Config-Datei, falls nicht vorhanden
if [ ! -f "$CONFIG_DIR/config.json" ]; then
    echo -e "${YELLOW}Erstelle Config-Datei...${NC}"
    cat > "$CONFIG_DIR/config.json" << 'EOF'
{
  "instance": "https://deine-instanz.de",
  "username": "dein-benutzername",
  "email": "deine-email@example.com",
  "password": "dein-passwort",
  "client_id": "",
  "client_secret": "",
  "access_token": ""
}
EOF
    chmod 600 "$CONFIG_DIR/config.json"
    echo -e "${YELLOW}Bitte bearbeiten Sie $CONFIG_DIR/config.json mit Ihren Zugangsdaten${NC}"
else
    echo -e "${GREEN}Config-Datei existiert bereits${NC}"
fi

# Erstelle systemd Service
echo -e "${YELLOW}Erstelle systemd Service...${NC}"
cat > "$SERVICE_DIR/alte-sorten2social.service" << EOF
[Unit]
Description=alte-sorten2social - Postet alte Apfelsorten zu Mastodon/GoToSocial
After=network.target

[Service]
Type=oneshot
User=root
WorkingDirectory=$WORK_DIR
ExecStart=$INSTALL_DIR/alte-sorten2social -config $CONFIG_DIR/config.json
Environment="HOME=$WORK_DIR"
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
EOF

# Erstelle systemd Timer
echo -e "${YELLOW}Erstelle systemd Timer...${NC}"
cat > "$SERVICE_DIR/alte-sorten2social.timer" << EOF
[Unit]
Description=Timer für tägliches Posting von alte-sorten2social
Requires=alte-sorten2social.service

[Timer]
# Führe täglich um 8:00 Uhr aus
OnCalendar=daily
OnCalendar=*-*-* 08:00:00
Persistent=true

[Install]
WantedBy=timers.target
EOF

# Lade systemd neu
echo -e "${YELLOW}Lade systemd Konfiguration neu...${NC}"
systemctl daemon-reload

# Aktiviere und starte Timer
echo -e "${YELLOW}Aktiviere Timer...${NC}"
systemctl enable alte-sorten2social.timer
systemctl start alte-sorten2social.timer

# Zeige Status
echo -e "${GREEN}=== Installation abgeschlossen ===${NC}"
echo ""
echo "Status des Timers:"
systemctl status alte-sorten2social.timer --no-pager -l || true
echo ""
echo -e "${YELLOW}Nächste Schritte:${NC}"
echo "1. Bearbeiten Sie $CONFIG_DIR/config.json mit Ihren Zugangsdaten"
echo "2. Testen Sie die Anwendung manuell:"
echo "   $INSTALL_DIR/alte-sorten2social -config $CONFIG_DIR/config.json"
echo "3. Prüfen Sie den Timer-Status:"
echo "   systemctl status alte-sorten2social.timer"
echo "4. Prüfen Sie die Logs:"
echo "   journalctl -u alte-sorten2social.service -f"
echo ""
echo -e "${GREEN}Der Timer führt die Anwendung täglich um 8:00 Uhr aus.${NC}"

