// SPDX-License-Identifier: GPL-3.0-or-later
// Runs inside Windows PE. Mount only the ISO selected on the boot partition.
#define _WIN32_WINNT 0x0602
#define INITGUID
#include <windows.h>
#include <virtdisk.h>
#include <stdio.h>
#include <string.h>
#include <wchar.h>

static int fail(const char *message, DWORD code)
{
    printf("Multiboot: %s (code %lu). Press Enter to exit.\n", message, code);
    getchar();
    return 1;
}

static int matches_partition(char letter, const char *uuid)
{
    char path[] = "\\\\.\\?:";
    path[4] = letter;
    HANDLE volume = CreateFileA(path, 0, FILE_SHARE_READ | FILE_SHARE_WRITE,
                                NULL, OPEN_EXISTING, 0, NULL);
    if (volume == INVALID_HANDLE_VALUE)
        return 0;
    PARTITION_INFORMATION_EX info;
    DWORD bytes;
    BOOL ok = DeviceIoControl(volume, IOCTL_DISK_GET_PARTITION_INFO_EX,
                              NULL, 0, &info, sizeof(info), &bytes, NULL);
    CloseHandle(volume);
    if (!ok || info.PartitionStyle != PARTITION_STYLE_GPT)
        return 0;
    WCHAR guid[39];
    char text[39];
    if (!StringFromGUID2(&info.Gpt.PartitionId, guid, 39) ||
        !WideCharToMultiByte(CP_UTF8, 0, guid, -1, text, sizeof(text), NULL, NULL))
        return 0;
    text[37] = 0;
    return _stricmp(text + 1, uuid) == 0;
}

static DWORD mount_iso(const WCHAR *path, HANDLE *disk)
{
    VIRTUAL_STORAGE_TYPE type = { VIRTUAL_STORAGE_TYPE_DEVICE_ISO,
                                  VIRTUAL_STORAGE_TYPE_VENDOR_MICROSOFT };
    OPEN_VIRTUAL_DISK_PARAMETERS open = { .Version = OPEN_VIRTUAL_DISK_VERSION_1 };
    DWORD status = OpenVirtualDisk(&type, path, VIRTUAL_DISK_ACCESS_READ,
                                   OPEN_VIRTUAL_DISK_FLAG_NONE, &open, disk);
    if (status != ERROR_SUCCESS)
        return status;
    ATTACH_VIRTUAL_DISK_PARAMETERS attach = { .Version = ATTACH_VIRTUAL_DISK_VERSION_1 };
    return AttachVirtualDisk(*disk, NULL, ATTACH_VIRTUAL_DISK_FLAG_READ_ONLY,
                             0, &attach, NULL);
}

// Match the CD device returned by AttachVirtualDisk. A different optical
// drive might appear while plug-and-play is still enumerating devices.
static BOOL is_mounted_iso(char drive, const WCHAR *physical)
{
    WCHAR name[] = L"?:";
    WCHAR target[MAX_PATH];
    name[0] = drive;
    if (!QueryDosDeviceW(name, target, MAX_PATH))
        return FALSE;
    const WCHAR *device = wcsrchr(target, L'\\');
    const WCHAR *expected = wcsrchr(physical, L'\\');
    return device && expected && _wcsicmp(device, expected) == 0;
}

static int run_setup(char drive)
{
    char path[] = "?:\\sources\\install.wim";
    path[0] = drive;
    if (GetFileAttributesA(path) == INVALID_FILE_ATTRIBUTES) {
        snprintf(path, sizeof(path), "%c:\\sources\\install.esd", drive);
        if (GetFileAttributesA(path) == INVALID_FILE_ATTRIBUTES)
            return fail("Missing install.wim or install.esd", GetLastError());
    }
    printf("Multiboot: found %s\n", path);
    char setup[] = "?:\\setup.exe";
    setup[0] = drive;
    STARTUPINFOA startup = { .cb = sizeof(startup) };
    PROCESS_INFORMATION process;
    if (!CreateProcessA(setup, NULL, NULL, NULL, FALSE, 0, NULL, NULL, &startup, &process))
        return fail("Cannot launch Windows Setup", GetLastError());
    CloseHandle(process.hThread);
    WaitForSingleObject(process.hProcess, INFINITE);
    DWORD code = 1;
    GetExitCodeProcess(process.hProcess, &code);
    CloseHandle(process.hProcess);
    return (int)code;
}

int main(void)
{
    char uuid[40], iso[MAX_PATH];
    FILE *source = fopen("X:\\Windows\\System32\\mbsource.txt", "r");
    if (!source || !fgets(uuid, sizeof(uuid), source) || !fgets(iso, sizeof(iso), source))
        return fail("Cannot read boot selection", 0);
    fclose(source);
    uuid[strcspn(uuid, "\r\n")] = 0;
    iso[strcspn(iso, "\r\n")] = 0;
    if (strlen(uuid) != 36 || strncmp(iso, "/isos/", 6) || strlen(iso) > MAX_PATH - 3)
        return fail("Invalid boot selection", 0);
    for (char *p = iso; *p; ++p)
        if (*p == '/') *p = '\\';
    printf("Multiboot: locating %s\n", iso);
    char letter = 0;
    for (int attempt = 0; attempt < 30 && !letter; ++attempt) {
        DWORD drives = GetLogicalDrives();
        for (char d = 'A'; d <= 'Z'; ++d) {
            if ((drives & (1UL << (d - 'A'))) && matches_partition(d, uuid)) {
                if (letter)
                    return fail("Duplicate USB partition UUID", 0);
                letter = d;
            }
        }
        if (!letter) Sleep(1000);
    }
    if (!letter)
        return fail("USB data partition not found", 0);
    WCHAR path[MAX_PATH] = {letter, ':'};
    if (!MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, iso, -1, path + 2, MAX_PATH - 2))
        return fail("Invalid ISO path", GetLastError());
    HANDLE disk = NULL;
    DWORD status = mount_iso(path, &disk);
    if (status != ERROR_SUCCESS)
        return fail("Cannot mount ISO read-only", status);
    WCHAR physical[MAX_PATH];
    ULONG length = sizeof(physical);
    status = GetVirtualDiskPhysicalPath(disk, &length, physical);
    if (status != ERROR_SUCCESS)
        return fail("Cannot identify mounted ISO", status);
    printf("Multiboot: mounted %ls read-only\n", physical);
    for (int i = 0; i < 30; ++i) {
        DWORD drives = GetLogicalDrives();
        for (char d = 'A'; d <= 'Z'; ++d) {
            char root[] = "?:\\";
            root[0] = d;
            if ((drives & (1UL << (d - 'A'))) && GetDriveTypeA(root) == DRIVE_CDROM &&
                is_mounted_iso(d, physical))
                return run_setup(d);
        }
        Sleep(1000);
    }
    return fail("Mounted ISO has no drive letter", 0);
}
