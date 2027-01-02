// SPDX-License-Identifier: GPL-3.0-or-later
// Expose exFAT extents as a read-only DVD until ExitBootServices.
#include <grub/command.h>
#include <grub/crypto.h>
#include <grub/env.h>
#include <grub/efi/efi.h>
#include <grub/efi/disk.h>
#include <grub/linux.h>
#include <grub/misc.h>
#include <grub/mm.h>
#include <grub/procfs.h>
#include <grub/safemath.h>
#include "mbmap.h"
#include "freebsd-root.h"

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
static char *identity;
enum { ID_SIZE = 96, MAX_OVERLAYS = 32 };
struct initrd_overlay {
  grub_uint64_t start, archive, blocks, directory, size;
  const char *replacement;
  unsigned pos;
  char args[ID_SIZE];
};
static struct initrd_overlay overlays[MAX_OVERLAYS];
static unsigned overlay_count;
static grub_uint64_t tail;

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
  // Reserve a second line only for the dynamic PID 1 experiment.
  int identify = grub_env_get ("mb_identify") != NULL;
  if (arguments && identify)
    {
      char *first = arguments;
      arguments = grub_xasprintf ("%smb.initrd=%096d\n", first, 0);
      grub_free (first);
    }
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
      if (!err && identify)
        {
          grub_size_t n = grub_strlen (arguments);
          for (grub_size_t i = 0; i + n <= length; i += 4)
            if (!grub_memcmp (extra + i, arguments, n))
              {
                identity = extra + i + n - ID_SIZE - 1;
                break;
              }
          if (!identity)
            err = grub_error (GRUB_ERR_BAD_FILE_TYPE, "Missing initrd identity slot");
        }
      grub_initrd_close (&ctx);
    }
  grub_procfs_unregister (&map);
  grub_procfs_unregister (&args);
  grub_free (arguments);
  arguments = 0;
  return err;
}

