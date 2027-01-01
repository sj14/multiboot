// SPDX-License-Identifier: GPL-3.0-or-later
// Expose exFAT extents as a read-only DVD until ExitBootServices.
#include <grub/command.h>
#include <grub/efi/efi.h>
#include <grub/efi/disk.h>
#include <grub/linux.h>
#include <grub/misc.h>
#include <grub/mm.h>
#include <grub/procfs.h>
#include <grub/safemath.h>
#include "mbmap.h"

typedef grub_efi_status_t status_t;
typedef grub_efi_block_io_t block_io;
typedef grub_efi_device_path_t node;

struct extent
{
  grub_uint64_t logical, physical;
};

static struct extent *runs;
static grub_size_t count;
static block_io *source;
static grub_uint32_t source_id;
static grub_efi_handle_t device;
static grub_guid_t block_guid = GRUB_EFI_BLOCK_IO_GUID;
static grub_guid_t path_guid = GRUB_EFI_DEVICE_PATH_GUID;
static grub_guid_t fs_guid = GRUB_EFI_SIMPLE_FILE_SYSTEM_PROTOCOL_GUID;
static grub_efi_block_io_media_t media = {
  .media_id = 1, .removable_media = 1, .media_present = 1,
  .read_only = 1, .block_size = 2048
};

// Only the explicit Linux mode subscribes to initrd provider events.
static grub_guid_t lf_guid = GRUB_EFI_LOAD_FILE2_PROTOCOL_GUID;
static grub_guid_t linux_guid = LINUX_EFI_INITRD_MEDIA_GUID;
static void *registration;
static grub_efi_event_t event;
static grub_efi_load_file2_t original;
static grub_efi_load_file2_t *provider;
static grub_efi_handle_t provider_handle;
static char *extra;
static grub_size_t length;
static char *arguments;

static char *
get_args (grub_size_t *size)
{
  *size = grub_strlen (arguments);
  return grub_strdup (arguments);
}

static char *
get_runs (grub_size_t *size)
{
  // Two 64-bit decimal values, space, newline and NUL per extent.
  char *text = grub_calloc (count, 43);
  if (!text)
    return 0;
  *size = 0;
  for (grub_size_t i = 0; i < count; i++)
    {
      grub_uint64_t end = i + 1 < count ? runs[i + 1].logical : (media.last_block + 1) * 4;
      *size += grub_snprintf (text + *size, 43, "%llu %llu\n",
                              (unsigned long long) runs[i].physical,
                              (unsigned long long) (end - runs[i].logical));
    }
  return text;
}

static grub_err_t
prepare_initrd (int argc, char **argv)
{
  struct grub_procfs_entry args = { .name = "dvd.args", .get_contents = get_args };
  struct grub_procfs_entry map = { .name = "dvd.map", .get_contents = get_runs };
  struct grub_linux_initrd_context ctx = { 0 };
  char *files[] = {
    "(memdisk)/multiboot.cpio", "(memdisk)/dvd.cpio",
    "newc:multiboot/map:(proc)/dvd.map", "newc:multiboot/args:(proc)/dvd.args",
    argc == 4 ? argv[3] : 0
  };
  arguments = grub_xasprintf ("mb.part=%s mb.iso=%s\n", argv[1], argv[2]);
  if (!arguments)
    return grub_errno;
  grub_procfs_register (args.name, &args);
  grub_procfs_register (map.name, &map);
  grub_err_t err = grub_initrd_init (argc == 4 ? 5 : 4, files, &ctx);
  if (!err)
    {
      length = grub_get_initrd_size (&ctx);
      extra = grub_zalloc (length);
      err = extra ? grub_initrd_load (&ctx, extra) : grub_errno;
      grub_initrd_close (&ctx);
    }
  grub_procfs_unregister (&map);
  grub_procfs_unregister (&args);
  grub_free (arguments);
  arguments = 0;
  return err;
}

static status_t __grub_efi_api
extend (grub_efi_load_file2_t *self, node *dp, grub_efi_boolean_t policy,
        grub_efi_uintn_t *size, void *buf)
{
  if (!size || self != provider || !extra)
    return GRUB_EFI_INVALID_PARAMETER;
  grub_efi_uintn_t original_size = 0;
  status_t s = original.load_file (self, dp, policy, &original_size, 0);
  if (s != GRUB_EFI_BUFFER_TOO_SMALL)
    return s;
  grub_size_t available = *size, offset;
  if (grub_add (original_size, 3, &offset))
    return GRUB_EFI_OUT_OF_RESOURCES;
  offset &= ~3UL;
  if (grub_add (offset, length, size))
    return GRUB_EFI_OUT_OF_RESOURCES;
  if (!buf || available < *size)
    return GRUB_EFI_BUFFER_TOO_SMALL;
  // Older GRUB versions require the exact size they reported.
  grub_efi_uintn_t actual = original_size;
  s = original.load_file (self, dp, policy, &actual, buf);
  if (s)
    return s;
  if (actual != original_size)
    return GRUB_EFI_LOAD_ERROR;
  grub_memset ((char *) buf + original_size, 0, offset - original_size);
  grub_memcpy ((char *) buf + offset, extra, length);
  self->load_file = original.load_file;
  provider = 0;
  return GRUB_EFI_SUCCESS;
}

