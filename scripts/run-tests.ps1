[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [ValidateSet('go', 'build', 'install-wails', 'wails', 'desktop', 'python', 'python-sandbox', 'frontend', 'assistant-install', 'assistant-frontend')]
    [string]$Mode,

    [string]$Package,
    [string]$RunPattern,
    [string]$GoTags,
    [string]$DataRoot = 'D:\stock-test-data',
    [double]$WarnCFreeGiB = 10,
    [double]$MinimumCFreeGiB = 5
)

$ErrorActionPreference = 'Stop'
$projectRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$dataRoot = [System.IO.Path]::GetFullPath($DataRoot)
if ([System.IO.Path]::GetPathRoot($dataRoot) -ine 'D:\') {
    throw "测试数据根目录必须位于 D 盘，当前为 $dataRoot"
}
if ($MinimumCFreeGiB -le 0 -or $WarnCFreeGiB -lt $MinimumCFreeGiB) {
    throw 'MinimumCFreeGiB 必须大于 0，且 WarnCFreeGiB 不得小于 MinimumCFreeGiB。'
}
if ([string]::IsNullOrWhiteSpace($Package) -and $Mode -eq 'go') {
    throw 'Go 模式必须通过 -Package 指定单个包或 ./...。广范围测试应在确认测试隔离后显式运行。'
}

$runId = (Get-Date -Format 'yyyyMMdd-HHmmssfff') + '-' + [guid]::NewGuid().ToString('N').Substring(0, 8)
$runRoot = Join-Path (Join-Path $dataRoot 'runs') $runId
$paths = [ordered]@{
    root = $runRoot
    temp = Join-Path $runRoot 'temp'
    goTemp = Join-Path $runRoot 'go-temp'
    data = Join-Path $runRoot 'data'
    webview = Join-Path $runRoot 'webview'
    bin = Join-Path $runRoot 'bin'
    logs = Join-Path $runRoot 'logs'
    reports = Join-Path $runRoot 'reports'
}

New-Item -ItemType Directory -Force -Path @($dataRoot, (Join-Path $dataRoot 'runs')) | Out-Null
foreach ($path in $paths.Values) {
    New-Item -ItemType Directory -Force -Path $path | Out-Null
}

function Assert-PathOnD([string]$Path, [string]$Label) {
    $fullPath = [System.IO.Path]::GetFullPath($Path)
    if ([System.IO.Path]::GetPathRoot($fullPath) -ine 'D:\') {
        throw "$Label 必须位于 D 盘，当前为 $fullPath"
    }

    $relative = $fullPath.Substring(3)
    $current = 'D:\'
    foreach ($segment in $relative.Split([System.IO.Path]::DirectorySeparatorChar, [System.StringSplitOptions]::RemoveEmptyEntries)) {
        $current = Join-Path $current $segment
        if (Test-Path -LiteralPath $current) {
            $item = Get-Item -LiteralPath $current -Force
            if (($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint) -ne 0) {
                $resolvedItem = $item.ResolveLinkTarget($true)
                if ($null -eq $resolvedItem) {
                    throw "$Label 包含无法解析的重解析点：$current"
                }
                $current = [System.IO.Path]::GetFullPath($resolvedItem.FullName)
                if ([System.IO.Path]::GetPathRoot($current) -ine 'D:\') {
                    throw "$Label 经重解析后不在 D 盘，拒绝写入：$current"
                }
            }
        }
    }
}

Assert-PathOnD $dataRoot '测试数据根目录'
foreach ($entry in $paths.GetEnumerator()) {
    Assert-PathOnD $entry.Value "运行目录 $($entry.Key)"
}

$environmentNames = @(
    'TEMP', 'TMP', 'GOTMPDIR', 'GO_STOCK_TEST_DATA_ROOT', 'GO_STOCK_TEST_RUN_DIR',
    'GO_STOCK_TEST_MODE', 'GO_STOCK_PROJECT_ROOT', 'GO_STOCK_ROOT_DIR',
    'GO_STOCK_WEBVIEW_USER_DATA_DIR', 'DESKTOP_SMOKE_OUTPUT'
)
$originalEnvironment = @{}
foreach ($name in $environmentNames) {
    $originalEnvironment[$name] = [System.Environment]::GetEnvironmentVariable($name, 'Process')
}

