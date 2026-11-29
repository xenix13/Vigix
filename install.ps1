#Requires -RunAsAdministrator
<#
  Vigix - installation tout-en-un pour Windows
  Copie vigix.exe, protège le dossier de configuration, lance la configuration
  guidée (scan du réseau, alertes) puis installe et démarre le service Windows.

  Usage (PowerShell en administrateur, dans le dossier contenant vigix.exe) :
    .\install.ps1              # installation complète
    .\install.ps1 -Yes         # sans question (choix par défaut)
    .\install.ps1 -Uninstall   # supprime le service et le programme (la configuration reste)
#>
param([switch]$Yes, [switch]$Uninstall)
$ErrorActionPreference = 'Stop'

$InstallDir = Join-Path $env:ProgramFiles 'Vigix'
$DataDir    = Join-Path $env:ProgramData 'Vigix'
$Exe        = Join-Path $InstallDir 'vigix.exe'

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
    Ok "Vigix désinstallé (configuration conservée dans $DataDir)"
    exit 0
}

$Source = Join-Path $PSScriptRoot 'vigix.exe'
if (-not (Test-Path $Source)) { throw "vigix.exe introuvable à côté de install.ps1" }

# 1. Programme
Info "Installation dans $InstallDir"
if (Test-Path $Exe) { & $Exe service stop | Out-Null }
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Copy-Item $Source $Exe -Force
Unblock-File $Exe
$path = [Environment]::GetEnvironmentVariable('Path', 'Machine')
if (($path -split ';') -notcontains $InstallDir) {
    [Environment]::SetEnvironmentVariable('Path', "$path;$InstallDir", 'Machine')
}
$env:Path += ";$InstallDir"
Ok ("Installé : " + (& $Exe --version))

# 2. Dossier de configuration réservé à SYSTEM et aux administrateurs (il contiendra des mots de passe)
New-Item -ItemType Directory -Force -Path $DataDir | Out-Null
icacls $DataDir /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' | Out-Null
Ok "Dossier de configuration protégé : $DataDir"

# 3. Configuration guidée
if (-not (Test-Path (Join-Path $DataDir 'vigix.yaml'))) {
    Info "Configuration guidée"
    if ($Yes) { & $Exe setup --yes } else { & $Exe setup }
} else {
    Ok "Configuration existante conservée (vigix setup pour la refaire)"
}

# 4. Pare-feu : API locale (appli Vigix), réseaux privés et domaine uniquement
if (-not (Get-NetFirewallRule -Name 'Vigix-API' -ErrorAction SilentlyContinue)) {
    New-NetFirewallRule -Name 'Vigix-API' -DisplayName 'Vigix - API locale (TCP 9100)' -Direction Inbound `
        -Protocol TCP -LocalPort 9100 -Action Allow -Profile Domain,Private | Out-Null
    Ok "Pare-feu : port 9100 ouvert sur les réseaux privés et de domaine"
}
if (-not (Get-NetFirewallRule -Name 'Vigix-Annonces' -ErrorAction SilentlyContinue)) {
    New-NetFirewallRule -Name 'Vigix-Annonces' -DisplayName 'Vigix - annonces des agents (UDP 9101)' -Direction Inbound `
        -Protocol UDP -LocalPort 9101 -Action Allow -Profile Domain,Private | Out-Null
    Ok "Pare-feu : annonces Vigix (UDP 9101) autorisées sur les réseaux privés et de domaine"
}

# 5. Service Windows
Info "Service Windows"
& $Exe service install
& $Exe service restart | Out-Null
& $Exe service status

Write-Host ""
Ok "Installation terminée."
Write-Host "   Configuration : $DataDir\vigix.yaml"
Write-Host "   Journal       : $DataDir\vigix.log"
Write-Host "   Test alertes  : vigix test-alert   ·   état : vigix service status"