// A loader may unregister and free its interface before returning to us.
static void
restore_provider (void)
{
  grub_efi_boot_services_t *bs = grub_efi_system_table->boot_services;
  void *current = 0;
  if (provider && !bs->handle_protocol (provider_handle, &lf_guid, &current)
      && current == provider && provider->load_file == extend)
    provider->load_file = original.load_file;
  provider = 0;
  provider_handle = 0;
}

static void __grub_efi_api
observe (grub_efi_event_t e, void *context)
{
  grub_efi_handle_t h;
  grub_efi_uintn_t n = sizeof (h);
  grub_efi_boot_services_t *bs = grub_efi_system_table->boot_services;
  (void) e;
  (void) context;
  while (!bs->locate_handle (GRUB_EFI_BY_REGISTER_NOTIFY, 0, registration, &n, &h))
    {
      node *dp = grub_efi_get_device_path (h);
      if (!dp || dp->type != GRUB_EFI_MEDIA_DEVICE_PATH_TYPE ||
          dp->subtype != GRUB_EFI_VENDOR_MEDIA_DEVICE_PATH_SUBTYPE ||
          dp->length != 20 || grub_memcmp (dp + 1, &linux_guid, 16) ||
          !GRUB_EFI_END_ENTIRE_DEVICE_PATH (GRUB_EFI_NEXT_DEVICE_PATH (dp)))
        continue;
      void *interface = 0;
      if (bs->handle_protocol (h, &lf_guid, &interface))
        continue;
      grub_efi_load_file2_t *p = interface;
      if (p && p->load_file && p->load_file != extend)
        {
          restore_provider ();
          provider_handle = h;
          provider = p;
          original = *p;
          p->load_file = extend;
        }
    }
}

// Hardware vendor node identifying our controller, followed by End Entire.
static struct {
  node header;
  grub_guid_t vendor;
  node end;
} path = {
  { 1, 4, 20 },
  { 0x2483bb8a, 0xb524, 0x4235, { 1, 2, 3, 4, 5, 6, 7, 8 } },
  { 0x7f, 0xff, 4 }
};

static grub_err_t
add_run (struct sector_map *map)
{
  if (count == 262144)
    return grub_error (GRUB_ERR_OUT_OF_RANGE, "ISO too fragmented");
  if (count % 256 == 0)
    {
      struct extent *next = grub_realloc (runs, (count + 256) * sizeof (*runs));
      if (!next)
        return grub_errno;
      runs = next;
    }
  runs[count].logical = map->total - map->count;
  runs[count].physical = map->start;
  count++;
  return GRUB_ERR_NONE;
}

static status_t __grub_efi_api
read_blocks (block_io *io, grub_uint32_t id, grub_efi_lba_t lba,
             grub_efi_uintn_t bytes, void *buffer)
{
  grub_size_t lo = 0, hi = count;
  grub_uint64_t sector = lba * 4;
  if (id != io->media->media_id)
    return GRUB_EFI_MEDIA_CHANGED;
  if (bytes % 2048)
    return GRUB_EFI_BAD_BUFFER_SIZE;
  if (!buffer || lba > media.last_block || bytes / 2048 > media.last_block - lba + 1)
    return GRUB_EFI_INVALID_PARAMETER;

  while (hi - lo > 1)
    {
      grub_size_t mid = (lo + hi) / 2;
      if (runs[mid].logical <= sector)
        lo = mid;
      else
        hi = mid;
    }
  while (bytes)
    {
      grub_uint64_t physical = runs[lo].physical + (sector - runs[lo].logical);
      grub_size_t size = bytes;
      if (lo + 1 < count)
        size = grub_min (size, (runs[lo + 1].logical - sector) * 512);
      status_t result = source->read_blocks (source, source_id, physical, size, buffer);
      if (result != GRUB_EFI_SUCCESS)
        return result;
      buffer = (char *) buffer + size;
      bytes -= size;
      sector += size / 512;
      lo++;
    }
  return GRUB_EFI_SUCCESS;
}

static status_t __grub_efi_api
reset (block_io *io, grub_efi_boolean_t extended)
{
  (void) io;
  (void) extended;
  return GRUB_EFI_SUCCESS;
}

static status_t __grub_efi_api
flush (block_io *io)
{
  (void) io;
  return GRUB_EFI_SUCCESS;
}

static status_t __grub_efi_api
write_blocks (block_io *io, grub_uint32_t id, grub_efi_lba_t lba,
              grub_efi_uintn_t bytes, void *buffer)
{
  (void) io;
  (void) id;
  (void) lba;
  (void) bytes;
  (void) buffer;
  return GRUB_EFI_WRITE_PROTECTED;
}

static block_io dvd = { 0x10000, &media, reset, read_blocks, write_blocks, flush };

