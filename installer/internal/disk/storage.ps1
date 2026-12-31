# Query MSFT_Disk and MSFT_Partition in one process. Do not select by drive
# letter: an EFI partition may have only a volume GUID, or no mount point.
$ErrorActionPreference = 'Stop'
$disk = Get-Disk -Number $number
if ($disk.Number -ne $number -or $disk.IsBoot -ne $false -or $disk.IsSystem -ne $false -or
    $disk.IsOffline -ne $false -or $disk.IsReadOnly -ne $false -or $disk.IsClustered -ne $false) {
    throw 'Refusing a boot, system, offline, read-only or clustered disk'
}
$parts = @()
if ($disk.NumberOfPartitions -gt 0) {
    $parts = @(Get-Partition -DiskNumber $number | Sort-Object Offset | ForEach-Object {
        if ($_.IsBoot -ne $false -or $_.IsSystem -ne $false -or $_.IsReadOnly -ne $false) {
            throw 'Refusing a boot, system or read-only partition'
        }
        $paths = @($_.AccessPaths | Where-Object { $_ -like '\\?\Volume{*}\' })
        if ($paths.Count -gt 1) { throw 'Ambiguous volume identity' }
        [pscustomobject]@{ Start = $_.Offset; Size = $_.Size; Volume = $paths[0] }
    })
}
if ($parts.Count -ne $disk.NumberOfPartitions) { throw 'Incomplete partition list' }
ConvertTo-Json -Compress -Depth 3 -InputObject @{ Size = $disk.Size; Parts = $parts }
