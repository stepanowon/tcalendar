#Requires -Version 7
<#
.SYNOPSIS
  TCalendar 로컬 개발 환경 실행(아키텍처 4.3절, Q-252, Q-308). 컨테이너 없이 호스트에 설치한 도구로 띄운다.

.DESCRIPTION
  한 출처 https://localhost:9443 에서 `/`는 Next.js 개발 서버, `/api`는 Go 애플리케이션이 응답한다(Caddy).
  미리 설치할 것: PostgreSQL 18(서비스로 실행 중), Go(backend/go.mod), Node 24, Caddy 2.11, Mailpit.
  설정은 deploy/.env(예시 deploy/.env.example)에서 읽는다. 프로세스 ID와 로그는 deploy/local/.run/에 둔다.

.EXAMPLE
  pwsh deploy/local/dev.ps1            # up: DB 준비 → Mailpit → Go 빌드·마이그레이션·serve(+소스 감시) → Next.js → Caddy
  pwsh deploy/local/dev.ps1 up -NoWatch  # 백엔드 소스 감시 없이 띄운다(바꾼 뒤 restart-api로 반영)
  pwsh deploy/local/dev.ps1 status     # 구성 요소별 상태
  pwsh deploy/local/dev.ps1 restart-api  # 백엔드 코드를 바꾼 뒤 다시 빌드·마이그레이션·재시작
  pwsh deploy/local/dev.ps1 restart-web  # 새 파일·라우트가 반영되지 않을 때 Next.js 개발 서버 재시작
  pwsh deploy/local/dev.ps1 logs api     # 로그 보기(api | watch | web | caddy | mailpit), -Follow로 계속 보기

  백엔드 자동 재시작: up은 감시 프로세스(watch)를 함께 띄운다. backend/ 아래 .go·.sql·go.mod·go.sum이 바뀌면
  다시 빌드하고, 성공하면 마이그레이션을 적용한 뒤 Go 서버를 새 바이너리로 바꿔 띄운다. 빌드가 실패하면
  지금 서버를 그대로 두고 오류를 watch 로그에 남긴다. 프론트엔드는 Next.js 개발 서버가 스스로 다시 읽는다.
  pwsh deploy/local/dev.ps1 down       # 띄운 프로세스를 모두 끝낸다(DB 데이터는 그대로)
  pwsh deploy/local/dev.ps1 run api    # 구성 요소 하나를 이 셸에서 포그라운드로 실행(api | web | caddy | mailpit).
                                       # 출력은 콘솔로 나오고 셸을 끝내면 함께 끝난다. 도구·IDE의 작업으로 띄울 때 쓴다.
                                       # run api는 소스 감시도 함께 한다(-NoWatch로 끔). status·down은 그대로 쓴다.
#>
param(
  [Parameter(Position = 0)]
  [ValidateSet('up', 'down', 'status', 'restart-api', 'restart-web', 'migrate', 'logs', 'watch-api', 'run')]
  [string]$Command = 'up',
  [Parameter(Position = 1)]
  [ValidateSet('api', 'watch', 'web', 'caddy', 'mailpit')]
  [string]$Name = 'api',
  [switch]$Follow,
  [switch]$NoWatch
)

$ErrorActionPreference = 'Stop'
$Repo = (Resolve-Path (Join-Path $PSScriptRoot '..' '..')).Path
$RunDir = Join-Path $PSScriptRoot '.run'
$OnWindows = $IsWindows
$ExeSuffix = $OnWindows ? '.exe' : ''
New-Item -ItemType Directory -Force $RunDir | Out-Null

# 새로 설치한 도구가 이 셸의 PATH에 아직 없을 수 있어 시스템·사용자 PATH를 다시 읽는다(Windows).
if ($OnWindows) {
  $env:Path = @(
    [Environment]::GetEnvironmentVariable('Path', 'Machine'),
    [Environment]::GetEnvironmentVariable('Path', 'User'),
    $env:Path
  ) -join ';'
}

# ---------------------------------------------------------------- 설정
function Read-DotEnv([string]$Path) {
  $vars = @{}
  if (Test-Path $Path) {
    foreach ($line in Get-Content $Path) {
      if ($line -match '^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$') {
        $vars[$Matches[1]] = $Matches[2].Trim()
      }
    }
  }
  return $vars
}