$exitCode = 1
$reportPath = Join-Path $paths.reports 'run.json'
$report = [ordered]@{
    runId = $runId
    mode = $Mode
    startedAt = (Get-Date).ToString('o')
    projectRoot = $projectRoot
    paths = $paths
    diskSpaceBeforeBytes = [ordered]@{
        C = [System.IO.DriveInfo]::new('C:\').AvailableFreeSpace
        D = [System.IO.DriveInfo]::new('D:\').AvailableFreeSpace
    }
    exitCode = $null
    completedAt = $null
}

try {
    $env:TEMP = $paths.temp
    $env:TMP = $paths.temp
    $env:GOTMPDIR = $paths.goTemp
    $env:GO_STOCK_TEST_DATA_ROOT = $dataRoot
    $env:GO_STOCK_TEST_RUN_DIR = $runRoot
    $env:GO_STOCK_TEST_MODE = '1'
    $env:GO_STOCK_PROJECT_ROOT = $projectRoot
    $env:GO_STOCK_ROOT_DIR = $runRoot
    $env:GO_STOCK_WEBVIEW_USER_DATA_DIR = $paths.webview
    $env:DESKTOP_SMOKE_OUTPUT = $paths.reports
    $cFreeGiB = [System.IO.DriveInfo]::new('C:\').AvailableFreeSpace / [math]::Pow(1024, 3)
    $report.cFreeSpaceWarningGiB = $WarnCFreeGiB
    $report.cFreeSpaceMinimumGiB = $MinimumCFreeGiB
    $report.cFreeSpaceAtStartGiB = [math]::Round($cFreeGiB, 2)
    if ($cFreeGiB -lt $MinimumCFreeGiB) {
        throw "C 盘剩余空间仅 $([math]::Round($cFreeGiB, 2)) GiB，低于停止阈值 $MinimumCFreeGiB GiB。"
    }
    if ($cFreeGiB -lt $WarnCFreeGiB) {
        Write-Warning "C 盘剩余空间为 $([math]::Round($cFreeGiB, 2)) GiB，低于预警阈值 $WarnCFreeGiB GiB。"
    }
    $report.effectiveEnvironment = [ordered]@{
        TEMP = $env:TEMP
        TMP = $env:TMP
        GOTMPDIR = $env:GOTMPDIR
        GO_STOCK_TEST_DATA_ROOT = $env:GO_STOCK_TEST_DATA_ROOT
        GO_STOCK_TEST_RUN_DIR = $env:GO_STOCK_TEST_RUN_DIR
        GO_STOCK_TEST_MODE = $env:GO_STOCK_TEST_MODE
        GO_STOCK_ROOT_DIR = $env:GO_STOCK_ROOT_DIR
        GO_STOCK_WEBVIEW_USER_DATA_DIR = $env:GO_STOCK_WEBVIEW_USER_DATA_DIR
    }

    foreach ($name in @('TEMP', 'TMP', 'GOTMPDIR', 'GO_STOCK_ROOT_DIR', 'GO_STOCK_WEBVIEW_USER_DATA_DIR', 'DESKTOP_SMOKE_OUTPUT')) {
        Assert-PathOnD ([System.Environment]::GetEnvironmentVariable($name, 'Process')) $name
    }

    if ($Mode -eq 'go') {
        $goPaths = @(& go env GOPATH GOMODCACHE GOCACHE)
        if ($LASTEXITCODE -ne 0) { throw '无法读取 Go 缓存路径。' }
        foreach ($path in $goPaths) { Assert-PathOnD $path 'Go 缓存路径' }
        $report.goPaths = $goPaths

        $goArguments = @('test', $Package, '-count=1')
        if (-not [string]::IsNullOrWhiteSpace($RunPattern)) {
            $goArguments += @('-run', $RunPattern)
        }
        if (-not [string]::IsNullOrWhiteSpace($GoTags)) {
            $goArguments += @('-tags', $GoTags)
        }
        Push-Location $projectRoot
        try { & go @goArguments; $exitCode = $LASTEXITCODE }
        finally { Pop-Location }
    }
    elseif ($Mode -eq 'build') {
        $goPaths = @(& go env GOPATH GOMODCACHE GOCACHE)
        if ($LASTEXITCODE -ne 0) { throw '无法读取 Go 缓存路径。' }
        foreach ($path in $goPaths) { Assert-PathOnD $path 'Go 缓存路径' }
        $report.goPaths = $goPaths
        $binaryPath = Join-Path $paths.bin 'go-stock-dev.exe'
        Push-Location $projectRoot
        try {
            & go build -tags dev -o $binaryPath .
            $exitCode = $LASTEXITCODE
            if ($exitCode -eq 0) { $report.binaryPath = $binaryPath }
        }
        finally { Pop-Location }
    }
    elseif ($Mode -eq 'install-wails') {
        $goPaths = @(& go env GOPATH GOMODCACHE GOCACHE)
        if ($LASTEXITCODE -ne 0) { throw '无法读取 Go 缓存路径。' }
        foreach ($path in $goPaths) { Assert-PathOnD $path 'Go 缓存路径' }
        $report.goPaths = $goPaths
        & go install github.com/wailsapp/wails/v2/cmd/wails@v2.15.0
        $exitCode = $LASTEXITCODE
        if ($exitCode -eq 0) {
            $wailsPath = Join-Path $goPaths[0] 'bin\wails.exe'
            Assert-PathOnD $wailsPath 'Installed Wails CLI'
            $report.toolPath = $wailsPath
        }
    }
    elseif ($Mode -eq 'wails') {
        $goPaths = @(& go env GOPATH GOMODCACHE GOCACHE)
        if ($LASTEXITCODE -ne 0) { throw '无法读取 Go 缓存路径。' }
        foreach ($path in $goPaths) { Assert-PathOnD $path 'Go 缓存路径' }
        $report.goPaths = $goPaths

        $npmCache = (& npm config get cache).Trim()
        if ($LASTEXITCODE -ne 0) { throw '无法读取 npm 缓存路径。' }
        Assert-PathOnD $npmCache 'npm 缓存路径'
        $report.npmCache = $npmCache

        Push-Location (Join-Path $projectRoot 'ai-assistant-web\frontend')
        try {
            & npm run build
            if ($LASTEXITCODE -ne 0) { throw 'AI 助手前端构建失败。' }
        }
        finally { Pop-Location }

        Push-Location (Join-Path $projectRoot 'frontend')
        try {
            & npm run build
            if ($LASTEXITCODE -ne 0) { throw '桌面前端构建失败。' }
        }
        finally { Pop-Location }

        $wailsCommand = Get-Command wails -ErrorAction SilentlyContinue
        $wailsPath = if ($wailsCommand) { $wailsCommand.Source } else { Join-Path $goPaths[0] 'bin\wails.exe' }
        if (-not (Test-Path -LiteralPath $wailsPath)) {
            throw "未找到 Wails CLI。请将 v2.15.0 安装到 $($goPaths[0])\bin，或添加到 PATH。"
        }
        Assert-PathOnD $wailsPath 'Wails CLI'

        $buildName = "go-stock-local-$runId.exe"
        $wailsArguments = @('build', '-m', '-nosyncgomod', '-skipbindings', '-skipembedcreate', '-s', '-platform', 'windows/amd64', '-o', $buildName)
        Push-Location $projectRoot
        try {
            & $wailsPath @wailsArguments
            $exitCode = $LASTEXITCODE
            if ($exitCode -eq 0) { $report.binaryPath = Join-Path (Join-Path $projectRoot 'build\bin') $buildName }
        }
        finally { Pop-Location }
    }
    elseif ($Mode -eq 'desktop') {
        $goPaths = @(& go env GOPATH GOMODCACHE GOCACHE)
        if ($LASTEXITCODE -ne 0) { throw '无法读取 Go 缓存路径。' }
        foreach ($path in $goPaths) { Assert-PathOnD $path 'Go 缓存路径' }
        $report.goPaths = $goPaths
        $binaryPath = Join-Path $paths.bin 'go-stock-dev.exe'
        Push-Location $projectRoot
        try {
            & go build -tags dev -o $binaryPath .
            if ($LASTEXITCODE -ne 0) {
                $exitCode = $LASTEXITCODE
            }
            else {
                $report.binaryPath = $binaryPath
                $process = Start-Process -FilePath $binaryPath -WorkingDirectory $projectRoot -PassThru -Wait
                $report.processId = $process.Id
                $exitCode = $process.ExitCode
            }
        }
        finally { Pop-Location }
    }
    elseif ($Mode -eq 'python') {
        Push-Location (Join-Path $projectRoot 'stock-research')
        try {
            & python -m unittest discover -s . -p 'test_*.py' -v
            $exitCode = $LASTEXITCODE
        }
        finally { Pop-Location }
    }
    elseif ($Mode -eq 'python-sandbox') {
        Push-Location (Join-Path $projectRoot 'sandbox')
        try {
            & python -m unittest discover -s . -p 'test_helper.py' -v
            $exitCode = $LASTEXITCODE
        }
        finally { Pop-Location }
    }
    elseif ($Mode -eq 'assistant-install') {
        $npmCache = (& npm config get cache).Trim()
        if ($LASTEXITCODE -ne 0) { throw '无法读取 npm 缓存路径。' }
        Assert-PathOnD $npmCache 'npm 缓存路径'
        $report.npmCache = $npmCache
        Push-Location (Join-Path $projectRoot 'ai-assistant-web\frontend')
        try { & npm install; $exitCode = $LASTEXITCODE }
        finally { Pop-Location }
    }
    elseif ($Mode -eq 'assistant-frontend') {
        $npmCache = (& npm config get cache).Trim()
        if ($LASTEXITCODE -ne 0) { throw '无法读取 npm 缓存路径。' }
        Assert-PathOnD $npmCache 'npm 缓存路径'
        $report.npmCache = $npmCache
        Push-Location (Join-Path $projectRoot 'ai-assistant-web\frontend')
        try { & npm run build; $exitCode = $LASTEXITCODE }
        finally { Pop-Location }
    }
    elseif ($Mode -eq 'frontend') {
        $npmCache = (& npm config get cache).Trim()
        if ($LASTEXITCODE -ne 0) { throw '无法读取 npm 缓存路径。' }
        Assert-PathOnD $npmCache 'npm 缓存路径'
        $report.npmCache = $npmCache
        Push-Location (Join-Path $projectRoot 'frontend')
        try { & npm run build; $exitCode = $LASTEXITCODE }
        finally { Pop-Location }
    }
}
catch {
    Write-Error $_
    $exitCode = 1
}
finally {
    $report.exitCode = $exitCode
    $report.completedAt = (Get-Date).ToString('o')
    $report.diskSpaceAfterBytes = [ordered]@{
        C = [System.IO.DriveInfo]::new('C:\').AvailableFreeSpace
        D = [System.IO.DriveInfo]::new('D:\').AvailableFreeSpace
    }
    $databaseFiles = Get-ChildItem -LiteralPath $paths.data -File -Recurse -Force -ErrorAction SilentlyContinue |
        Where-Object { $_.Name -match '\.db(?:$|-)' } |
        ForEach-Object {
            [ordered]@{
                path = $_.FullName
                bytes = $_.Length
            }
        }
    $report.databaseFiles = @($databaseFiles)
    $report | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $reportPath -Encoding utf8

    foreach ($name in $environmentNames) {
        $value = $originalEnvironment[$name]
        if ($null -eq $value) {
            Remove-Item "Env:$name" -ErrorAction SilentlyContinue
        }
        else {
            [System.Environment]::SetEnvironmentVariable($name, $value, 'Process')
        }
    }
}

Write-Host "运行记录：$reportPath"
exit $exitCode
