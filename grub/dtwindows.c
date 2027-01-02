// SPDX-License-Identifier: GPL-3.0-or-later
// EFI wimboot enumerates a flat directory on its loaded image's device.
// Provide just the read-only EFI file operations used by pinned wimboot.
#include <grub/command.h>
#include <grub/dl.h>
#include <grub/efi/efi.h>
#include <grub/file.h>
#include <grub/mm.h>

GRUB_MOD_LICENSE ("GPLv3+");

typedef grub_efi_status_t status_t;
typedef grub_efi_char16_t wide_t;
typedef grub_uint64_t u64;
struct file;
struct filesystem {
  u64 revision;
  status_t (__grub_efi_api *open_volume) (struct filesystem *, struct file **);
};

// EFI_FILE_PROTOCOL revision 1 followed by our in-memory file state.
struct file {
  u64 revision;
  status_t (__grub_efi_api *open) (struct file *, struct file **, wide_t *, u64, u64);
  void *close, *delete_file;
  status_t (__grub_efi_api *read) (struct file *, grub_size_t *, void *);
  void *write, *get_position;
  status_t (__grub_efi_api *seek) (struct file *, u64);
  void *get_info, *set_info, *flush;
  const char *name, *path;
  void *data;
  grub_size_t size, pos;
};

struct file_info {
  u64 size, length, physical;
  grub_efi_time_t times[3];
  u64 attributes;
  wide_t name[32];
};

static struct file files[] = {
  { .name = "BCD", .path = "(loop)/efi/microsoft/boot/bcd" },
  { .name = "boot.sdi", .path = "(loop)/boot/boot.sdi" },
  { .name = "bootx64.efi", .path = "(loop)/efi/boot/bootx64.efi" },
  { .name = "boot.wim", .path = "(loop)/sources/boot.wim" },
  { .name = "winpeshl.ini", .path = "(memdisk)/winpeshl.ini" },
  { .name = "dtsetup.exe", .path = "(memdisk)/dtsetup.exe" },
  { .name = "dtsource.txt" }
};
static struct file root;
static grub_command_t command;
static grub_guid_t fs_guid = GRUB_EFI_SIMPLE_FILE_SYSTEM_PROTOCOL_GUID;

static status_t __grub_efi_api
seek_file (struct file *file, u64 offset)
{
  if (offset > file->size)
    return GRUB_EFI_INVALID_PARAMETER;
  file->pos = offset;
  return GRUB_EFI_SUCCESS;
}

static status_t __grub_efi_api
read_file (struct file *file, grub_size_t *size, void *buffer)
{
  if (*size > file->size - file->pos)
    *size = file->size - file->pos;
  grub_memcpy (buffer, (char *) file->data + file->pos, *size);
  file->pos += *size;
  return GRUB_EFI_SUCCESS;
}

static status_t __grub_efi_api
read_dir (struct file *dir, grub_size_t *size, void *buffer)
{
  struct file_info *info = buffer;
  struct file *file;
  grub_size_t i;
  if (dir->pos == ARRAY_SIZE (files)) {
    *size = 0;
    return GRUB_EFI_SUCCESS;
  }
  if (*size < sizeof (*info)) {
    *size = sizeof (*info);
    return GRUB_EFI_BUFFER_TOO_SMALL;
  }
  file = &files[dir->pos++];
  grub_memset (info, 0, sizeof (*info));
  info->size = *size = sizeof (*info);
  info->length = info->physical = file->size;
  for (i = 0; file->name[i]; i++)
    info->name[i] = file->name[i];
  return GRUB_EFI_SUCCESS;
}

static status_t __grub_efi_api
open_file (struct file *dir, struct file **out, wide_t *name, u64 mode, u64 attr)
{
  grub_size_t i;
  struct file *file;
  (void) attr;
  if (!dir->pos || mode != 1)
    return GRUB_EFI_UNSUPPORTED;
  // wimboot opens each entry immediately after reading it.
  file = &files[dir->pos - 1];
  for (i = 0; file->name[i] && file->name[i] == name[i]; i++);
  if (file->name[i] || name[i])
    return GRUB_EFI_NOT_FOUND;
  file->revision = 0x10000;
  file->pos = 0;
  file->read = read_file;
  file->seek = seek_file;
  *out = file;
  return GRUB_EFI_SUCCESS;
}

