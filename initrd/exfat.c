// Emit a dm-linear table in 512-byte sectors relative to the data partition.
#include <exfat.h>
#include <inttypes.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/stat.h>

static int table(struct exfat *fs, struct exfat_node *file, const char *device)
{
    const uint64_t bytes = CLUSTER_SIZE(*fs->sb);
    const uint64_t capacity = exfat_get_size(fs->dev);
    if ((file->attrib & EXFAT_ATTRIB_DIR) || !file->size || file->size % 2048 ||
        file->valid_size != file->size || file->size > capacity || bytes < 512)
        return 1;

    cluster_t cluster = file->start_cluster;
    uint64_t logical = 0;
    while (logical < file->size) {
        if (CLUSTER_INVALID(*fs->sb, cluster))
            return 1;
        uint64_t offset = exfat_c2o(fs, cluster);
        uint64_t length = 0;
        cluster_t next;
        do {
            length += bytes;
            if (length >= file->size - logical) {
                length = file->size - logical;
                break;
            }
            next = exfat_next_cluster(fs, file, cluster);
            bool adjacent = next == cluster + 1;
            cluster = next;
            if (!adjacent)
                break;
        } while (!CLUSTER_INVALID(*fs->sb, cluster));
        if (offset > capacity || length > capacity - offset)
            return 1;
        printf("%" PRIu64 " %" PRIu64 " linear %s %" PRIu64 "\n",
               logical / 512, length / 512, device, offset / 512);
        logical += length;
    }
    return fflush(stdout) == EOF;
}

int main(int argc, char **argv)
{
    struct exfat fs;
    struct exfat_node *file;
    if (argc != 3 || exfat_mount(&fs, argv[1], "ro") != 0)
        return 1;
    int result = 1;
    if (le16_to_cpu(fs.sb->volume_state) & EXFAT_STATE_MOUNTED) {
        exfat_unmount(&fs);
        return 1;
    }
    if (exfat_lookup(&fs, &file, argv[2]) == 0) {
        result = table(&fs, file, argv[1]);
        exfat_put_node(&fs, file);
    }
    exfat_unmount(&fs);
    return result;
}
