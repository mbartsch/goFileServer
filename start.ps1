# Starts ncclone on http://localhost:8080 with admin / 1234567890 (the admin is only created when the database has no users).
Set-Location $PSScriptRoot
$env:NCCLONE_BASE_URL = "http://localhost:8080"
$env:NCCLONE_ADMIN_USER = "admin"
$env:NCCLONE_ADMIN_PASSWORD = "1234567890"
go run ./cmd/ncclone