// The loader may pass our virtual file straight through LoadFile2.
static int
has_overlay (const char *buf, grub_size_t size)
{
  if (!identity || !overlay_count || size < length)
    return 0;
  const char *suffix = buf + (size - length);
  grub_size_t slot = identity - extra;
  for (unsigned i = 0; i < overlay_count; i++)
    if (!grub_memcmp (suffix + slot, overlays[i].args, ID_SIZE))
      return !grub_memcmp (suffix, extra, slot)
             && !grub_memcmp (suffix + slot + ID_SIZE, identity + ID_SIZE,
                              length - slot - ID_SIZE);
  return 0;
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
  if (has_overlay (buf, actual))
    {
      // The size query reserved the worst case. Return only the loaded bytes.
      grub_memcpy ((char *) buf + (actual - length) + (identity - extra), "checked ", 8);
      *size = actual;
      self->load_file = original.load_file;
      provider = 0;
      return GRUB_EFI_SUCCESS;
    }
  if (identity)
    {
      grub_uint8_t digest[32];
      grub_crypto_hash (GRUB_MD_SHA256, digest, buf, actual);
      char *p = identity;
      for (unsigned i = 0; i < sizeof (digest); i++)
        p += grub_snprintf (p, 3, "%02x", (unsigned) digest[i]);
      grub_memset (p, ' ', ID_SIZE - 64);
      char size_text[24];
      int n = grub_snprintf (size_text, sizeof (size_text), "%lu", (unsigned long) actual);
      grub_memcpy (p + 1, size_text, n);
    }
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

static status_t
read_iso (grub_efi_lba_t lba, grub_efi_uintn_t bytes, void *buffer)
{
  grub_size_t lo = 0, hi = count;
  grub_uint64_t sector = lba * 4;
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

// ISO 9660 stores extent addresses and sizes in both byte orders.
static void
set_number (grub_uint8_t *p, grub_uint32_t value)
{
  grub_set_unaligned32 (p, grub_cpu_to_le32 (value));
  grub_set_unaligned32 (p + 4, grub_cpu_to_be32 (value));
}

// Compression signatures are hints only. Never select by signature alone.
static int
archive_header (const grub_uint8_t *p)
{
  return !grub_memcmp (p, "070701", 6) || !grub_memcmp (p, "070702", 6)
    || !grub_memcmp (p, "\x1f\x8b\x08", 3)
    || !grub_memcmp (p, "\xfd" "7zXZ\0", 6)
    || !grub_memcmp (p, "\x28\xb5\x2f\xfd", 4)
    || !grub_memcmp (p, "\x04\x22\x4d\x18", 4)
    || !grub_memcmp (p, "\x02\x21\x4c\x18", 4);
}

struct search
{
  unsigned remaining;
  unsigned probes;
  char current[ID_SIZE], found[MAX_OVERLAYS][ID_SIZE];
  unsigned matches;
  grub_uint8_t *blocks;
};

struct candidate
{
  grub_uint32_t lba;
  char name[ID_SIZE];
};

// Probe complete, small groups only. A partial group could hide a second archive.
static void
probe_group (struct search *scan, struct candidate *files, unsigned total,
             unsigned used, grub_uint8_t *buf)
{
  if (total < 2 || total > scan->probes || total > scan->remaining
      || scan->matches == MAX_OVERLAYS)
    return;
  int kernel = 0;
  const char *archive = NULL;
  for (unsigned i = 0; i < total; i++)
    {
      scan->probes--;
      scan->remaining--;
      if (read_iso (files[i].lba, 2048, buf))
        return;
      if (buf[510] == 0x55 && buf[511] == 0xaa && !grub_memcmp (buf + 514, "HdrS", 4))
        kernel = 1;
      else if (archive_header (buf))
        {
          if (archive)
            return;
          archive = files[i].name;
        }
    }
  if (kernel && archive)
    {
      grub_strcpy (scan->current + used, archive);
      grub_strcpy (scan->found[scan->matches++], scan->current);
    }
}

// Bound both recursion and total I/O, including on cyclic directory trees.
static grub_err_t
scan_directory (struct search *scan, const grub_uint8_t *dir, unsigned depth, unsigned used)
{
  grub_uint64_t first = grub_get_unaligned32 (dir + 2);
  grub_uint32_t bytes = grub_get_unaligned32 (dir + 10);
  if (depth >= 8 || dir[25] != 2 || dir[1] || dir[26] || dir[27]
      || !bytes || bytes % 2048 || bytes > 1024 * 1024
      || first + bytes / 2048 > media.last_block + 1)
    return grub_error (GRUB_ERR_BAD_FS, "Unsupported ISO directory");
  grub_uint8_t *buf = scan->blocks + depth * 2048;
  struct candidate files[8];
  unsigned candidates = 0;
  int skip_group = 0;
  for (grub_uint64_t block = first; block < first + bytes / 2048; block++)
    {
      if (!scan->remaining-- || read_iso (block, 2048, buf))
        return grub_error (GRUB_ERR_READ_ERROR, "ISO directory scan failed");
      for (unsigned pos = 0; pos < 2048 && buf[pos]; pos += buf[pos])
        {
          grub_uint8_t *p = buf + pos;
          if (p[0] < 34 || pos + p[0] > 2048 || !p[32] || 33 + p[32] > p[0])
            return grub_error (GRUB_ERR_BAD_FS, "Invalid ISO directory entry");
          const char *name = (const char *) p + 33;
          unsigned n = p[32];
          if (n == 1 && (name[0] == 0 || name[0] == 1))
            continue;
          int probe = 0;
          if (!(p[25] & 2))
            {
              if (n >= 2 && !grub_memcmp (name + n - 2, ";1", 2))
                n -= 2;
              if (n && name[n - 1] == '.')
                n--;
              // A kernel flavour may precede the name, e.g. hwe-initrd.
              unsigned base = 0;
              for (unsigned i = 0; i < n; i++)
                if (name[i] == '-' || name[i] == '_')
                  base = i + 1;
              grub_uint64_t lba = grub_get_unaligned32 (p + 2);
              grub_uint32_t size = grub_get_unaligned32 (p + 10);
              if ((n < 6 || grub_strncasecmp (name, "initrd", 6))
                  && (n < 9 || grub_strncasecmp (name, "initramfs", 9))
                  && (n - base != 6 || grub_strncasecmp (name + base, "initrd", 6)))
                {
                  if (skip_group || size < 4 * 1024 * 1024 || size > 512 * 1024 * 1024)
                    continue;
                  if (candidates == 8 || used + 1 + n >= ID_SIZE - 8
                      || p[25] || lba + (size + 2047) / 2048 > media.last_block + 1)
                    {
                      skip_group = 1;
                      continue;
                    }
                  probe = 1;
                  files[candidates].lba = lba;
                }
              else if (size < 6)
                continue;
              else
                {
                  if (lba > media.last_block || !scan->remaining-- || read_iso (lba, 2048, buf + 2048))
                    return grub_error (GRUB_ERR_READ_ERROR, "Cannot probe ISO archive");
                  if (!archive_header (buf + 2048))
                    continue;
                  skip_group = 1;
                  if (scan->matches == MAX_OVERLAYS)
                    return grub_error (GRUB_ERR_BAD_ARGUMENT, "Too many ISO initramfs entries");
                }
            }
          if (used + 1 + n >= ID_SIZE)
            return grub_error (GRUB_ERR_BAD_FS, "ISO scan path too long");
          scan->current[used] = '/';
          for (unsigned i = 0; i < n; i++)
            {
              if (!name[i] || name[i] == '/')
                return grub_error (GRUB_ERR_BAD_FS, "Invalid ISO name");
              scan->current[used + 1 + i] = grub_tolower (name[i]);
            }
          scan->current[used + 1 + n] = 0;
          if (p[25] & 2)
            {
              grub_err_t err = scan_directory (scan, p, depth + 1, used + 1 + n);
              if (err)
                return err;
            }
          else if (probe)
            grub_strcpy (files[candidates++].name, scan->current + used);
          else
            grub_memcpy (scan->found[scan->matches++], scan->current, used + 2 + n);
        }
    }
  if (!skip_group)
    probe_group (scan, files, candidates, used, buf);
  return GRUB_ERR_NONE;
}

// Follow ordinary, single-extent ISO 9660 records in the primary volume.
static grub_err_t
overlay_file (const char *component)
{
  struct initrd_overlay *item = &overlays[overlay_count];
  item->replacement = NULL;
  const char *target = component;
  if (*component != '/' || grub_strlen (component) > ID_SIZE - sizeof ("overlay "))
    return grub_error (GRUB_ERR_BAD_ARGUMENT, "Invalid overlay path");
  component++;
  grub_uint8_t *buf = grub_memalign (512, 2048);
  if (!buf)
    return grub_errno;
  if (media.last_block < 16 || read_iso (16, 2048, buf)
      || grub_memcmp (buf, "\1CD001\1", 7) || grub_get_unaligned16 (buf + 128) != 2048)
    goto fail;
  grub_uint8_t *entry = buf + 156;
  for (;;)
    {
      const char *slash = grub_strchr (component, '/');
      grub_size_t len = slash ? (grub_size_t) (slash - component) : grub_strlen (component);
      if (!len || (len == 1 && *component == '.') || (len == 2 && !grub_memcmp (component, "..", 2)))
        goto fail;
      for (grub_size_t i = 0; i < len; i++)
        if (!grub_isalnum (component[i]) && component[i] != '.' && component[i] != '_' && component[i] != '-')
          goto fail;
      grub_uint64_t first = grub_get_unaligned32 (entry + 2);
      grub_uint32_t size = grub_get_unaligned32 (entry + 10);
      if (entry[25] != 2 || !size || size > 1024 * 1024 || size % 2048
          || first + size / 2048 > media.last_block + 1)
        goto fail;
      entry = 0;
      for (grub_uint64_t block = first; !entry && block < first + size / 2048; block++)
        {
          if (read_iso (block, 2048, buf))
            goto fail;
          for (unsigned int pos = 0; pos < 2048 && buf[pos]; pos += buf[pos])
            {
              grub_uint8_t *p = buf + pos;
              if (p[0] < 34 || pos + p[0] > 2048 || 33 + p[32] > p[0])
                goto fail;
              const char *name = (const char *) p + 33;
              grub_size_t n = p[32];
              if (!slash && n >= 2 && !grub_memcmp (name + n - 2, ";1", 2))
                n -= 2;
              if (!slash && n && name[n - 1] == '.')
                n--;
              if (n == len && !grub_strncasecmp (name, component, len))
                {
                  if (p[1] || p[26] || p[27])
                    goto fail;
                  entry = p;
                  item->directory = block;
                  item->pos = pos;
                  break;
                }
            }
        }
      if (!entry)
        goto fail;
      if (!slash)
        break;
      component = slash + 1;
    }
  grub_uint64_t size = grub_get_unaligned32 (entry + 10);
  item->archive = grub_get_unaligned32 (entry + 2);
  item->size = size;
  item->blocks = (size + 2047) / 2048;
  grub_uint64_t end = tail + item->blocks + (length + 2047) / 2048;
  if (entry[25] || !size || item->archive + item->blocks > media.last_block + 1
      || end > 0x100000000ULL || item->blocks * 2048 + length > 0xffffffff)
    goto fail;
  for (unsigned i = 0; i < overlay_count; i++)
    if (item->directory == overlays[i].directory && item->pos == overlays[i].pos)
      goto fail;
  item->start = tail;
  tail = end;
  grub_memset (item->args, ' ', ID_SIZE);
  grub_memcpy (item->args, "overlay ", 8);
  grub_memcpy (item->args + 8, target, grub_strlen (target));
  overlay_count++;
  grub_free (buf);
  return GRUB_ERR_NONE;
fail:
  grub_free (buf);
  return grub_error (GRUB_ERR_BAD_FS, "Unsupported ISO overlay layout");
}

// The first block holds loader.conf. The rest is an independent ISO 9660
// filesystem for md(4), containing only the tools needed before reroot.
static grub_err_t
prepare_freebsd (const char *uuid)
{
  static const char settings[] =
    "\ngeom_nop_load=\"YES\"\ngeom_concat_load=\"YES\"\n"
    "mdroot_load=\"YES\"\nmdroot_type=\"md_image\"\n"
    "mdroot_name=\"/COPYRIGHT\"\nvfs.root.mountfrom=\"cd9660:/dev/md0\"\n";
  const grub_size_t limit = 16 * 1024 * 1024;
  if (grub_strlen (uuid) != 36 || count > 256)
    return grub_error (GRUB_ERR_BAD_ARGUMENT, "FreeBSD requires a GPT UUID and at most 256 extents");
  for (unsigned i = 0; i < 36; i++)
    if (i == 8 || i == 13 || i == 18 || i == 23 ? uuid[i] != '-' : !grub_isxdigit (uuid[i]))
      return grub_error (GRUB_ERR_BAD_ARGUMENT, "Invalid FreeBSD partition UUID");
  for (grub_size_t i = 0; i < count; i++)
    if (runs[i].logical % 4 || runs[i].physical % 4)
      return grub_error (GRUB_ERR_BAD_FS, "FreeBSD requires 2048-byte aligned extents");

  // Reuse a regular file in the loader's view only. GEOM later exposes the
  // original sectors, including the unmodified copyright and loader files.
  grub_uint64_t start = tail;
  if (overlay_file ("/boot/loader.conf") || overlay_file ("/COPYRIGHT"))
    return grub_errno;
  struct initrd_overlay *conf = &overlays[0], *root = &overlays[1];
  if (conf->size > 2048 - sizeof (settings))
    return grub_error (GRUB_ERR_BAD_FS, "FreeBSD loader.conf too large");
  extra = grub_memalign (512, limit + 2048);
  if (!extra)
    return grub_errno;
  if (read_iso (conf->archive, 2048, extra))
    return grub_error (GRUB_ERR_READ_ERROR, "Cannot read FreeBSD loader.conf");
  grub_memcpy (extra + conf->size, settings, sizeof (settings));
  conf->size += sizeof (settings) - 1;
  conf->replacement = extra;

  grub_uint8_t *image = (grub_uint8_t *) extra + 2048;
  grub_memset (image, 0, limit);
  grub_memcpy (image, root_template, sizeof (root_template));
  grub_size_t used = sizeof (root_template), map_size;
  char *map = get_runs (&map_size);
  if (!map)
    return grub_errno;
  set_number (image + map_record + 2, used / 2048);
  set_number (image + map_record + 10, 37 + map_size);
  for (unsigned i = 0; i < 36; i++)
    image[used + i] = grub_tolower (uuid[i]);
  image[used + 36] = '\n';
  grub_memcpy (image + used + 37, map, map_size);
  grub_free (map);
  used += ALIGN_UP (37 + map_size, 2048);
  for (unsigned i = 0; i < ARRAY_SIZE (root_files); i++)
    {
      grub_file_t file = grub_file_open (root_files[i].path, GRUB_FILE_TYPE_CAT
                                        | GRUB_FILE_TYPE_NO_DECOMPRESS);
      if (!file)
        return grub_errno;
      grub_uint64_t size = file->size;
      int ok = size && size <= limit - used
               && grub_file_read (file, image + used, size) == (grub_ssize_t) size;
      grub_file_close (file);
      if (!ok)
        return grub_error (GRUB_ERR_BAD_FS, "Cannot load FreeBSD file %s", root_files[i].path);
      set_number (image + root_files[i].pos + 2, used / 2048);
      set_number (image + root_files[i].pos + 10, size);
      used += ALIGN_UP (size, 2048);
    }
  set_number (image + 16 * 2048 + 80, used / 2048);
  root->replacement = (char *) image;
  root->size = used;
  root->start = start + 1;
  tail = root->start + used / 2048;
  if (tail > 0x100000000ULL)
    return grub_error (GRUB_ERR_OUT_OF_RANGE, "FreeBSD ISO too large");
  return GRUB_ERR_NONE;
}

static status_t __grub_efi_api
read_blocks (block_io *io, grub_uint32_t id, grub_efi_lba_t lba,
             grub_efi_uintn_t bytes, void *buffer)
{
  if (id != io->media->media_id)
    return GRUB_EFI_MEDIA_CHANGED;
  if (bytes % 2048)
    return GRUB_EFI_BAD_BUFFER_SIZE;
  if (!buffer || lba > media.last_block || bytes / 2048 > media.last_block - lba + 1)
    return GRUB_EFI_INVALID_PARAMETER;
  if (!overlay_count)
    return read_iso (lba, bytes, buffer);

  // Patch individual entries: multiple archives may share a directory sector.
  char *out = buffer;
  if (lba < overlays[0].start)
    {
      grub_size_t n = grub_min (bytes, (overlays[0].start - lba) * 2048);
      status_t status = read_iso (lba, n, out);
      if (status)
        return status;
      for (unsigned i = 0; i < overlay_count; i++)
        {
          struct initrd_overlay *item = &overlays[i];
          if (item->directory < lba || item->directory >= lba + n / 2048)
            continue;
          grub_uint8_t *entry = (grub_uint8_t *) out + (item->directory - lba) * 2048 + item->pos;
          set_number (entry + 2, item->start);
          set_number (entry + 10, item->replacement ? item->size : item->blocks * 2048 + length);
        }
      out += n;
      bytes -= n;
      lba += n / 2048;
    }
  unsigned index = 0;
  while (bytes)
    {
      while (index + 1 < overlay_count && lba >= overlays[index + 1].start)
        index++;
      const struct initrd_overlay *item = &overlays[index];
      grub_uint64_t supplement = item->start + item->blocks;
      grub_size_t n = bytes;
      status_t status = GRUB_EFI_SUCCESS;
      if (item->replacement)
        {
          grub_size_t offset = (lba - item->start) * 2048;
          n = grub_min (n, ALIGN_UP (item->size, 2048) - offset);
          grub_memcpy (out, item->replacement + offset, n);
        }
      else if (lba < supplement)
        {
          n = grub_min (n, (supplement - lba) * 2048);
          status = read_iso (item->archive + (lba - item->start), n, out);
          if (lba + n / 2048 == supplement)
            {
              grub_size_t padding = item->blocks * 2048 - item->size;
              grub_memset (out + n - padding, 0, padding);
            }
        }
      else
        {
          grub_size_t offset = (lba - supplement) * 2048;
          n = grub_min (n, ALIGN_UP (length, 2048) - offset);
          grub_size_t used = grub_min (n, length - offset);
          grub_memcpy (out, extra + offset, used);
          grub_memset (out + used, 0, n - used);
          // A read may cover only part of the per-archive identity.
          if (identity)
            {
              grub_size_t slot = identity - extra;
              grub_size_t first = grub_max (slot, offset);
              grub_size_t last = grub_min (slot + ID_SIZE, offset + used);
              if (first < last)
                grub_memcpy (out + (first - offset), item->args + (first - slot), last - first);
            }
        }
      if (status)
        return status;
      out += n;
      bytes -= n;
      lba += n / 2048;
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
boot_child (int combined)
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
  if (extra && (!overlay_count || combined))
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
  const char *target = NULL;
  int freebsd = argc == 3 && !grub_strcmp (argv[2], "--freebsd");
  if (argc >= 4 && !grub_strncmp (argv[argc - 1], "--overlay=", 10))
    target = argv[--argc] + 10;
  // The removable loader may exist only inside the El Torito boot image.
  if (argc == 2 && !grub_strcmp (argv[1], "--probe"))
    {
      grub_file_t iso = grub_file_open (argv[0], GRUB_FILE_TYPE_PRINT_BLOCKLIST
                                      | GRUB_FILE_TYPE_NO_DECOMPRESS);
      if (!iso)
        return grub_errno;
      char header[30];
      grub_file_seek (iso, 17 * 2048);
      int found = grub_file_read (iso, header, sizeof header) == sizeof header
                  && !grub_memcmp (header, "\0CD001\1EL TORITO SPECIFICATION", sizeof header);
      grub_file_close (iso);
      return found ? GRUB_ERR_NONE : GRUB_ERR_TEST_FAILURE;
    }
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
  struct search scan = { .remaining = 4096, .probes = 32 };
  int combined = target && !grub_strcmp (target, "combined");
  if (combined || (target && !grub_strcmp (target, "auto")))
    {
      target = NULL;
      scan.blocks = grub_memalign (512, 9 * 2048);
      if (!scan.blocks)
        goto out;
      grub_uint8_t *volume = scan.blocks + 8 * 2048;
      if (media.last_block < 16 || read_iso (16, 2048, volume)
          || grub_memcmp (volume, "\1CD001\1", 7) || grub_get_unaligned16 (volume + 128) != 2048)
        grub_error (GRUB_ERR_BAD_FS, "Expected ISO 9660 primary volume");
      else if (!scan_directory (&scan, volume + 156, 0, 0) && !scan.matches && !combined)
        grub_error (GRUB_ERR_FILE_NOT_FOUND, "No ISO initramfs found");
      grub_free (scan.blocks);
      if (grub_errno)
        goto out;
    }
  if (!freebsd && argc > 1 && prepare_initrd (argc, argv))
    goto out;
  if (combined && !identity)
    {
      grub_error (GRUB_ERR_BAD_ARGUMENT, "Combined mode requires mb_identify");
      goto out;
    }
  tail = media.last_block + 1;
  if (freebsd)
    {
      if (prepare_freebsd (argv[1]))
        goto out;
      grub_printf ("Multiboot: FreeBSD GEOM adapter\n");
    }
  else if (scan.matches)
    {
      for (unsigned i = 0; i < scan.matches; i++)
        {
          if (overlay_file (scan.found[i]))
            goto out;
          grub_printf ("Multiboot: detected overlay %s\n", scan.found[i]);
        }
    }
  else if (target && overlay_file (target))
    goto out;
  media.last_block = tail - 1;
  grub_printf ("Multiboot: EFI DVD, %lu extents\n", (unsigned long) count);
  if (bs->install_multiple_protocol_interfaces (&device, &path_guid, &path, &block_guid, &dvd, NULL))
    {
      grub_error (GRUB_ERR_BAD_DEVICE, "Cannot register EFI DVD");
      device = 0;
      goto out;
    }
  bs->connect_controller (device, 0, 0, 1);
  boot_child (combined);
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
  grub_file_close (file);
  if (!device)
    {
      overlay_count = 0;
      identity = 0;
      grub_free (extra);
      extra = 0;
      length = 0;
      grub_free (runs);
      runs = 0;
      count = 0;
    }
  return grub_errno;
}
