# Query MSFT_Disk and MSFT_Partition in one process. Do not select by drive
# letter: an EFI partition may have only a volume GUID, or no mount point.
$ErrorActionPreference = 'Stop'
$env:PSModulePath = "$PSHOME\Modules"
$disk = Get-Disk -Number $number
if ($disk.Number -ne $number -or $disk.IsBoot -ne $false -or $disk.IsSystem -ne $false -or
    $disk.IsOffline -ne $false -or $disk.IsReadOnly -ne $false -or $disk.IsClustered -ne $false) {
    throw 'Refusing a boot, system, offline, read-only or clustered disk'
}
$parts = @()
if ($disk.NumberOfPartitions -gt 0) {
    $parts = @(Get-Partition -DiskNumber $number | Sort-Object Offset | ForEach-Object {
        # Windows returns null for IsReadOnly on BIOS boot and EFI partitions.
        $firmware = $_.GptType -in @(
            '{21686148-6449-6e6f-744e-656564454649}',
            '{c12a7328-f81f-11d2-ba4b-00a0c93ec93b}'
        )
        $writable = $_.IsReadOnly -eq $false -or ($firmware -and $null -eq $_.IsReadOnly)
        if ($_.IsBoot -ne $false -or $_.IsSystem -ne $false -or !$writable) {
            throw "Refusing partition $($_.PartitionNumber): boot=$($_.IsBoot) system=$($_.IsSystem) read-only=$($_.IsReadOnly) type=$($_.GptType)"
        }
        $paths = @($_.AccessPaths | Where-Object { $_ -like '\\?\Volume{*}\' })
        if ($paths.Count -gt 1 -or ($_.AccessPaths.Count -gt 0 -and $paths.Count -eq 0)) {
            throw 'Cannot identify volume by GUID'
        }
        [pscustomobject]@{ Start = $_.Offset; Size = $_.Size; Volume = $paths[0] }
    })
}
if ($parts.Count -ne $disk.NumberOfPartitions) { throw 'Incomplete partition list' }
ConvertTo-Json -Compress -Depth 3 -InputObject @{ Size = $disk.Size; Parts = $parts }
