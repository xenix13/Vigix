#!/usr/bin/env bash
# Vigix — installation tout-en-un
# Installe les dépendances et Go si besoin, compile Vigix, lance la configuration
# guidée (Proxmox, scan du réseau, alertes) et démarre le service.
#
# Usage (depuis le dossier du dépôt cloné) :
#   sudo ./install.sh                  # tout-en-un : installe, configure, démarre
#   sudo ./install.sh --yes            # idem, sans question (choix par défaut)
#   sudo ./install.sh --no-service     # sans service systemd
#   sudo ./install.sh --test-docker    # + test avec des conteneurs de démonstration
#   sudo ./install.sh --uninstall      # supprime binaire et service (Go et config restent)
#   sudo ./install.sh --lang en        # langue des messages, alertes et rapports (fr ou en)
#
# Usage (from the cloned repository or a release package):
#   sudo ./install.sh --lang en        # all-in-one, in English: install, configure, start
#   sudo ./install.sh --lang en --yes  # same, no questions (default choices)
#   options: --no-service, --test-docker, --uninstall

set -euo pipefail

GO_VERSION="${GO_VERSION:-1.24.7}"
GO_MIN="1.24"
BIN_PATH="/usr/local/bin/vigix"
SERVICE_FILE="/etc/systemd/system/vigix.service"
SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

WITH_SERVICE=1
WITH_DOCKER_TEST=0
UNINSTALL=0
ASSUME_YES=0
LANG_OPT=""
args=("$@")
for ((i = 0; i < ${#args[@]}; i++)); do
  arg="${args[$i]}"
  case "$arg" in
    --service) WITH_SERVICE=1 ;;
    --no-service) WITH_SERVICE=0 ;;
    --yes|-y) ASSUME_YES=1 ;;
    --test-docker) WITH_DOCKER_TEST=1 ;;
    --uninstall) UNINSTALL=1 ;;
    --lang=*) LANG_OPT="${arg#--lang=}" ;;
    --lang) i=$((i + 1)); LANG_OPT="${args[$i]:-}" ;;
    -h|--help) sed -n '2,/^$/p' "$0" | grep '^#'; exit 0 ;;
    *) echo "Option inconnue / unknown option: $arg (--help)"; exit 1 ;;
  esac
done

# --- Langue / language ---------------------------------------------------------
# --lang, sinon celle d'une configuration existante, sinon on demande (défaut : langue du système).
CONFIG_FILE="/etc/vigix/vigix.yaml"
case "${LANG_OPT,,}" in
  fr*) L=fr ;;
  en*) L=en ;;
  "")
    L=""
    if [[ -f $CONFIG_FILE ]]; then
      L="$(sed -n 's/^language:[[:space:]]*"\{0,1\}\([a-z]*\).*/\1/p' "$CONFIG_FILE" | head -1)"
    fi
    if [[ -z $L ]]; then
      case "${LC_ALL:-${LC_MESSAGES:-${LANG:-}}}" in fr*) L=fr ;; *) L=en ;; esac
      if [[ $ASSUME_YES -eq 0 && -t 0 && ! -f $CONFIG_FILE ]]; then
        read -r -p "Langue / Language (fr/en) [$L] : " answer || true
        case "${answer,,}" in fr*) L=fr ;; en*) L=en ;; esac
      fi
    fi
    ;;
  *) echo "Langue inconnue / unknown language: $LANG_OPT (fr, en)"; exit 1 ;;
esac
[[ $L == en ]] || L=fr
export VIGIX_LANG=$L
# t "texte français" "English text"
t() { if [[ $L == en ]]; then printf '%s' "$2"; else printf '%s' "$1"; fi; }

info() { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
ok()   { printf '\033[1;32m ✔\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m !\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31m ✘\033[0m %s\n' "$*"; exit 1; }

[[ $EUID -eq 0 ]] || fail "$(t "Lance ce script avec sudo." "Run this script with sudo.")"
[[ "$(uname -s)" == "Linux" ]] || fail "$(t "Ce script est pour Linux (sous Windows : install.ps1)." "This script is for Linux (on Windows: install.ps1).")"

# --- Désinstallation -------------------------------------------------------
if [[ $UNINSTALL -eq 1 ]]; then
  if [[ -f $SERVICE_FILE ]]; then
    systemctl disable --now vigix 2>/dev/null || true
    rm -f "$SERVICE_FILE"
    systemctl daemon-reload
    ok "$(t "Service supprimé" "Service removed")"
  fi
  rm -f "$BIN_PATH" && ok "$(t "Binaire supprimé" "Binary removed")"
  exit 0
fi

# --- Architecture ------------------------------------------------------------
case "$(uname -m)" in
  x86_64)  ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) fail "$(t "Architecture non prise en charge" "Unsupported architecture"): $(uname -m)" ;;