$DotEnv = Read-DotEnv (Join-Path $Repo 'deploy' '.env')
function Get-Setting([string]$Key, [string]$Default = '') {
  $v = $DotEnv[$Key]
  if ([string]::IsNullOrEmpty($v)) { return $Default }
  return $v
}

$Cfg = [ordered]@{
  DbHost      = Get-Setting 'TC_DEV_DB_HOST' 'localhost'
  DbPort      = Get-Setting 'TC_DEV_DB_PORT' '5432'
  DbUser      = Get-Setting 'TC_DEV_DB_USER' 'postgres'
  DbPassword  = Get-Setting 'TC_DEV_DB_PASSWORD' 'postgres'
  DbName      = Get-Setting 'TC_DEV_DB_NAME' 'tcalendar'
  ApiPort     = Get-Setting 'TC_DEV_API_PORT' '8080'
  WebPort     = Get-Setting 'TC_DEV_WEB_PORT' '3000'
  HttpsPort   = Get-Setting 'TC_DEV_HTTPS_PORT' '9443'
  SmtpPort    = Get-Setting 'TC_DEV_SMTP_PORT' '1025'
  MailpitPort = Get-Setting 'TC_DEV_MAILPIT_UI_PORT' '8025'
  MailHost    = Get-Setting 'TC_DEV_MAIL_HOST'
}
# 실제 SMTP(TC_DEV_MAIL_HOST)를 지정하지 않으면 Mailpit으로 보낸다.
$UseMailpit = [string]::IsNullOrEmpty($Cfg.MailHost)

# 애플리케이션(pgx) 주소는 세션 시간대를 UTC로 둔다(데이터 모델 Q-185). psql(libpq)은 timezone 매개변수를 받지 않아 뺀다.
function Get-DatabaseUrl([string]$Db, [switch]$ForPsql) {
  $user = [uri]::EscapeDataString($Cfg.DbUser)
  $pw = [uri]::EscapeDataString($Cfg.DbPassword)
  $query = $ForPsql ? 'sslmode=disable' : 'sslmode=disable&timezone=UTC'
  return "postgres://${user}:${pw}@$($Cfg.DbHost):$($Cfg.DbPort)/${Db}?${query}"
}

# Go 애플리케이션 환경 변수(OPS-01). serve·migrate가 함께 쓴다.
function Set-AppEnvironment {
  $secret = Get-Setting 'TC_DEV_JWT_SECRET'
  if ($secret.Length -lt 32) {
    throw 'deploy/.env에 TC_DEV_JWT_SECRET(32바이트 이상)를 넣는다. 예: openssl rand -base64 48'
  }
  $env:TC_ENV = 'development'
  $env:TC_DATABASE_URL = Get-DatabaseUrl $Cfg.DbName
  $env:TC_HTTP_ADDR = "127.0.0.1:$($Cfg.ApiPort)"
  $env:TC_PUBLIC_ORIGIN = "https://localhost:$($Cfg.HttpsPort)"
  # 같은 호스트의 Caddy가 루프백으로 전달하므로 루프백만 믿는다(X-Forwarded-For로 원 IP).
  $env:TC_TRUSTED_PROXIES = Get-Setting 'TC_DEV_TRUSTED_PROXIES' '127.0.0.1,::1'
  $env:TC_JWT_KEY_ID = Get-Setting 'TC_DEV_JWT_KEY_ID' 'dev-1'
  $env:TC_JWT_SECRET = $secret
  if ($UseMailpit) {
    $env:TC_SMTP_HOST = '127.0.0.1'
    $env:TC_SMTP_PORT = $Cfg.SmtpPort
    $env:TC_SMTP_TLS = 'none'
    $env:TC_SMTP_USERNAME = ''
    $env:TC_SMTP_PASSWORD = ''
  }
  else {
    $env:TC_SMTP_HOST = $Cfg.MailHost
    $env:TC_SMTP_PORT = Get-Setting 'TC_DEV_MAIL_PORT' '587'
    $env:TC_SMTP_TLS = Get-Setting 'TC_DEV_MAIL_TLS' 'starttls'
    $env:TC_SMTP_USERNAME = Get-Setting 'TC_DEV_MAIL_USERNAME'
    $env:TC_SMTP_PASSWORD = Get-Setting 'TC_DEV_MAIL_PASSWORD'
  }
  $env:TC_SMTP_FROM = Get-Setting 'TC_DEV_SMTP_FROM' 'TCalendar <no-reply@tcalendar.localhost>'
}

