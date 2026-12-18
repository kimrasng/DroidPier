# DroidPier 노트북 설치 스크립트 (Windows): remote-android를 내려받고 웹 콘솔에 연결합니다.
# 사용법: & ([scriptblock]::Create((irm <웹 콘솔 주소>/install.ps1))) <설치 토큰>
param(
    [Parameter(Position = 0)][string]$Token,
    [Parameter(ValueFromRemainingArguments = $true)][string[]]$JoinArgs
)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$baseUrl = @BASE_URL@
if (-not $Token) {
    Write-Error "사용법: & ([scriptblock]::Create((irm $baseUrl/install.ps1))) <설치 토큰>"
    return
}

$arch = $env:PROCESSOR_ARCHITECTURE
if ($env:PROCESSOR_ARCHITEW6432) { $arch = $env:PROCESSOR_ARCHITEW6432 }
switch ($arch) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { throw "지원하지 않는 CPU입니다: $arch" }
}

$dir = Join-Path $env:LOCALAPPDATA 'Programs\remote-android'
$exe = Join-Path $dir 'remote-android.exe'
New-Item -ItemType Directory -Force -Path $dir | Out-Null
$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ('remote-android-' + [guid]::NewGuid().ToString() + '.exe')
try {
    Write-Host "remote-android (windows/$arch) 내려받는 중: $baseUrl"
    Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/download/remote-android?os=windows&arch=$arch" -OutFile $tmp
    $expected = ([string](Invoke-RestMethod -UseBasicParsing -Uri "$baseUrl/download/remote-android.sha256?os=windows&arch=$arch")).Trim()
    $actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $tmp).Hash.ToLowerInvariant()
    if ($actual -ne $expected) { throw '체크섬이 일치하지 않습니다. 설치를 중단합니다.' }
    # A running agent locks the executable; join restarts it afterwards.
    try { & schtasks.exe /End /TN DroidPierAgent 2>$null | Out-Null } catch { }
    Get-Process -Name remote-android -ErrorAction SilentlyContinue |
        Where-Object { $_.Path -eq $exe } | Stop-Process -Force -ErrorAction SilentlyContinue
    Move-Item -Force -LiteralPath $tmp -Destination $exe
} finally {
    Remove-Item -Force -ErrorAction SilentlyContinue -LiteralPath $tmp
}
Unblock-File -LiteralPath $exe -ErrorAction SilentlyContinue
Write-Host "설치됨: $exe"

# Keep the user's PATH as REG_EXPAND_SZ so existing %VARIABLE% entries survive.
$environment = Get-Item -LiteralPath 'HKCU:\Environment'
$userPath = [string]$environment.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
if (-not (($userPath -split ';') -contains $dir)) {
    $newPath = $dir
    if ($userPath) { $newPath = $userPath.TrimEnd(';') + ';' + $dir }
    New-ItemProperty -LiteralPath 'HKCU:\Environment' -Name Path -PropertyType ExpandString -Value $newPath -Force | Out-Null
    # Setting a user variable broadcasts the environment change to new terminals.
    [Environment]::SetEnvironmentVariable('DROIDPIER_INSTALL', '1', 'User')
    [Environment]::SetEnvironmentVariable('DROIDPIER_INSTALL', $null, 'User')
    Write-Host "사용자 PATH에 추가했습니다: $dir (새 터미널부터 적용)"
}
$sessionPath = [string]$env:Path
if (-not (($sessionPath -split ';') -contains $dir)) { $env:Path = $sessionPath.TrimEnd(';') + ';' + $dir }

& $exe join $baseUrl $Token @JoinArgs
if ($LASTEXITCODE -ne 0) { throw "remote-android join이 실패했습니다 (종료 코드 $LASTEXITCODE)." }

# Installs the DroidPier plugin into every Android Studio 2026.1 or newer. Failures only print a notice.
function Install-StudioPlugin {
    $root = Join-Path $env:APPDATA 'Google'
    $targets = @(Get-ChildItem -LiteralPath $root -Directory -Filter 'AndroidStudio*' -ErrorAction SilentlyContinue | Where-Object {
        if ($_.Name -match '^AndroidStudio[A-Za-z]*(\d+)\.(\d+)') {
            ([int]$Matches[1] -gt 2026) -or ([int]$Matches[1] -eq 2026 -and [int]$Matches[2] -ge 1)
        } else { $false }
    })
    if ($targets.Count -eq 0) {
        Write-Host 'Android Studio 2026.1 이상을 찾지 못해 DroidPier 플러그인 설치를 건너뜁니다. Studio를 한 번 실행한 뒤 설치 명령을 다시 실행하면 설치됩니다.'
        return
    }
    $work = Join-Path ([System.IO.Path]::GetTempPath()) ('droidpier-studio-' + [guid]::NewGuid().ToString())
    New-Item -ItemType Directory -Force -Path $work | Out-Null
    try {
        $zip = Join-Path $work 'droidpier-studio.zip'
        try {
            Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/download/droidpier-studio.zip" -OutFile $zip
        } catch {
            Write-Host '웹 콘솔에 Android Studio 플러그인이 없어 설치를 건너뜁니다.'
            return
        }
        $expected = ([string](Invoke-RestMethod -UseBasicParsing -Uri "$baseUrl/download/droidpier-studio.zip.sha256")).Trim()
        $actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash.ToLowerInvariant()
        if ($actual -ne $expected) { throw '플러그인 체크섬이 일치하지 않습니다.' }
        $extracted = Join-Path $work 'plugin'
        Expand-Archive -LiteralPath $zip -DestinationPath $extracted -Force
        $source = Join-Path $extracted 'droidpier-studio'
        foreach ($target in $targets) {
            $plugins = Join-Path $target.FullName 'plugins'
            $dest = Join-Path $plugins 'droidpier-studio'
            try {
                New-Item -ItemType Directory -Force -Path $plugins | Out-Null
                # A running Studio locks the old jar; the previous version moves out first so Studio never sees two copies.
                if (Test-Path -LiteralPath $dest) { Move-Item -LiteralPath $dest -Destination (Join-Path $work ('old-' + [guid]::NewGuid().ToString())) }
                Copy-Item -Recurse -LiteralPath $source -Destination $dest
                Write-Host "Android Studio 플러그인 설치됨: $dest"
            } catch {
                Write-Warning "$($target.Name)에 플러그인을 설치하지 못했습니다. Android Studio를 종료한 뒤 설치 명령을 다시 실행하세요. ($($_.Exception.Message))"
            }
        }
        Write-Host 'Android Studio를 다시 시작하면 DroidPier 기기가 Device Manager에 표시됩니다.'
    } finally {
        Remove-Item -Recurse -Force -ErrorAction SilentlyContinue -LiteralPath $work
    }
}
try {
    Install-StudioPlugin
} catch {
    Write-Warning "Android Studio 플러그인을 설치하지 못했습니다. 노트북 연결은 정상입니다. ($($_.Exception.Message))"
}
