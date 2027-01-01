// SPDX-License-Identifier: GPL-3.0-or-later
#include <grub/file.h>

struct sector_map
{
  grub_uint64_t capacity, start, count, total;
  grub_err_t (*emit) (struct sector_map *);
};

grub_err_t mb_collect (grub_file_t file, struct sector_map *map);
