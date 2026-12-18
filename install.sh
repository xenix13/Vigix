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
for arg in "$@"; do
  case "$arg" in
    --service) WITH_SERVICE=1 ;;
    --no-service) WITH_SERVICE=0 ;;
    --yes|-y) ASSUME_YES=1 ;;
    --test-docker) WITH_DOCKER_TEST=1 ;;
    --uninstall) UNINSTALL=1 ;;
    -h|--help) sed -n '2,13p' "$0"; exit 0 ;;
    *) echo "Option inconnue : $arg (voir --help)"; exit 1 ;;
  esac
done

info() { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
ok()   { printf '\033[1;32m ✔\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m !\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31m ✘\033[0m %s\n' "$*"; exit 1; }

[[ $EUID -eq 0 ]] || fail "Lance ce script avec sudo."
[[ "$(uname -s)" == "Linux" ]] || fail "Vigix ne fonctionne que sous Linux pour l'instant."

# --- Désinstallation -------------------------------------------------------
if [[ $UNINSTALL -eq 1 ]]; then
  if [[ -f $SERVICE_FILE ]]; then
    systemctl disable --now vigix 2>/dev/null || true
    rm -f "$SERVICE_FILE"
    systemctl daemon-reload
    ok "Service supprimé"
  fi
  rm -f "$BIN_PATH" && ok "Binaire supprimé"
  exit 0
fi

# --- Architecture ------------------------------------------------------------
case "$(uname -m)" in
  x86_64)  ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) fail "Architecture non prise en charge : $(uname -m)" ;;
esac

# Paquet précompilé (release GitHub) : binaire « vigix » fourni, pas de Go à installer.
PREBUILT=0
if [[ -x "$SRC_DIR/vigix" && ! -f "$SRC_DIR/go.mod" ]]; then
  PREBUILT=1
fi

