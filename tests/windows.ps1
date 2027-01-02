# Run from the repository root in an elevated PowerShell session.
$ErrorActionPreference = 'Stop'
$dir = New-Item -ItemType Directory -Path (Join-Path "$env:SystemRoot\Temp" ([guid]::NewGuid()))
$image = Join-Path $dir.FullName 'probe.vhd'
$script = Join-Path $dir.FullName 'create.txt'
$previous = $env:DISKTROVE_TEST_DISK
$previousSystem = $env:DISKTROVE_TEST_SYSTEM_DISK
try {
    "create vdisk file=`"$image`" maximum=64 type=fixed" | Set-Content $script -Encoding ascii
    diskpart /s $script
    if ($LASTEXITCODE -ne 0) { throw 'VHD creation failed' }

    # A fixed VHD stores sector zero at file offset zero, before its footer.
    $file = [IO.File]::OpenWrite($image)
    try {
        $marker = [Text.Encoding]::ASCII.GetBytes('disktrove-vhd-test')
        $file.Write($marker, 0, $marker.Length)
    } finally {
        $file.Dispose()
    }

    $mounted = Mount-DiskImage -ImagePath $image -Access ReadOnly -NoDriveLetter -PassThru
    try {
        $disk = $mounted | Get-Disk
        if ($null -eq $disk.Number -or !$disk.IsReadOnly -or $disk.Size -ne 64MB) {
            throw 'Unexpected test disk'
        }
        $env:DISKTROVE_TEST_DISK = $disk.Number
        $env:DISKTROVE_TEST_SYSTEM_DISK = (Get-Partition -DriveLetter $env:SystemDrive[0]).DiskNumber
        $disk | Format-List Number, OperationalStatus, IsOffline, IsReadOnly, BusType
        go -C installer test -v -count=1 ./internal/disk
        if ($LASTEXITCODE -ne 0) { throw 'Windows disk probe failed' }
    } finally {
        Dismount-DiskImage -ImagePath $image
    }
} finally {
    $env:DISKTROVE_TEST_DISK = $previous
    $env:DISKTROVE_TEST_SYSTEM_DISK = $previousSystem
    Remove-Item -LiteralPath $script, $image -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $dir.FullName
}
