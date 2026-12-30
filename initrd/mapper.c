// SPDX-License-Identifier: GPL-3.0-or-later
// Create one read-only linear device from GRUB's partition-relative sector map.
#include <errno.h>
#include <fcntl.h>
#include <linux/dm-ioctl.h>
#include <linux/fs.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/stat.h>
#include <sys/sysmacros.h>
#include <unistd.h>

#define NODE "/dev/mapper/multiboot"
// libdevmapper's udev protocol: mark the resume event as an activation so
// udev probes the filesystem and creates /dev/disk/by-label links.
#define DM_UDEV_PRIMARY_SOURCE_FLAG 0x0040U
#define DM_UDEV_FLAGS_SHIFT 16

// Each target, including its parameter string, must be 8-byte aligned.
struct target {
    struct dm_target_spec spec;
    char params[48];
};

struct table {
    struct dm_ioctl header;
    struct target targets[];
};

static struct dm_ioctl request(void)
{
    // Only the original 4.0 ioctl interface is required.
    return (struct dm_ioctl) {
        .version = {DM_VERSION_MAJOR, 0, 0},
        .data_size = sizeof(struct dm_ioctl),
        .data_start = sizeof(struct dm_ioctl),
        .name = "multiboot",
    };
}

static uint64_t number(char **text, char delimiter)
{
    if (**text < '0' || **text > '9')
        goto invalid;
    errno = 0;
    uint64_t value = strtoull(*text, text, 10);
    if (!errno && **text == delimiter) {
        (*text)++;
        return value;
    }
invalid:
    fputs("Invalid GRUB sector map\n", stderr);
    exit(1);
}

static struct table *read_map(dev_t source, uint64_t capacity, uint64_t *sectors)
{
    struct table *table = NULL;
    size_t count = 0, allocated = 0;
    char line[64];
    while (fgets(line, sizeof(line), stdin)) {
        char *p = line;
        uint64_t start = number(&p, ' ');
        uint64_t length = number(&p, '\n');
        if (*p || !length || length > capacity || start > capacity - length ||
            *sectors > capacity - length) {
            fputs("Invalid ISO extent\n", stderr);
            exit(1);
        }
        if (count == allocated) {
            // GRUB's 4 MiB map contains at most 2^20 four-byte lines.
            if (count >= (1U << 20)) {
                fputs("Too many ISO extents\n", stderr);
                exit(1);
            }
            allocated = allocated ? allocated * 2 : 8;
            table = realloc(table, sizeof(*table) + allocated * sizeof(struct target));
            if (!table) {
                perror("allocate mapping table");
                exit(1);
            }
        }
        struct target *target = &table->targets[count++];
        *target = (struct target) {
            .spec = {
                .sector_start = *sectors,
                .length = length,
                .next = sizeof(*target),
                .target_type = "linear",
            },
        };
        snprintf(target->params, sizeof(target->params), "%u:%u %llu",
                 major(source), minor(source), (unsigned long long)start);
        *sectors += length;
    }
    if (ferror(stdin) || !count || *sectors % 4) {
        fputs("Empty, unreadable or unaligned ISO map\n", stderr);
        exit(1);
    }
    table->header = request();
    table->header.data_size += count * sizeof(struct target);
    table->header.target_count = count;
    table->header.flags = DM_READONLY_FLAG;
    return table;
}

static int publish(dev_t dev, uint64_t sectors)
{
    // Minimal initramfs images may lack the device-mapper udev rules.
    char path[32];
    snprintf(path, sizeof(path), "../dm-%u", minor(dev));
    int created = symlink(path, NODE) == 0;
    if (!created && errno != EEXIST) {
        perror(NODE);
        return 1;
    }
    struct stat st;
    uint64_t bytes;
    int ro;
    int fd = open(NODE, O_RDONLY | O_CLOEXEC);
    int ok = fd >= 0 && !fstat(fd, &st) && S_ISBLK(st.st_mode) && st.st_rdev == dev &&
             !ioctl(fd, BLKROGET, &ro) && ro && !ioctl(fd, BLKGETSIZE64, &bytes) &&
             bytes == sectors * 512;
    if (fd >= 0)
        close(fd);
    if (!ok) {
        fputs("Cannot verify read-only ISO mapping\n", stderr);
        if (created)
            unlink(NODE);
        return 1;
    }
    return 0;
}

int main(int argc, char **argv)
{
    if (argc != 2)
        return 1;
    int source = open(argv[1], O_RDONLY | O_CLOEXEC);
    struct stat st;
    uint64_t bytes, sectors = 0;
    int ro = 1;
    if (source < 0 || fstat(source, &st) || ioctl(source, BLKGETSIZE64, &bytes)) {
        perror(argv[1]);
        return 1;
    }
    struct table *table = read_map(st.st_rdev, bytes / 512, &sectors);
    if (ioctl(source, BLKROSET, &ro)) {
        perror("make source read-only");
        return 1;
    }
    int control = open("/dev/mapper/control", O_RDWR | O_CLOEXEC);
    struct dm_ioctl create = request();
    if (control < 0 || ioctl(control, DM_DEV_CREATE, &create)) {
        perror("create multiboot device");
        return 1;
    }
    struct dm_ioctl resume = request();
    resume.event_nr = DM_UDEV_PRIMARY_SOURCE_FLAG << DM_UDEV_FLAGS_SHIFT;
    if (ioctl(control, DM_TABLE_LOAD, &table->header))
        perror("load linear table");
    else if (ioctl(control, DM_DEV_SUSPEND, &resume))
        perror("activate multiboot device");
    else if (!publish(create.dev, sectors)) {
        printf("%llu\n", (unsigned long long)sectors);
        return 0;
    }

    struct dm_ioctl remove = request();
    if (ioctl(control, DM_DEV_REMOVE, &remove))
        perror("remove failed mapping");
    return 1;
}
