# Deferred prototype: not part of normal setup/build. See docs/script-analysis-roadmap.md.
# Run manually only when resuming script-analysis runtime validation.
$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path $PSScriptRoot -Parent
if (-not (Get-Command podman -ErrorAction SilentlyContinue)) { throw '请先安装 Podman 并准备 rootless Podman Machine，详见 docs/local-development.md。' }
& podman --connection go-stock-analysis info --format json
if ($LASTEXITCODE -ne 0) { throw 'Podman 尚未运行。' }
& podman --connection go-stock-analysis build --tag localhost/go-stock-analysis:1 --file (Join-Path $projectRoot 'sandbox\Containerfile') (Join-Path $projectRoot 'sandbox')
if ($LASTEXITCODE -ne 0) { throw '分析镜像构建失败。' }
& podman --connection go-stock-analysis image inspect localhost/go-stock-analysis:1 --format '{{.Id}}'
if ($LASTEXITCODE -ne 0) { throw '无法核验分析镜像。' }
