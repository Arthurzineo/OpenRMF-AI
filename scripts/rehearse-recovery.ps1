#requires -Version 7.4
# Uses no host data, mounted volumes, ports, persistent credentials or existing DB.
[CmdletBinding()]
param()
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Split-Path -Parent $PSScriptRoot
$image = docker build --quiet -f "$PSScriptRoot/recovery.Dockerfile" "$root/backend"
if ($image -notmatch '^sha256:[0-9a-f]{64}$') { throw 'No unambiguous image ID' }
$instance = docker run --rm -d --network none --tmpfs /var/lib/postgresql/data:rw,size=384m --tmpfs /tmp:rw,size=128m -e POSTGRES_PASSWORD_FILE=/proc/sys/kernel/random/uuid $image -c listen_addresses=
if ($instance -notmatch '^[0-9a-f]{64}$') { throw 'No unambiguous test container ID' }

function Connection([string]$db) {
    "DATABASE_URL=postgres://postgres@/${db}?host=/var/run/postgresql&sslmode=disable"
}
function Check([string]$db, [string]$base) {
    docker exec -u postgres -w "/tmp/$base" -e (Connection $db) -e UPLOAD_DIR=uploads $instance recoverycheck
}
function Assert-Rejected([string]$base) {
    $PSNativeCommandUseErrorActionPreference = $false
    $result = Check restored $base 2>&1
    if ($LASTEXITCODE -ne 1 -or "$result" -notmatch 'Recovery verification failed') {
        throw "Expected a verification failure in $base"
    }
}
try {
    # Wait for the final postgres process, not the transient initialization server.
    $ready = $false
    for ($n=0; $n -lt 60; $n++) {
        $processName = docker exec $instance cat /proc/1/comm
        if ($processName -eq 'postgres') {
            $ready = $true
            break
        }
        Start-Sleep 1
    }
    if (!$ready) { throw 'Disposable PostgreSQL did not initialize' }
    Start-Sleep 1
    docker exec -u postgres $instance createdb source_db
    docker exec -u postgres $instance createdb restored
    $oldJWT = $env:JWT_SECRET
    try {
        $env:JWT_SECRET = [Convert]::ToBase64String([Security.Cryptography.RandomNumberGenerator]::GetBytes(48))
        docker exec -u postgres -e JWT_SECRET -e (Connection source_db) $instance migrate -path /migrations up
    } finally { $env:JWT_SECRET = $oldJWT }

    $org = [guid]::NewGuid().ToString()
    $project = [guid]::NewGuid().ToString()
    $evidence = [guid]::NewGuid().ToString()
    $actor = [guid]::NewGuid().ToString()
    $rel = "uploads/$org/$evidence.txt"
    docker exec -u postgres $instance mkdir -p "/tmp/source/uploads/$org" /tmp/restored /tmp/empty/uploads /tmp/altered
    # Use COPY for a deterministic synthetic text attachment, including the newline.
    @"
BEGIN;
INSERT INTO organizations(id,name) VALUES ('$org','Synthetic recovery tenant');
INSERT INTO users(id,name,email,password_hash) VALUES ('$actor','Review','review@example.test','disabled');
INSERT INTO organization_members(organization_id,user_id,role) VALUES ('$org','$actor','admin');
INSERT INTO ai_projects(id,organization_id,name,status,ai_type) VALUES ('$project','$org','Test assistant','draft','rag');
INSERT INTO project_reviews(organization_id,project_id,actor_id,kind,details,snapshot)
 VALUES ('$org','$project','$actor','test','{}','synthetic');
COPY (SELECT 'test-data') TO '/tmp/source/$rel';
INSERT INTO evidences(id,organization_id,related_entity_type,related_entity_id,evidence_type,review_status,uploaded_by,file_path,file_size_bytes)
 VALUES ('$evidence','$org','project','$project','document','pending','$actor','$rel',10);
COMMIT;
"@ | docker exec -i -u postgres $instance psql -X -q -v ON_ERROR_STOP=1 -d source_db
    $before = Check source_db source
    if ($before -notmatch 'organizations=1 projects=1 events=1 attachments=1 sha256=[0-9a-f]{64}$') { throw 'Incomplete synthetic fixture' }
    docker exec -u postgres $instance pg_dump -Fc -f /tmp/database.dump source_db
    docker exec -u postgres $instance tar -C /tmp/source -cf /tmp/uploads.tar uploads
    docker exec -u postgres $instance pg_restore --no-owner --exit-on-error --single-transaction -d restored /tmp/database.dump
    docker exec -u postgres $instance tar -C /tmp/restored -xf /tmp/uploads.tar
    $after = Check restored restored
    if ($before -cne $after) { throw 'Restore mismatch' }
    Write-Output "Matching restore: $after"
    Assert-Rejected empty
    docker exec -u postgres $instance tar -C /tmp/altered -xf /tmp/uploads.tar
    docker exec -u postgres $instance psql -X -q -v ON_ERROR_STOP=1 -d restored -c "COPY (SELECT 'edit-data') TO '/tmp/altered/$rel'"
    $changed = Check restored altered
    if (!$changed -or $changed -ceq $before) { throw 'Same-size alteration not detected' }
    Write-Output 'Missing file rejected; equal-length alteration changed the digest.'
} finally {
    # Only the fresh container whose ID was returned above can be stopped.
    docker stop --time 10 $instance | Out-Null
}
