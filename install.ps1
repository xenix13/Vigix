#Requires -RunAsAdministrator
<#
  Vigix - installation tout-en-un pour Windows
  Copie vigix.exe, protège le dossier de configuration, lance la configuration
  guidée (scan du réseau, alertes) puis installe et démarre le service Windows.

  Usage (PowerShell en administrateur, dans le dossier contenant vigix.exe) :
    .\install.ps1              # installation complète
    .\install.ps1 -Yes         # sans question (choix par défaut)
    .\install.ps1 -Uninstall   # supprime le service et le programme (la configuration reste)
    .\install.ps1 -Lang en     # langue des messages, alertes et rapports (fr ou en)

  Usage (PowerShell as administrator, in the folder containing vigix.exe):
    .\install.ps1 -Lang en          # full install, in English
    .\install.ps1 -Lang en -Yes     # same, no questions (default choices)
    .\install.ps1 -Uninstall        # removes the service and program (configuration kept)
#>
param([switch]$Yes, [switch]$Uninstall, [ValidateSet('', 'fr', 'en')][string]$Lang = '')
$ErrorActionPreference = 'Stop'

$InstallDir = Join-Path $env:ProgramFiles 'Vigix'
$DataDir    = Join-Path $env:ProgramData 'Vigix'
$Exe        = Join-Path $InstallDir 'vigix.exe'

# Langue : -Lang, sinon celle d'une configuration existante, sinon on demande (défaut : langue de Windows).
$ConfigFile = Join-Path $DataDir 'vigix.yaml'
if (-not $Lang -and (Test-Path $ConfigFile)) {
    $m = Select-String -Path $ConfigFile -Pattern '^language:\s*"?([a-z]+)' | Select-Object -First 1
    if ($m) { $Lang = $m.Matches[0].Groups[1].Value }
}
if (-not $Lang) {
    $Lang = if ((Get-Culture).TwoLetterISOLanguageName -eq 'fr') { 'fr' } else { 'en' }
    if (-not $Yes -and -not $Uninstall -and -not (Test-Path $ConfigFile)) {
        $answer = Read-Host "Langue / Language (fr/en) [$Lang]"
        if ($answer -match '^(fr|en)') { $Lang = $Matches[1] }
    }
}
if ($Lang -ne 'en') { $Lang = 'fr' }
$env:VIGIX_LANG = $Lang
# T 'texte français' 'English text'
function T($fr, $en) { if ($Lang -eq 'en') { $en } else { $fr } }

function Info($m) { Write-Host "==> $m" -ForegroundColor Cyan }
function Ok($m)   { Write-Host " v  $m" -ForegroundColor Green }
function Warn($m) { Write-Host " !  $m" -ForegroundColor Yellow }

if ($Uninstall) {
    if (Test-Path $Exe) { & $Exe service uninstall }
    Remove-NetFirewallRule -Name 'Vigix-API' -ErrorAction SilentlyContinue
    Remove-NetFirewallRule -Name 'Vigix-Annonces' -ErrorAction SilentlyContinue
    Remove-Item $InstallDir -Recurse -Force -ErrorAction SilentlyContinue
    $path = [Environment]::GetEnvironmentVariable('Path', 'Machine')
    [Environment]::SetEnvironmentVariable('Path', (($path -split ';') -ne $InstallDir) -join ';', 'Machine')
    Ok ((T "Vigix désinstallé (configuration conservée dans " "Vigix uninstalled (configuration kept in ") + "$DataDir)")
    exit 0
}

$Source = Join-Path $PSScriptRoot 'vigix.exe'
if (-not (Test-Path $Source)) { throw (T "vigix.exe introuvable à côté de install.ps1" "vigix.exe not found next to install.ps1") }

# 1. Programme
Info ((T "Installation dans " "Installing in ") + $InstallDir)
if (Test-Path $Exe) { & $Exe service stop | Out-Null }
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Copy-Item $Source $Exe -Force
Unblock-File $Exe
$path = [Environment]::GetEnvironmentVariable('Path', 'Machine')
if (($path -split ';') -notcontains $InstallDir) {
    [Environment]::SetEnvironmentVariable('Path', "$path;$InstallDir", 'Machine')
}
$env:Path += ";$InstallDir"
Ok ((T "Installé : " "Installed: ") + (& $Exe --version))

# 2. Dossier de configuration réservé à SYSTEM et aux administrateurs (il contiendra des mots de passe)
New-Item -ItemType Directory -Force -Path $DataDir | Out-Null
icacls $DataDir /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' | Out-Null
Ok ((T "Dossier de configuration protégé : " "Configuration folder protected: ") + $DataDir)

# 3. Configuration guidée
if (-not (Test-Path $ConfigFile)) {
    Info (T "Configuration guidée" "Guided setup")
    if ($Yes) { & $Exe setup --yes --lang $Lang } else { & $Exe setup --lang $Lang }
} else {
    Ok (T "Configuration existante conservée (vigix setup pour la refaire)" "Existing configuration kept (vigix setup to redo it)")
}

# 4. Pare-feu : API locale (appli Vigix), réseaux privés et domaine uniquement
if (-not (Get-NetFirewallRule -Name 'Vigix-API' -ErrorAction SilentlyContinue)) {
    New-NetFirewallRule -Name 'Vigix-API' -DisplayName (T 'Vigix - API locale (TCP 9100)' 'Vigix - local API (TCP 9100)') -Direction Inbound `
        -Protocol TCP -LocalPort 9100 -Action Allow -Profile Domain,Private | Out-Null
    Ok (T "Pare-feu : port 9100 ouvert sur les réseaux privés et de domaine" "Firewall: port 9100 open on private and domain networks")
}
if (-not (Get-NetFirewallRule -Name 'Vigix-Annonces' -ErrorAction SilentlyContinue)) {
    New-NetFirewallRule -Name 'Vigix-Annonces' -DisplayName (T 'Vigix - annonces des agents (UDP 9101)' 'Vigix - agent announcements (UDP 9101)') -Direction Inbound `
        -Protocol UDP -LocalPort 9101 -Action Allow -Profile Domain,Private | Out-Null
    Ok (T "Pare-feu : annonces Vigix (UDP 9101) autorisées sur les réseaux privés et de domaine" "Firewall: Vigix announcements (UDP 9101) allowed on private and domain networks")
}

# 5. Service Windows
Info (T "Service Windows" "Windows service")
& $Exe service install
& $Exe service restart | Out-Null
& $Exe service status

Write-Host ""
Ok (T "Installation terminée." "Installation complete.")
Write-Host ("   " + (T "Configuration : " "Configuration: ") + $ConfigFile)
Write-Host ("   " + (T "Journal       : " "Log:           ") + "$DataDir\vigix.log")
Write-Host ("   " + (T "Test alertes  : vigix test-alert   ·   état : vigix service status" "Alert test:    vigix test-alert   ·   status: vigix service status"))