# --- Dépendances système -----------------------------------------------------
info "Vérification des dépendances (git, make, curl, tar)"
missing=()
deps=(git make curl tar)
[[ $PREBUILT -eq 1 ]] && deps=(curl)
for cmd in "${deps[@]}"; do command -v "$cmd" >/dev/null || missing+=("$cmd"); done
if (( ${#missing[@]} )); then
  info "Installation de : ${missing[*]}"
  if   command -v apt-get >/dev/null; then apt-get update -qq && apt-get install -y -qq "${missing[@]}"
  elif command -v dnf     >/dev/null; then dnf install -y -q "${missing[@]}"
  elif command -v yum     >/dev/null; then yum install -y -q "${missing[@]}"
  elif command -v apk     >/dev/null; then apk add --no-cache "${missing[@]}"
  else fail "Gestionnaire de paquets inconnu : installe ${missing[*]} à la main."
  fi
fi
ok "Dépendances présentes"

# smartmontools : santé des disques (facultatif, inutile dans une VM ou un conteneur)
if ! command -v smartctl >/dev/null && [[ "$(systemd-detect-virt 2>/dev/null || echo none)" == "none" ]]; then
  info "Installation de smartmontools (santé des disques)"
  if   command -v apt-get >/dev/null; then apt-get install -y -qq smartmontools >/dev/null || warn "smartmontools non installé"
  elif command -v dnf     >/dev/null; then dnf install -y -q smartmontools || warn "smartmontools non installé"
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
    ok "Go $current déjà installé"
  else
    warn "Go $current trop ancien (minimum $GO_MIN)"
  fi
fi
if [[ $need_go -eq 1 ]]; then
  info "Installation de Go $GO_VERSION ($ARCH)"
  tmp="$(mktemp -d)"
  curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${ARCH}.tar.gz" -o "$tmp/go.tgz"
  rm -rf /usr/local/go
  tar -C /usr/local -xzf "$tmp/go.tgz"
  rm -rf "$tmp"
  [[ -f /etc/profile.d/go.sh ]] || echo 'export PATH="/usr/local/go/bin:$PATH"' > /etc/profile.d/go.sh
  ok "Go $(go env GOVERSION) installé dans /usr/local/go"
fi

# --- Compilation (ou binaire précompilé) -------------------------------------
cd "$SRC_DIR"
if [[ $PREBUILT -eq 1 ]]; then
  info "Installation du binaire précompilé"
  install -m 0755 vigix "$BIN_PATH"
  VERSION="$("$BIN_PATH" --version | awk '{print $2}')"
else
  info "Compilation de Vigix"
  [[ -f go.mod ]] || fail "Lance ce script depuis le dossier du dépôt Vigix ou d'un paquet de release."
  VERSION="$(git describe --tags --always 2>/dev/null || echo 0.1.0-dev)"
  if [[ -z "${VIGIX_PUBLIC_KEY:-}" ]]; then
    warn "Compilé sans VIGIX_PUBLIC_KEY : cet agent ne pourra pas se mettre à jour depuis l'appli."
    warn "Pour un agent en service, installe plutôt le paquet d'une release (vigix-linux-*.tar.gz)."
  fi
  make build VERSION="$VERSION" VIGIX_PUBLIC_KEY="${VIGIX_PUBLIC_KEY:-}" >/dev/null
  install -m 0755 bin/vigix "$BIN_PATH"
fi
install -d -m 0755 /etc/vigix
ok "Vigix $VERSION installé dans $BIN_PATH (configuration : /etc/vigix/vigix.yaml)"

# --- Test rapide -------------------------------------------------------------
info "Test : une collecte"
"$BIN_PATH" --once

# --- Test Docker (optionnel) -------------------------------------------------
if [[ $WITH_DOCKER_TEST -eq 1 ]]; then
  if ! command -v docker >/dev/null; then
    warn "Docker absent : test Docker ignoré."
  else
    cleanup() { docker rm -f vigix-test-ok vigix-test-stop vigix-test-boucle vigix-test-sante >/dev/null 2>&1 || true; }
    trap cleanup EXIT
    cleanup
    info "Création de 4 conteneurs de test (attendre ~30 s)"
    docker run -d --name vigix-test-ok nginx:alpine >/dev/null
    docker run --name vigix-test-stop alpine true >/dev/null
    docker run -d --name vigix-test-boucle --restart always alpine sh -c "exit 1" >/dev/null
    docker run -d --name vigix-test-sante --health-cmd "exit 1" --health-interval 5s --health-retries 2 nginx:alpine >/dev/null
    sleep 30
    "$BIN_PATH" --once 2>/dev/null | grep -E "vigix-test|Vigix" || true
    echo
    echo "Résultat attendu :"
    echo "  🟢 vigix-test-ok      En marche"
    echo "  🟠 vigix-test-stop    Arrêté"
    echo "  🔴 vigix-test-boucle  Redémarre en boucle"
    echo "  🔴 vigix-test-sante   En mauvaise santé"
    info "Suppression des conteneurs de test"
  fi
fi

# --- Configuration guidée ----------------------------------------------------
if [[ ! -f /etc/vigix/vigix.yaml ]]; then
  info "Configuration guidée"
  if [[ $ASSUME_YES -eq 1 || ! -t 0 ]]; then
    "$BIN_PATH" setup --yes || warn "Configuration incomplète : relance « sudo vigix setup »"
  else
    "$BIN_PATH" setup || warn "Configuration incomplète : relance « sudo vigix setup »"
  fi
else
  ok "Configuration existante conservée (/etc/vigix/vigix.yaml) — « sudo vigix setup » pour la refaire"
fi

# --- Service systemd ---------------------------------------------------------
if [[ $WITH_SERVICE -eq 1 ]] && ! command -v systemctl >/dev/null; then
  warn "systemd absent : service non créé, lance « vigix » toi-même."
  WITH_SERVICE=0
fi
if [[ $WITH_SERVICE -eq 1 ]]; then
  info "Création du service systemd"
  cat > "$SERVICE_FILE" <<EOF
[Unit]
Description=Vigix - agent de supervision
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
  systemctl is-active --quiet vigix && ok "Service vigix actif" || fail "Le service n'a pas démarré : journalctl -u vigix"
  echo "  Logs en direct : journalctl -u vigix -f"
fi

echo
ok "Installation terminée."
echo "  Configuration : /etc/vigix/vigix.yaml · test des alertes : sudo vigix test-alert"