static grub_err_t
boot_child (void)
{
  const char name[] = "\\EFI\\BOOT\\BOOTX64.EFI";
  struct {
    node header;
    grub_uint16_t name[sizeof (name)];
    node end;
  } file = { .header = { 4, 4, 4 + 2 * sizeof (name) }, .end = { 0x7f, 0xff, 4 } };
  grub_efi_handle_t image = 0;
  grub_efi_uintn_t n = 0;
  grub_efi_handle_t *handles = grub_efi_locate_handle (GRUB_EFI_BY_PROTOCOL, &fs_guid, 0, &n);
  status_t status = GRUB_EFI_NOT_FOUND;
  for (grub_size_t j = 0; j < sizeof (name); j++)
    file.name[j] = name[j];
  for (grub_size_t i = 0; handles && i < n; i++)
    {
      node *dp = grub_efi_get_device_path (handles[i]);
      if (!dp || dp->length != path.header.length || grub_memcmp (dp, &path, dp->length))
        continue;
      node *last = grub_efi_find_last_device_path (dp);
      if (!last)
        continue;
      grub_size_t len = (char *) last - (char *) dp + last->length;
      char *full = grub_malloc (len + sizeof (file));
      if (!full)
        break;
      grub_memcpy (full, dp, len);
      grub_memcpy (full + len, &file, sizeof (file));
      status = grub_efi_load_image (0, grub_efi_image_handle, (node *) full, 0, 0, &image);
      grub_free (full);
      if (status == GRUB_EFI_SUCCESS)
        break;
    }
  grub_free (handles);
  if (status != GRUB_EFI_SUCCESS)
    return grub_error (GRUB_ERR_BAD_OS, "Cannot load DVD EFI loader: %lx", (unsigned long) status);
  grub_efi_boot_services_t *bs = grub_efi_system_table->boot_services;
  if (extra)
    {
      status = bs->create_event (GRUB_EFI_EVT_NOTIFY_SIGNAL, GRUB_EFI_TPL_CALLBACK,
                                 observe, 0, &event);
      if (!status)
        status = bs->register_protocol_notify (&lf_guid, event, &registration);
      if (status)
        {
          grub_efi_unload_image (image);
          return grub_error (GRUB_ERR_BAD_DEVICE, "Cannot watch EFI initrd: %lx", (unsigned long) status);
        }
      grub_printf ("Multiboot: waiting for EFI Linux initrd\n");
    }
  status = grub_efi_start_image (image, 0, 0);
  return grub_error (GRUB_ERR_BAD_OS, "DVD loader returned: %lx", (unsigned long) status);
}

grub_err_t mb_dvd (grub_command_t, int, char **);

grub_err_t
mb_dvd (grub_command_t cmd, int argc, char **argv)
{
  struct sector_map map = { .emit = add_run };
  grub_efi_boot_services_t *bs = grub_efi_system_table->boot_services;
  (void) cmd;
  if ((argc != 1 && argc != 3 && argc != 4) || device)
    return grub_error (GRUB_ERR_BAD_ARGUMENT, "Expected one ISO and no active DVD");
  grub_file_t file = grub_file_open (argv[0], GRUB_FILE_TYPE_PRINT_BLOCKLIST
                                    | GRUB_FILE_TYPE_NO_DECOMPRESS);
  if (!file)
    return grub_errno;
  if (mb_collect (file, &map))
    goto out;
  // The map is relative to the partition, not the whole USB drive.
  grub_efi_handle_t part = grub_efidisk_get_device_handle (file->device->disk);
  source = part ? grub_efi_open_protocol (part, &block_guid, GRUB_EFI_OPEN_PROTOCOL_GET_PROTOCOL) : 0;
  if (!source || !source->media->logical_partition || source->media->block_size != 512 ||
      source->media->last_block != map.capacity - 1 || source->media->io_align > 512)
    {
      grub_error (GRUB_ERR_BAD_DEVICE, "Expected a matching 512-byte EFI partition");
      goto out;
    }
  source_id = source->media->media_id;
  media.io_align = source->media->io_align;
  media.last_block = map.total / 4 - 1;
  if (argc > 1 && prepare_initrd (argc, argv))
    goto out;
  grub_printf ("Multiboot: EFI DVD, %lu extents\n", (unsigned long) count);
  if (bs->install_multiple_protocol_interfaces (&device, &path_guid, &path, &block_guid, &dvd, NULL))
    {
      grub_error (GRUB_ERR_BAD_DEVICE, "Cannot register EFI DVD");
      device = 0;
      goto out;
    }
  bs->connect_controller (device, 0, 0, 1);
  boot_child ();
  if (event)
    {
      bs->close_event (event);
      event = 0;
      registration = 0;
      restore_provider ();
    }
  bs->disconnect_controller (device, 0, 0);
  if (!bs->uninstall_multiple_protocol_interfaces (device, &path_guid, &path, &block_guid, &dvd, NULL))
    device = 0;
out:
  grub_free (extra);
  extra = 0;
  length = 0;
  grub_file_close (file);
  if (!device)
    {
      grub_free (runs);
      runs = 0;
      count = 0;
    }
  return grub_errno;
}