esac

# Paquet précompilé (release GitHub) : binaire « vigix » fourni, pas de Go à installer.
PREBUILT=0
if [[ -x "$SRC_DIR/vigix" && ! -f "$SRC_DIR/go.mod" ]]; then
  PREBUILT=1
fi

# --- Dépendances système -----------------------------------------------------
info "$(t "Vérification des dépendances" "Checking dependencies") (git, make, curl, tar)"
missing=()
deps=(git make curl tar)
[[ $PREBUILT -eq 1 ]] && deps=(curl)
for cmd in "${deps[@]}"; do command -v "$cmd" >/dev/null || missing+=("$cmd"); done
if (( ${#missing[@]} )); then
  info "$(t "Installation de" "Installing"): ${missing[*]}"
  if   command -v apt-get >/dev/null; then apt-get update -qq && apt-get install -y -qq "${missing[@]}"
  elif command -v dnf     >/dev/null; then dnf install -y -q "${missing[@]}"
  elif command -v yum     >/dev/null; then yum install -y -q "${missing[@]}"
  elif command -v apk     >/dev/null; then apk add --no-cache "${missing[@]}"
  else fail "$(t "Gestionnaire de paquets inconnu : installe à la main" "Unknown package manager: install by hand"): ${missing[*]}"
  fi
fi
ok "$(t "Dépendances présentes" "Dependencies present")"

# smartmontools : santé des disques (facultatif, inutile dans une VM ou un conteneur)
if ! command -v smartctl >/dev/null && [[ "$(systemd-detect-virt 2>/dev/null || echo none)" == "none" ]]; then
  info "$(t "Installation de smartmontools (santé des disques)" "Installing smartmontools (disk health)")"
  if   command -v apt-get >/dev/null; then apt-get install -y -qq smartmontools >/dev/null || warn "$(t "smartmontools non installé" "smartmontools not installed")"
  elif command -v dnf     >/dev/null; then dnf install -y -q smartmontools || warn "$(t "smartmontools non installé" "smartmontools not installed")"
  fi
fi

# --- Go -----------------------------------------------------------------------
export PATH="/usr/local/go/bin:$PATH"
need_go=1
[[ $PREBUILT -eq 1 ]] && need_go=0
if command -v go >/dev/null; then
  current="$(go env GOVERSION | sed 's/^go//')"
  if [[ "$(printf '%s\n%s\n' "$GO_MIN" "$current" | sort -V | head -1)" == "$GO_MIN" ]]; then
    need_go=0
    ok "Go $current $(t "déjà installé" "already installed")"
  else
    warn "Go $current $(t "trop ancien" "too old") (minimum $GO_MIN)"
  fi
fi
if [[ $need_go -eq 1 ]]; then
  info "$(t "Installation de Go" "Installing Go") $GO_VERSION ($ARCH)"
  tmp="$(mktemp -d)"
  curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${ARCH}.tar.gz" -o "$tmp/go.tgz"
  rm -rf /usr/local/go
  tar -C /usr/local -xzf "$tmp/go.tgz"
  rm -rf "$tmp"
  [[ -f /etc/profile.d/go.sh ]] || echo 'export PATH="/usr/local/go/bin:$PATH"' > /etc/profile.d/go.sh
  ok "Go $(go env GOVERSION) $(t "installé dans" "installed in") /usr/local/go"
fi

# --- Compilation (ou binaire précompilé) -------------------------------------
cd "$SRC_DIR"
if [[ $PREBUILT -eq 1 ]]; then
  info "$(t "Installation du binaire précompilé" "Installing the prebuilt binary")"
  install -m 0755 vigix "$BIN_PATH"
  VERSION="$("$BIN_PATH" --version | awk '{print $2}')"
else
  info "$(t "Compilation de Vigix" "Building Vigix")"
  [[ -f go.mod ]] || fail "$(t "Lance ce script depuis le dossier du dépôt Vigix ou d'un paquet de release." "Run this script from the Vigix repository or a release package folder.")"
  VERSION="$(git describe --tags --always 2>/dev/null || echo 0.1.0-dev)"
  if [[ -z "${VIGIX_PUBLIC_KEY:-}" ]]; then
    warn "$(t "Compilé sans VIGIX_PUBLIC_KEY : cet agent ne pourra pas se mettre à jour depuis l'appli." "Built without VIGIX_PUBLIC_KEY: this agent will not be able to update from the app.")"
    warn "$(t "Pour un agent en service, installe plutôt le paquet d'une release (vigix-linux-*.tar.gz)." "For a production agent, install a release package instead (vigix-linux-*.tar.gz).")"
  fi
  make build VERSION="$VERSION" VIGIX_PUBLIC_KEY="${VIGIX_PUBLIC_KEY:-}" >/dev/null
  install -m 0755 bin/vigix "$BIN_PATH"
fi
install -d -m 0755 /etc/vigix
ok "Vigix $VERSION $(t "installé dans" "installed in") $BIN_PATH ($(t "configuration" "configuration"): $CONFIG_FILE)"

# --- Test rapide -------------------------------------------------------------
info "$(t "Test : une collecte" "Test: one collection")"
"$BIN_PATH" --once

# --- Test Docker (optionnel) -------------------------------------------------
if [[ $WITH_DOCKER_TEST -eq 1 ]]; then
  if ! command -v docker >/dev/null; then
    warn "$(t "Docker absent : test Docker ignoré." "Docker missing: Docker test skipped.")"
  else
    cleanup() { docker rm -f vigix-test-ok vigix-test-stop vigix-test-boucle vigix-test-sante >/dev/null 2>&1 || true; }
    trap cleanup EXIT
    cleanup
    info "$(t "Création de 4 conteneurs de test (attendre ~30 s)" "Creating 4 test containers (wait ~30 s)")"
    docker run -d --name vigix-test-ok nginx:alpine >/dev/null
    docker run --name vigix-test-stop alpine true >/dev/null
    docker run -d --name vigix-test-boucle --restart always alpine sh -c "exit 1" >/dev/null
    docker run -d --name vigix-test-sante --health-cmd "exit 1" --health-interval 5s --health-retries 2 nginx:alpine >/dev/null
    sleep 30
    "$BIN_PATH" --once 2>/dev/null | grep -E "vigix-test|Vigix" || true
    echo
    t "Résultat attendu :" "Expected result:"; echo
    echo "  🟢 vigix-test-ok      $(t "En marche" "Running")"
    echo "  🟠 vigix-test-stop    $(t "Arrêté" "Stopped")"
    echo "  🔴 vigix-test-boucle  $(t "Redémarre en boucle" "Restarting in a loop")"
    echo "  🔴 vigix-test-sante   $(t "En mauvaise santé" "Unhealthy")"
    info "$(t "Suppression des conteneurs de test" "Removing the test containers")"
  fi
fi

# --- Configuration guidée ----------------------------------------------------
if [[ ! -f $CONFIG_FILE ]]; then
  info "$(t "Configuration guidée" "Guided setup")"
  if [[ $ASSUME_YES -eq 1 || ! -t 0 ]]; then
    "$BIN_PATH" setup --yes --lang "$L" || warn "$(t "Configuration incomplète : relance « sudo vigix setup »" "Incomplete setup: run “sudo vigix setup” again")"
  else
    "$BIN_PATH" setup --lang "$L" || warn "$(t "Configuration incomplète : relance « sudo vigix setup »" "Incomplete setup: run “sudo vigix setup” again")"
  fi
else
  ok "$(t "Configuration existante conservée" "Existing configuration kept") ($CONFIG_FILE) — $(t "« sudo vigix setup » pour la refaire" "“sudo vigix setup” to redo it")"
fi

# --- Service systemd ---------------------------------------------------------
if [[ $WITH_SERVICE -eq 1 ]] && ! command -v systemctl >/dev/null; then
  warn "$(t "systemd absent : service non créé, lance « vigix » toi-même." "systemd missing: service not created, start “vigix” yourself.")"
  WITH_SERVICE=0
fi
if [[ $WITH_SERVICE -eq 1 ]]; then
  info "$(t "Création du service systemd" "Creating the systemd service")"
  cat > "$SERVICE_FILE" <<EOF
[Unit]
Description=Vigix - monitoring agent
After=network-online.target docker.service
Wants=network-online.target

[Service]
ExecStart=$BIN_PATH
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
  systemctl enable vigix >/dev/null 2>&1
  systemctl restart vigix
  sleep 2
  systemctl is-active --quiet vigix && ok "$(t "Service vigix actif" "vigix service active")" || fail "$(t "Le service n'a pas démarré" "The service did not start"): journalctl -u vigix"
  echo "  $(t "Journal en direct" "Live log"): journalctl -u vigix -f"
fi

echo
ok "$(t "Installation terminée." "Installation complete.")"
echo "  $(t "Configuration" "Configuration"): $CONFIG_FILE · $(t "test des alertes" "alert test"): sudo vigix test-alert"
