# Elevated PowerShell, with the Nix boot assets in installer/internal/installer/boot.
param([string]$OutputImage)
$ErrorActionPreference = 'Stop'
$dir = New-Item -ItemType Directory -Path (Join-Path "$env:SystemRoot\Temp" ([guid]::NewGuid()))
$image = Join-Path $dir.FullName 'install.vhd'
$script = Join-Path $dir.FullName 'create.txt'
$oldPath = $env:DISKTROVE_TEST_VHD
$oldAction = $env:DISKTROVE_TEST_ACTION

function Test-Operation([string]$Operation) {
    $env:DISKTROVE_TEST_ACTION = $Operation
    Write-Host "Testing $Operation"
    go -C installer test -tags 'bootassets,vhdtest' -v -count=1 -timeout 10m -run '^TestWindowsInstall$' ./internal/installer
    if ($LASTEXITCODE -ne 0) { throw "Windows $Operation failed" }
}

try {
    "create vdisk file=`"$image`" maximum=1024 type=fixed" | Set-Content $script -Encoding ascii
    diskpart /s $script
    if ($LASTEXITCODE -ne 0) { throw 'VHD creation failed' }
    $file = [IO.File]::OpenWrite($image)
    try {
        $marker = [Text.Encoding]::ASCII.GetBytes('disktrove-disposable-vhd')
        $file.Write($marker, 0, $marker.Length)
    } finally {
        $file.Dispose()
    }

    foreach ($action in 'install', 'update', 'verify') {
        Write-Host "Attaching test VHD for $action"
        $mounted = Mount-DiskImage -ImagePath $image -NoDriveLetter -PassThru
        try {
            $disk = $mounted | Get-Disk
            if ($null -eq $disk.Number -or $disk.Size -ne 1GB -or $disk.IsBoot -or $disk.IsSystem) {
                throw 'Unexpected test disk'
            }
            $env:DISKTROVE_TEST_VHD = "\\.\PhysicalDrive$($disk.Number)"
            if ($action -ne 'install') {
                $parts = @($disk | Get-Partition | Sort-Object Offset)
                $parts | Format-Table PartitionNumber, Type, Size, IsSystem, IsBoot, IsReadOnly, AccessPaths
                if ($parts.Count -ne 3) { throw 'Expected three partitions' }
                $data = $parts[2] | Get-Volume
                if ($data.FileSystemLabel -ne 'DTDATA' -or $data.FileSystem -ne 'exFAT') {
                    throw 'Missing exFAT data partition'
                }
                $sentinel = $data.Path + 'isos\preserve.txt'
                if ($action -eq 'verify') {
                    if ([IO.File]::ReadAllText($sentinel) -ne 'keep me') { throw 'Lost user data' }
                    continue
                }
                [IO.File]::WriteAllText($sentinel, 'keep me')
                $busy = [IO.File]::OpenRead($sentinel)
                try {
                    Test-Operation 'busy'
                } finally {
                    $busy.Dispose()
                }
            }
            Test-Operation $action
        } finally {
            Write-Host "Detaching test VHD after $action"
            Dismount-DiskImage -ImagePath $image
        }
    }
    if ($OutputImage) {
        # A fixed VHD consists of the raw disk followed by a 512-byte footer.
        $file = [IO.File]::OpenWrite($image)
        try {
            if ($file.Length -ne (1GB + 512)) { throw 'Unexpected fixed VHD length' }
            $file.SetLength(1GB)
        } finally {
            $file.Dispose()
        }
        [IO.File]::Copy($image, $OutputImage)
    }
} finally {
    $env:DISKTROVE_TEST_VHD = $oldPath
    $env:DISKTROVE_TEST_ACTION = $oldAction
    Remove-Item -LiteralPath $script, $image -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $dir.FullName
}