# ---------------------------------------------------------------- 도구·프로세스
function Find-Tool([string]$Name, [string[]]$Fallbacks = @(), [string]$Hint = '') {
  $cmd = Get-Command $Name -ErrorAction SilentlyContinue | Select-Object -First 1
  if ($cmd) { return $cmd.Source }
  foreach ($f in $Fallbacks) { if (Test-Path $f) { return $f } }
  throw "$Name 을(를) 찾지 못했다. $Hint"
}

function Test-Port([int]$Port) {
  $client = [System.Net.Sockets.TcpClient]::new()
  try {
    return $client.ConnectAsync('127.0.0.1', $Port).Wait(300) -and $client.Connected
  }
  catch { return $false }
  finally { $client.Dispose() }
}

function Wait-Port([int]$Port, [int]$Seconds, [string]$What) {
  $deadline = (Get-Date).AddSeconds($Seconds)
  while ((Get-Date) -lt $deadline) {
    if (Test-Port $Port) { return }
    Start-Sleep -Milliseconds 500
  }
  throw "$What 이(가) $Seconds 초 안에 포트 $Port 를 열지 않았다. 'dev.ps1 logs' 로 로그를 본다."
}

function Get-PidFile([string]$Name) { Join-Path $RunDir "$Name.pid" }
function Get-LogFile([string]$Name) { Join-Path $RunDir "$Name.log" }

function Get-Running([string]$Name) {
  $file = Get-PidFile $Name
  if (-not (Test-Path $file)) { return $null }
  $id = [int](Get-Content $file -Raw)
  return Get-Process -Id $id -ErrorAction SilentlyContinue
}

