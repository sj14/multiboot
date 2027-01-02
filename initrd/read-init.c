// SPDX-License-Identifier: GPL-3.0-or-later
// Extract just /init from a trusted initramfs, preserving symlinks.
#include <archive.h>
#include <archive_entry.h>
#include <fcntl.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>

static int save_init(struct archive *a, struct archive_entry *entry)
{
    const char *target = archive_entry_symlink(entry);
    if (target)
        return symlink(target, "init.original");
    if (archive_entry_filetype(entry) != AE_IFREG || archive_entry_size(entry) <= 0 ||
        archive_entry_size(entry) > 16 * 1024 * 1024 || !(archive_entry_perm(entry) & 0111))
        return -1;
    int out = open("init.original", O_WRONLY | O_CREAT | O_EXCL, 0755);
    if (out < 0)
        return -1;
    int result = archive_read_data_into_fd(a, out);
    if (close(out) || result != ARCHIVE_OK) {
        unlink("init.original");
        return -1;
    }
    return 0;
}

int main(int argc, char **argv)
{
    if (argc != 2)
        return 1;
    int fd = open(argv[1], O_RDONLY);
    if (fd < 0)
        return 1;
    off_t offset = 0;
    for (;;) {
        // Leading uncompressed microcode archives have zero padding.
        unsigned char byte;
        off_t padding_start = offset;
        while (pread(fd, &byte, 1, offset) == 1 && byte == 0) {
            if (offset - padding_start >= 65536)
                return 1;
            offset++;
        }
        if (lseek(fd, offset, SEEK_SET) < 0)
            return 1;
        struct archive *a = archive_read_new();
        archive_read_support_format_cpio(a);
        archive_read_support_filter_gzip(a);
        archive_read_support_filter_xz(a);
        archive_read_support_filter_zstd(a);
        archive_read_support_filter_lz4(a);
        if (archive_read_open_fd(a, fd, 65536) != ARCHIVE_OK) {
            fprintf(stderr, "%s: %s\n", argv[1], archive_error_string(a));
            return 1;
        }
        struct archive_entry *entry;
        int status;
        while ((status = archive_read_next_header(a, &entry)) == ARCHIVE_OK) {
            const char *path = archive_entry_pathname(entry);
            if (!strcmp(path, "init") || !strcmp(path, "./init")) {
                printf("DiskTrove: %s at offset %lld (%s)\n", argv[1],
                       (long long)offset, archive_filter_name(a, 0));
                return save_init(a, entry) != 0;
            }
        }
        off_t consumed = archive_filter_bytes(a, 0);
        if (status != ARCHIVE_EOF || consumed <= 0 || archive_filter_code(a, 0) != ARCHIVE_FILTER_NONE)
            return 1;
        offset += consumed;
        archive_read_free(a);
    }
}