static status_t __grub_efi_api
open_volume (struct filesystem *fs, struct file **out)
{
  (void) fs;
  root.revision = 0x10000;
  root.open = open_file;
  root.read = read_dir;
  root.pos = 0;
  *out = &root;
  return GRUB_EFI_SUCCESS;
}

static struct filesystem volume = { 0x10000, open_volume };

static grub_err_t
load_file (struct file *file)
{
  grub_file_t input = grub_file_open (file->path, GRUB_FILE_TYPE_EFI_CHAINLOADED_IMAGE);
  if (!input)
    return grub_errno;
  file->size = grub_file_size (input);
  if (!file->size || file->size > GRUB_UINT_MAX)
    grub_error (GRUB_ERR_BAD_FILE_TYPE, "Invalid size: %s", file->path);
  else {
    file->data = grub_efi_allocate_any_pages ((file->size + 4095) / 4096);
    if (!file->data)
      grub_error (GRUB_ERR_OUT_OF_MEMORY, "Cannot allocate %s", file->path);
    else if (grub_file_read (input, file->data, file->size) != (grub_ssize_t) file->size)
      grub_error (GRUB_ERR_READ_ERROR, "Cannot read %s", file->path);
  }
  grub_file_close (input);
  return grub_errno;
}

static void
release_file (struct file *file)
{
  if (file->data)
    grub_efi_free_pages ((grub_addr_t) file->data, (file->size + 4095) / 4096);
  file->data = 0;
}

static grub_err_t
run_windows (grub_command_t cmd, int argc, char **argv)
{
  struct file loader = { .path = "(memdisk)/wimboot.efi" };
  struct file *source = &files[ARRAY_SIZE (files) - 1];
  grub_efi_boot_services_t *bs = grub_efi_system_table->boot_services;
  grub_efi_handle_t device = 0, image = 0;
  grub_efi_loaded_image_t *loaded;
  grub_size_t i;
  status_t status;
  static wide_t options[] = { 'g', 'u', 'i', ' ', 'r', 'a', 'w', 'b', 'c', 'd', 0 };
  (void) cmd;
  if (argc != 2)
    return grub_error (GRUB_ERR_BAD_ARGUMENT, "Expected PARTUUID ISO");
  source->data = grub_xasprintf ("%s\n%s\n", argv[0], argv[1]);
  if (!source->data)
    return grub_errno;
  source->size = grub_strlen (source->data);
  for (i = 0; &files[i] != source; i++) {
    grub_printf ("Loading %s\n", files[i].name);
    if (load_file (&files[i]))
      goto out;
  }
  if (load_file (&loader))
    goto out;
  status = grub_efi_load_image (0, grub_efi_image_handle, 0, loader.data, loader.size, &image);
  if (status != GRUB_EFI_SUCCESS) {
    grub_error (GRUB_ERR_BAD_OS, "Cannot load wimboot: %lx", (unsigned long) status);
    goto out;
  }
  loaded = grub_efi_get_loaded_image (image);
  if (!loaded || bs->install_protocol_interface (&device, &fs_guid, GRUB_EFI_NATIVE_INTERFACE, &volume)) {
    grub_efi_unload_image (image);
    grub_error (GRUB_ERR_BAD_OS, "Cannot expose WinPE files");
    goto out;
  }
  loaded->device_handle = device;
  loaded->load_options = options;
  loaded->load_options_size = sizeof (options);
  grub_printf ("Starting wimboot\n");
  status = grub_efi_start_image (image, 0, 0);
  bs->uninstall_protocol_interface (device, &fs_guid, &volume);
  grub_error (GRUB_ERR_BAD_OS, "wimboot returned: %lx", (unsigned long) status);
out:
  release_file (&loader);
  for (i = 0; &files[i] != source; i++)
    release_file (&files[i]);
  grub_free (source->data);
  source->data = 0;
  return grub_errno;
}

GRUB_MOD_INIT (dtwindows)
{
  command = grub_register_command ("dtwindows", run_windows, "PARTUUID ISO", "Start Windows PE.");
}
GRUB_MOD_FINI (dtwindows)
{
  grub_unregister_command (command);
}