function Start-Background([string]$Name, [string]$File, [string[]]$Arguments, [string]$WorkDir) {
  $log = Get-LogFile $Name
  if ($OnWindows) {
    # cmd.exe가 로그 파일로 돌리고, ShellExecute로 띄워 이 셸의 표준 입출력 핸들을 물려주지 않는다
    # (물려주면 `dev.ps1 up | ...`처럼 파이프로 부른 쪽이 배경 프로세스가 끝날 때까지 기다린다).
    $quoted = (@($File) + $Arguments | ForEach-Object { '"' + $_ + '"' }) -join ' '
    $psi = [System.Diagnostics.ProcessStartInfo]::new('cmd.exe', "/d /s /c `"$quoted > `"$log`" 2> `"$log.err`"`"")
    $psi.UseShellExecute = $true
    $psi.WorkingDirectory = $WorkDir
    $psi.WindowStyle = [System.Diagnostics.ProcessWindowStyle]::Hidden
    $p = [System.Diagnostics.Process]::Start($psi)
  }
  else {
    $p = Start-Process -FilePath $File -ArgumentList $Arguments -WorkingDirectory $WorkDir `
      -RedirectStandardOutput $log -RedirectStandardError "$log.err" -PassThru
  }
  Set-Content -Path (Get-PidFile $Name) -Value $p.Id -NoNewline
  Write-Host "  $Name 시작(PID $($p.Id), 로그 deploy/local/.run/$Name.log)"
}

function Stop-Component([string]$Name) {
  $p = Get-Running $Name
  if ($p) {
    if ($OnWindows) { & taskkill.exe /PID $p.Id /T /F | Out-Null }
    else { Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue }
    Write-Host "  $Name 종료(PID $($p.Id))"
  }
  Remove-Item (Get-PidFile $Name) -ErrorAction SilentlyContinue
}

function Assert-PortFree([int]$Port, [string]$What) {
  if (Test-Port $Port) {
    throw "포트 $Port 를 이미 다른 프로그램이 쓰고 있다($What). 그 프로그램을 끝내거나 deploy/.env에서 포트를 바꾼다."
  }
}

# ---------------------------------------------------------------- 단계
function Initialize-Database {
  $fallbacks = $OnWindows ? @(Join-Path $env:ProgramFiles 'PostgreSQL/18/bin/psql.exe') : @('/usr/lib/postgresql/18/bin/psql')
  $psql = Find-Tool 'psql' $fallbacks 'PostgreSQL 18 클라이언트(psql)를 설치한다.'
  $admin = Get-DatabaseUrl 'postgres' -ForPsql
  $exists = & $psql $admin -tAc "SELECT 1 FROM pg_database WHERE datname = '$($Cfg.DbName)'" 2>&1
  if ($LASTEXITCODE -ne 0) {
    throw "PostgreSQL($($Cfg.DbHost):$($Cfg.DbPort))에 접속하지 못했다. 서비스가 실행 중인지, deploy/.env의 TC_DEV_DB_* 값이 맞는지 확인한다.`n$exists"
  }
  if ("$exists".Trim() -ne '1') {
    & $psql $admin -c "CREATE DATABASE `"$($Cfg.DbName)`"" | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'DB를 만들지 못했다.' }
    Write-Host "  DB $($Cfg.DbName) 생성"
  }
  else {
    Write-Host "  DB $($Cfg.DbName) 확인($($Cfg.DbHost):$($Cfg.DbPort))"
  }
}

function Start-Mailpit {
  if (-not $UseMailpit) {
    Write-Host "  메일은 실제 SMTP($($Cfg.MailHost))로 보낸다(Mailpit 생략)"
    return
  }
  if (Get-Running 'mailpit') { Write-Host '  mailpit 이미 실행 중'; return }
  Assert-PortFree ([int]$Cfg.SmtpPort) 'Mailpit SMTP'
  $mailpit = Find-Tool 'mailpit' @() 'Mailpit을 설치한다(예: winget install axllent.mailpit).'
  Start-Background 'mailpit' $mailpit @(
    '--smtp', "127.0.0.1:$($Cfg.SmtpPort)", '--listen', "127.0.0.1:$($Cfg.MailpitPort)"
  ) $Repo
  Wait-Port ([int]$Cfg.SmtpPort) 15 'Mailpit'
}

$ApiBin = Join-Path $RunDir "tcalendar$ExeSuffix"

function Build-Api([string]$Out = $ApiBin) {
  $fallbacks = $OnWindows ? @(Join-Path $env:ProgramFiles 'Go/bin/go.exe') : @('/usr/local/go/bin/go')
  $go = Find-Tool 'go' $fallbacks 'Go를 설치한다(backend/go.mod).'
  Write-Host '  Go 애플리케이션 빌드'
  Push-Location (Join-Path $Repo 'backend')
  try {
    & $go build -o $Out ./cmd/tcalendar
    if ($LASTEXITCODE -ne 0) { throw 'go build 실패' }
  }
  finally { Pop-Location }
  return $Out
}

function Invoke-Migrate([string]$Bin) {
  Write-Host '  마이그레이션(goose → River)'
  & $Bin migrate
  if ($LASTEXITCODE -ne 0) { throw '마이그레이션 실패' }
}

function Start-Api([switch]$Prebuilt) {
  if (Get-Running 'api') { Write-Host '  api 이미 실행 중'; return }
  Assert-PortFree ([int]$Cfg.ApiPort) 'Go 애플리케이션'
  Set-AppEnvironment
  $bin = $Prebuilt ? $ApiBin : (Build-Api)
  Invoke-Migrate $bin
  Start-Background 'api' $bin @('serve') $Repo
  Wait-Port ([int]$Cfg.ApiPort) 30 'Go 애플리케이션'
}

# ---------------------------------------------------------------- 백엔드 소스 감시(자동 재시작)
# backend/ 아래 Go 소스·SQL(마이그레이션, sqlc 쿼리)·모듈 파일의 지문(경로, 크기, 수정 시각).
function Get-BackendFingerprint {
  $root = Join-Path $Repo 'backend'
  $files = Get-ChildItem -Path $root -Recurse -File -Include '*.go', '*.sql', 'go.mod', 'go.sum' -ErrorAction SilentlyContinue
  $sb = [System.Text.StringBuilder]::new()
  foreach ($f in ($files | Sort-Object FullName)) {
    [void]$sb.Append($f.FullName).Append('|').Append($f.Length).Append('|').Append($f.LastWriteTimeUtc.Ticks).Append("`n")
  }
  return $sb.ToString()
}

