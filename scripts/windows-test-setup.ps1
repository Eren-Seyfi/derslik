<#
Aşama 5'teki kurulum dosyası gelene kadar deneme kurulumu yapar.
Yönetici PowerShell'de, sinif.exe ile aynı klasörde çalıştırın:

  powershell -ExecutionPolicy Bypass -File .\windows-test-setup.ps1 -Role teacher
  powershell -ExecutionPolicy Bypass -File .\windows-test-setup.ps1 -Role student
  powershell -ExecutionPolicy Bypass -File .\windows-test-setup.ps1 -Remove

-Remove programı ve tüm eşleşmeleri siler.
#>
#Requires -RunAsAdministrator
[CmdletBinding(DefaultParameterSetName = 'Install')]
param(
    [Parameter(Mandatory, ParameterSetName = 'Install')][ValidateSet('teacher', 'student')][string]$Role,
    [Parameter(ParameterSetName = 'Install')][string]$Exe = (Join-Path $PSScriptRoot 'sinif.exe'),
    [Parameter(Mandatory, ParameterSetName = 'Remove')][switch]$Remove
)
$ErrorActionPreference = 'Stop'

$program = Join-Path ([Environment]::GetFolderPath('ProgramFiles')) 'Sinif'
$data = Join-Path ([Environment]::GetFolderPath('CommonApplicationData')) 'Sinif'
$target = Join-Path $program 'sinif.exe'
$ruleGroup = 'Sinif'

# Yerelleştirilmiş grup adları yerine SID: Türkçe Windows'ta "Users" yoktur.
$system = '*S-1-5-18'
$admins = '*S-1-5-32-544'
$users = '*S-1-5-32-545'

function Invoke-Icacls {
    & icacls.exe @args | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "icacls başarısız: $args" }
}

# Standart kullanıcı ProgramData altında klasör açabilir. Hazır bulunan klasör
# bir bağlantı noktasıysa izinler başka bir yere uygulanırdı.
function New-SecureFolder([string]$Path, [string]$UserRights) {
    $existing = Get-Item -LiteralPath $Path -Force -ErrorAction SilentlyContinue
    if ($existing -and ($existing.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        throw "$Path bir bağlantı noktası. Silip yeniden deneyin."
    }
    if (-not $existing) { New-Item -ItemType Directory -Path $Path | Out-Null }
    Invoke-Icacls $Path /setowner $admins
    Invoke-Icacls $Path /inheritance:r /grant:r "${system}:(OI)(CI)F" "${admins}:(OI)(CI)F" "${users}:(OI)(CI)$UserRights"
}

Get-Process -Name sinif -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $target } | Stop-Process -Force
Get-NetFirewallRule -Group $ruleGroup -ErrorAction SilentlyContinue | Remove-NetFirewallRule
Start-Sleep -Milliseconds 500

if ($Remove) {
    foreach ($path in $program, $data) {
        if (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path -Recurse -Force }
    }
    Write-Host 'Program, ayarlar ve eşleşmeler silindi.'
    return
}

if (-not (Test-Path -LiteralPath $Exe)) { throw "sinif.exe bulunamadı: $Exe" }
New-Item -ItemType Directory -Path $program -Force | Out-Null
Copy-Item -LiteralPath $Exe -Destination $target -Force

New-SecureFolder $data 'RX'
$roleFile = Join-Path $data 'role.json'
Remove-Item -LiteralPath $roleFile -Force -ErrorAction SilentlyContinue
# BOM'suz yazılır: PowerShell 5.1'in "-Encoding utf8" seçeneği BOM ekler.
[IO.File]::WriteAllText($roleFile, (@{ role = $Role } | ConvertTo-Json -Compress))

if ($Role -eq 'teacher') {
    New-SecureFolder (Join-Path $data 'teacher') 'M'
    $rule = @{ Group = $ruleGroup; Direction = 'Inbound'; Action = 'Allow'; Program = $target; RemoteAddress = 'LocalSubnet'; Profile = 'Any' }
    New-NetFirewallRule @rule -DisplayName 'Sinif keşif' -Protocol UDP -LocalPort 47600 | Out-Null
    New-NetFirewallRule @rule -DisplayName 'Sinif bağlantı' -Protocol TCP -LocalPort 47601, 47602 | Out-Null
}

$client = '{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
$webview = @("HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\$client", "HKLM:\SOFTWARE\Microsoft\EdgeUpdate\Clients\$client") | Where-Object { Test-Path $_ }
if (-not $webview) { Write-Warning 'Microsoft Edge WebView2 Runtime bu bilgisayarda bulunamadı. Program penceresi açılmayabilir.' }

Write-Host "Kuruldu: $target ($Role)"
if ($Role -eq 'teacher') {
    Write-Host 'Programı yönetici olmayan bir pencereden başlatın:'
    Write-Host "  & '$target'"
} else {
    Write-Host 'Önce eşleştirin (yönetici onayı ister):'
    Write-Host "  & '$target' --pair"
    Write-Host 'Sonra yönetici olmayan bir pencereden normal modda başlatın:'
    Write-Host "  & '$target'"
}
