// SPDX-License-Identifier: GPL-3.0-or-later
// Expose the selected file's partition-relative sectors to GRUB's newc loader.
#include <grub/file.h>
#include <grub/misc.h>
#include <grub/mm.h>
#include <grub/partition.h>
#include <grub/procfs.h>

char *mb_map_path;

struct sector_map
{
  grub_uint64_t capacity, start, count, total;
  char *text;
  grub_size_t used, allocated;
};

static grub_err_t
emit_run (struct sector_map *map)
{
  // Two 64-bit decimal values, a space, newline and terminating NUL.
  if (map->allocated - map->used < 43)
    {
      if (map->allocated >= 4 * 1024 * 1024)
        return grub_error (GRUB_ERR_OUT_OF_RANGE, "ISO too fragmented");
      grub_size_t size = map->allocated ? map->allocated * 2 : 512;
      char *text = grub_realloc (map->text, size);
      if (!text)
        return grub_errno;
      map->text = text;
      map->allocated = size;
    }
  map->used += grub_snprintf (map->text + map->used, map->allocated - map->used,
                              "%llu %llu\n", (unsigned long long) map->start,
                              (unsigned long long) map->count);
  return GRUB_ERR_NONE;
}

static grub_err_t
collect (grub_disk_addr_t sector, unsigned offset, unsigned length,
         char *buf __attribute__ ((unused)), void *data)
{
  struct sector_map *map = data;
  grub_uint64_t count = length / GRUB_DISK_SECTOR_SIZE;
  if (offset || !count || length % GRUB_DISK_SECTOR_SIZE ||
      sector >= map->capacity || count > map->capacity - sector)
    return grub_error (GRUB_ERR_BAD_FS, "invalid ISO extent");
  if (map->count && map->start + map->count != sector)
    {
      if (emit_run (map))
        return grub_errno;
      map->count = 0;
    }
  if (!map->count)
    map->start = sector;
  map->count += count;
  map->total += count;
  return GRUB_ERR_NONE;
}

static char *
get_map (grub_size_t *size)
{
  struct sector_map map = { 0 };
  grub_file_t file = grub_file_open (mb_map_path, GRUB_FILE_TYPE_PRINT_BLOCKLIST
                                    | GRUB_FILE_TYPE_NO_DECOMPRESS);
  if (!file)
    return 0;
  grub_disk_t disk = file->device->disk;
  // Only the patched exFAT driver supports metadata-only reads.
  if (!disk || !disk->partition || grub_strcmp (file->fs->name, "exfat") ||
      !file->size || file->size % 2048 ||
      file->size / GRUB_DISK_SECTOR_SIZE > disk->partition->len)
    {
      grub_error (GRUB_ERR_BAD_FS, "cannot map ISO");
      goto fail;
    }
  map.capacity = disk->partition->len;
  file->read_hook = collect;
  file->read_hook_data = &map;
  while (file->offset < file->size)
    if (grub_file_read (file, 0, 64 * 1024 * 1024) <= 0)
      {
        if (!grub_errno)
          grub_error (GRUB_ERR_BAD_FS, "short ISO cluster chain");
        goto fail;
      }
  if (map.total != file->size / GRUB_DISK_SECTOR_SIZE)
    {
      grub_error (GRUB_ERR_BAD_FS, "incomplete ISO map");
      goto fail;
    }
  if (emit_run (&map))
    goto fail;
  grub_file_close (file);
  *size = map.used;
  return map.text;

 fail:
  grub_file_close (file);
  grub_free (map.text);
  return 0;
}

struct grub_procfs_entry mb_map = {
  .name = "multiboot.map",
  .get_contents = get_map
};