function Write-WatchLog([string]$Message) {
  Write-Host ("{0:HH:mm:ss} {1}" -f (Get-Date), $Message)
}

# 바뀐 소스를 다른 파일로 빌드하고(실행 중인 exe는 Windows에서 덮어쓸 수 없다), 성공했을 때만 서버를 바꾼다.
function Restart-ApiFromSource {
  $next = Join-Path $RunDir "tcalendar-next$ExeSuffix"
  try { Build-Api $next | Out-Null }
  catch {
    Write-WatchLog '빌드 실패: 지금 서버를 그대로 둔다. 컴파일 오류는 deploy/local/.run/watch.log.err. 소스를 고치면 다시 빌드한다.'
    return
  }
  Stop-Component 'api'
  for ($i = 0; $i -lt 20; $i++) {
    try { Move-Item -Force $next $ApiBin -ErrorAction Stop; break }
    catch { Start-Sleep -Milliseconds 250 }
  }
  try {
    Start-Api -Prebuilt
    Write-WatchLog 'api 재시작 완료'
  }
  catch { Write-WatchLog "api 시작 실패: $($_.Exception.Message) (api 로그를 본다)" }
}

function Invoke-WatchApi {
  # 로그 파일(cmd 리디렉션)에 한글이 깨지지 않도록 UTF-8로 쓴다.
  [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
  $OutputEncoding = [System.Text.Encoding]::UTF8
  Set-AppEnvironment
  Write-WatchLog "backend/ 감시 시작(.go, .sql, go.mod, go.sum). 끝내려면 dev.ps1 down"
  $last = Get-BackendFingerprint
  while ($true) {
    Start-Sleep -Milliseconds 1000
    $now = Get-BackendFingerprint
    if ($now -eq $last) { continue }
    # 저장이 여러 파일에 걸쳐 이어질 수 있어 지문이 잠시 멈출 때까지 기다린다.
    do {
      $last = $now
      Start-Sleep -Milliseconds 600
      $now = Get-BackendFingerprint
    } while ($now -ne $last)
    Write-WatchLog '소스 변경 감지: 다시 빌드'
    Restart-ApiFromSource
  }
}

function Start-Watch {
  if ($NoWatch) { Write-Host '  백엔드 소스 감시 안 함(-NoWatch). 바꾼 뒤 restart-api'; return }
  if (Get-Running 'watch') { Write-Host '  watch 이미 실행 중'; return }
  $pwsh = (Get-Process -Id $PID).Path
  Start-Background 'watch' $pwsh @('-NoProfile', '-File', $PSCommandPath, 'watch-api') $Repo
}

function Start-Web {
  if (Get-Running 'web') { Write-Host '  web 이미 실행 중'; return }
  Assert-PortFree ([int]$Cfg.WebPort) 'Next.js 개발 서버'
  $npm = Find-Tool 'npm' @() 'Node 24(npm 포함)를 설치한다.'
  $front = Join-Path $Repo 'frontend'
  if (-not (Test-Path (Join-Path $front 'node_modules'))) {
    Write-Host '  npm ci(처음 한 번)'
    Push-Location $front
    try { & $npm ci; if ($LASTEXITCODE -ne 0) { throw 'npm ci 실패' } } finally { Pop-Location }
  }
  Start-Background 'web' $npm @('run', 'dev', '--', '--hostname', '127.0.0.1', '--port', $Cfg.WebPort) $front
  Wait-Port ([int]$Cfg.WebPort) 90 'Next.js 개발 서버'
}

function Start-Caddy {
  if (Get-Running 'caddy') { Write-Host '  caddy 이미 실행 중'; return }
  Assert-PortFree ([int]$Cfg.HttpsPort) 'Caddy'
  $caddy = Find-Tool 'caddy' @() 'Caddy를 설치한다(예: winget install CaddyServer.Caddy).'
  $env:TC_DEV_HTTPS_PORT = $Cfg.HttpsPort
  $env:TC_DEV_API_UPSTREAM = "127.0.0.1:$($Cfg.ApiPort)"
  $env:TC_DEV_WEB_UPSTREAM = "127.0.0.1:$($Cfg.WebPort)"
  $caddyDir = Join-Path $Repo 'deploy' 'caddy'
  Start-Background 'caddy' $caddy @('run', '--config', 'Caddyfile.local', '--adapter', 'caddyfile') $caddyDir
  Wait-Port ([int]$Cfg.HttpsPort) 20 'Caddy'
}

function Show-Status {
  $rows = foreach ($item in @(
      @{ Name = 'mailpit'; Port = $Cfg.SmtpPort; Skip = -not $UseMailpit },
      @{ Name = 'api'; Port = $Cfg.ApiPort },
      @{ Name = 'watch'; Port = $null },
      @{ Name = 'web'; Port = $Cfg.WebPort },
      @{ Name = 'caddy'; Port = $Cfg.HttpsPort }
    )) {
    $p = Get-Running $item.Name
    [pscustomobject]@{
      구성  = $item.Name
      PID   = $p ? $p.Id : '-'
      포트  = $item.Port
      상태  = $item.Skip ? '사용 안 함(실제 SMTP)' : ($p ? ((-not $item.Port -or (Test-Port ([int]$item.Port))) ? '실행 중' : '시작 중') : '꺼짐')
    }
  }
  $rows | Format-Table -AutoSize | Out-String | Write-Host
  Write-Host "웹 앱      https://localhost:$($Cfg.HttpsPort)"
  if ($UseMailpit) { Write-Host "메일 확인  http://127.0.0.1:$($Cfg.MailpitPort)" }
}

# ---------------------------------------------------------------- 포그라운드 실행(run)
# 이 셸 프로세스를 구성 요소의 PID로 기록해 status·down이 그대로 동작하게 한다(down은 이 셸과 자식을 함께 끝낸다).
function Register-Foreground([string[]]$Names) {
  foreach ($n in $Names) { Set-Content -Path (Get-PidFile $n) -Value $PID -NoNewline }
}
function Unregister-Foreground([string[]]$Names) {
  foreach ($n in $Names) {
    $file = Get-PidFile $n
    if ((Test-Path $file) -and ((Get-Content $file -Raw) -eq "$PID")) { Remove-Item $file -ErrorAction SilentlyContinue }
  }
}

function Start-ServeChild {
  Write-WatchLog 'api serve 시작'
  return Start-Process -FilePath $ApiBin -ArgumentList 'serve' -WorkingDirectory $Repo -NoNewWindow -PassThru
}

function Stop-ServeChild($Child) {
  if ($Child -and -not $Child.HasExited) {
    Stop-Process -Id $Child.Id -Force -ErrorAction SilentlyContinue
    $Child.WaitForExit(5000) | Out-Null
  }
}

function Invoke-RunApi {
  if (Get-Running 'api') { throw 'api가 이미 실행 중이다. 먼저 dev.ps1 down' }
  Assert-PortFree ([int]$Cfg.ApiPort) 'Go 애플리케이션'
  Initialize-Database
  Set-AppEnvironment
  Invoke-Migrate (Build-Api)
  $names = $NoWatch ? @('api') : @('api', 'watch')
  Register-Foreground $names
  $child = Start-ServeChild
  try {
    if ($NoWatch) { $child.WaitForExit(); return }
    Write-WatchLog 'backend/ 감시 시작(.go, .sql, go.mod, go.sum)'
    $last = Get-BackendFingerprint
    $reported = $false
    while ($true) {
      Start-Sleep -Milliseconds 1000
      if ($child.HasExited -and -not $reported) {
        Write-WatchLog "api serve 종료(코드 $($child.ExitCode)). 소스를 고치면 다시 빌드해 띄운다."
        $reported = $true
      }
      $now = Get-BackendFingerprint
      if ($now -eq $last) { continue }
      do { $last = $now; Start-Sleep -Milliseconds 600; $now = Get-BackendFingerprint } while ($now -ne $last)
      Write-WatchLog '소스 변경 감지: 다시 빌드'
      $next = Join-Path $RunDir "tcalendar-next$ExeSuffix"
      try { Build-Api $next | Out-Null }
      catch { Write-WatchLog '빌드 실패: 지금 서버를 그대로 둔다. 소스를 고치면 다시 빌드한다.'; continue }
      Stop-ServeChild $child
      for ($i = 0; $i -lt 20; $i++) {
        try { Move-Item -Force $next $ApiBin -ErrorAction Stop; break } catch { Start-Sleep -Milliseconds 250 }
      }
      try { Invoke-Migrate $ApiBin } catch { Write-WatchLog "마이그레이션 실패: $($_.Exception.Message)"; continue }
      $child = Start-ServeChild
      $reported = $false
    }
  }
  finally {
    Stop-ServeChild $child
    Unregister-Foreground $names
  }
}

function Invoke-RunTool([string]$Name, [string]$File, [string[]]$Arguments, [string]$WorkDir) {
  if (Get-Running $Name) { throw "$Name 이(가) 이미 실행 중이다. 먼저 dev.ps1 down" }
  Register-Foreground @($Name)
  Push-Location $WorkDir
  try { & $File @Arguments }
  finally { Pop-Location; Unregister-Foreground @($Name) }
}

function Invoke-Run {
  [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
  switch ($Name) {
    'api' { Invoke-RunApi }
    'web' {
      Assert-PortFree ([int]$Cfg.WebPort) 'Next.js 개발 서버'
      $npm = Find-Tool 'npm' @() 'Node 24(npm 포함)를 설치한다.'
      $front = Join-Path $Repo 'frontend'
      if (-not (Test-Path (Join-Path $front 'node_modules'))) {
        Push-Location $front
        try { & $npm ci; if ($LASTEXITCODE -ne 0) { throw 'npm ci 실패' } } finally { Pop-Location }
      }
      Invoke-RunTool 'web' $npm @('run', 'dev', '--', '--hostname', '127.0.0.1', '--port', $Cfg.WebPort) $front
    }
    'caddy' {
      Assert-PortFree ([int]$Cfg.HttpsPort) 'Caddy'
      $caddy = Find-Tool 'caddy' @() 'Caddy를 설치한다(예: winget install CaddyServer.Caddy).'
      $env:TC_DEV_HTTPS_PORT = $Cfg.HttpsPort
      $env:TC_DEV_API_UPSTREAM = "127.0.0.1:$($Cfg.ApiPort)"
      $env:TC_DEV_WEB_UPSTREAM = "127.0.0.1:$($Cfg.WebPort)"
      Invoke-RunTool 'caddy' $caddy @('run', '--config', 'Caddyfile.local', '--adapter', 'caddyfile') (Join-Path $Repo 'deploy' 'caddy')
    }
    'mailpit' {
      if (-not $UseMailpit) { Write-Host "메일은 실제 SMTP($($Cfg.MailHost))로 보낸다. Mailpit을 띄우지 않는다."; return }
      Assert-PortFree ([int]$Cfg.SmtpPort) 'Mailpit SMTP'
      $mailpit = Find-Tool 'mailpit' @() 'Mailpit을 설치한다(예: winget install axllent.mailpit).'
      Invoke-RunTool 'mailpit' $mailpit @('--smtp', "127.0.0.1:$($Cfg.SmtpPort)", '--listen', "127.0.0.1:$($Cfg.MailpitPort)") $Repo
    }
  }
}

# ---------------------------------------------------------------- 명령
switch ($Command) {
  'up' {
    Write-Host 'TCalendar 로컬 개발 환경 시작'
    Initialize-Database
    Start-Mailpit
    Start-Api
    Start-Watch
    Start-Web
    Start-Caddy
    Write-Host ''
    Show-Status
  }
  'down' {
    Write-Host 'TCalendar 로컬 개발 환경 종료'
    foreach ($n in 'watch', 'caddy', 'web', 'api', 'mailpit') { Stop-Component $n }
  }
  'status' { Show-Status }
  'restart-api' {
    Stop-Component 'api'
    Start-Api
  }
  'restart-web' {
    Stop-Component 'web'
    Start-Web
  }
  'migrate' {
    Initialize-Database
    Set-AppEnvironment
    Invoke-Migrate (Build-Api)
  }
  'watch-api' { Invoke-WatchApi }
  'run' { Invoke-Run }
  'logs' {
    $log = Get-LogFile $Name
    if (-not (Test-Path $log)) { throw "$Name 로그가 없다($log)" }
    if ($Follow) { Get-Content $log -Tail 50 -Wait }
    else { Get-Content $log -Tail 80; Get-Content "$log.err" -Tail 40 -ErrorAction SilentlyContinue }
  }
}
