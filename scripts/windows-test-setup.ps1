<#
Aşama 5'teki kurulum dosyası gelene kadar deneme kurulumu yapar.
Kolay yol: aynı klasördeki Kur.cmd dosyasına çift tıklayın.

Elle çalıştırmak için, yönetici PowerShell'de:

  powershell -ExecutionPolicy Bypass -File .\windows-test-setup.ps1 [-Role teacher | -Role student | -Remove]

Seçenek verilmezse sorar. -Remove programı ve tüm eşleşmeleri siler.
#>
#Requires -RunAsAdministrator
param(
    [ValidateSet('teacher', 'student')][string]$Role,
    [string]$Exe,
    [switch]$Remove
)
$ErrorActionPreference = 'Stop'

# Parametre varsayılanı olarak yazılmaz: PowerShell 5.1'de $PSScriptRoot orada boş kalabilir.
if (-not $Exe) { $Exe = Join-Path $PSScriptRoot 'sinif.exe' }

if (-not $Role -and -not $Remove) {
    Write-Host ''
    Write-Host 'Bu bilgisayar kimin?'
    Write-Host '  1  Öğretmen bilgisayarı'
    Write-Host '  2  Öğrenci bilgisayarı'
    Write-Host '  3  Programı kaldır (eşleşmeler de silinir)'
    do { $choice = "$(Read-Host '1, 2 veya 3 yazıp Enter''a basın')".Trim() } until ($choice -in '1', '2', '3')
    switch ($choice) {
        '1' { $Role = 'teacher' }
        '2' { $Role = 'student' }
        '3' { $Remove = $true }
    }
}
if (-not $Remove -and -not (Test-Path -LiteralPath $Exe)) {
    throw "sinif.exe bulunamadı: $Exe. Kurulum klasöründeki tüm dosyaları birlikte kopyalayın."
}

$program = Join-Path ([Environment]::GetFolderPath('ProgramFiles')) 'Sinif'
$data = Join-Path ([Environment]::GetFolderPath('CommonApplicationData')) 'Sinif'
$target = Join-Path $program 'sinif.exe'
$ruleGroup = 'Sinif'
$shortcut = Join-Path ([Environment]::GetFolderPath('CommonDesktopDirectory')) 'Sinif.lnk'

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
    foreach ($path in $program, $data, $shortcut) {
        if (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path -Recurse -Force }
    }
    Write-Host 'Program, ayarlar ve eşleşmeler silindi.'
    return
}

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

if ($Role -eq 'student') {
    $prepare = Start-Process -FilePath $target -ArgumentList '--prepare' -Wait -PassThru
    if ($prepare.ExitCode -ne 0) { throw 'Öğrenci kimliği oluşturulamadı.' }
}

$client = '{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
$webview = @("HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\$client", "HKLM:\SOFTWARE\Microsoft\EdgeUpdate\Clients\$client") | Where-Object { Test-Path $_ }
if (-not $webview) { Write-Warning 'Microsoft Edge WebView2 Runtime bu bilgisayarda bulunamadı. Program penceresi açılmayabilir.' }

$link = (New-Object -ComObject WScript.Shell).CreateShortcut($shortcut)
$link.TargetPath = $target
$link.WorkingDirectory = $program
$link.Save()

Write-Host ''
Write-Host "Kuruldu: $target" -ForegroundColor Green
# Program yönetici yetkisi olmadan başlasın diye Gezgin üzerinden açılır.
Start-Process -FilePath 'explorer.exe' -ArgumentList "`"$target`""
if ($Role -eq 'student') {
    Write-Host 'Program açılıyor. Öğretmen bilgisayarında "Ağdaki cihazları tara"ya basın ve bu bilgisayara bağlanın.'
    Write-Host 'Pencere açılmazsa masaüstündeki "Sinif" simgesine çift tıklayın. Bu deneme kurulumunda bilgisayar her açıldığında da simgeye çift tıklamanız gerekir.'
} else {
    Write-Host 'Program açılıyor. Açılmazsa masaüstündeki "Sinif" simgesine çift tıklayın.'
}
Write-Host 'Bu pencereyi kapatabilirsiniz.'
