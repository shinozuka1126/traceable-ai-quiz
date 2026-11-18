# 任务 1.4 本机初始化：只在 .env 不存在时创建，绝不覆盖既有配置。
# 生成随机数据库与管理员口令；真实网关密钥仍由使用者手工填写。
# 五服务部署需手工把 DATABASE_URL 的主机设为 mysql，见 .env.example 注释。
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$envPath = Join-Path $root '.env'
$template = Join-Path $root '.env.example'
if (Test-Path $envPath) {
  Write-Host '.env 已存在，未覆盖。请手工核对 DATABASE_URL / ADMIN_PASSWORD。'
  exit 0
}
function New-Secret([int]$bytes) {
  $buffer = New-Object byte[] $bytes
  $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
  $rng.GetBytes($buffer)
  $rng.Dispose()
  return -join ($buffer | ForEach-Object { $_.ToString('x2') })
}
$dbPassword = New-Secret 18
$dbRootPassword = New-Secret 18
$adminPassword = New-Secret 18
$content = Get-Content $template -Raw -Encoding UTF8
$content = $content -replace '(?m)^DB_PASSWORD=.*$', "DB_PASSWORD=$dbPassword"
$content = $content -replace '(?m)^DB_ROOT_PASSWORD=.*$', "DB_ROOT_PASSWORD=$dbRootPassword"
$content = $content -replace '(?m)^ADMIN_PASSWORD=.*$', "ADMIN_PASSWORD=$adminPassword"
[System.IO.File]::WriteAllText($envPath, $content, (New-Object System.Text.UTF8Encoding($false)))
Write-Host ".env 已创建。管理员账号：admin；口令见 .env 的 ADMIN_PASSWORD。"
Write-Host '未写入 DATABASE_URL；本机容器验收时按 .env.example 注释手工填写。'
