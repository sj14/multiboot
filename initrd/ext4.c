// Resolve file blocks on clean ext4, including sparse runs made by mkfs.ext4 -d.
#include <stdio.h>
#include <sys/types.h>
#include <ext2fs/ext2fs.h>

struct run {
    const char *device;
    unsigned long long offset;
    unsigned long long length;
};

static void emit(struct run run, unsigned long long end)
{
    printf("%llu %llu linear %s %llu\n", (end - run.length) / 512,
           run.length / 512, run.device, run.offset / 512);
}

int main(int argc, char **argv)
{
    ext2_filsys fs;
    ext2_ino_t ino;
    struct ext2_inode inode;
    if (argc != 4 || ext2fs_open(argv[1], EXT2_FLAG_64BITS, 0, 0, unix_io_manager, &fs))
        return 1;
    if (ext2fs_has_feature_journal_needs_recovery(fs->super) ||
        ext2fs_namei(fs, EXT2_ROOT_INO, EXT2_ROOT_INO, argv[2], &ino) ||
        ext2fs_read_inode(fs, ino, &inode) || !LINUX_S_ISREG(inode.i_mode))
        return 1;

    unsigned long long size = EXT2_I_SIZE(&inode);
    if (!size || size % 2048 || size > ext2fs_blocks_count(fs->super) * fs->blocksize)
        return 1;
    struct run run = {0};
    for (unsigned long long pos = 0; pos < size; pos += fs->blocksize) {
        blk64_t block;
        int flags = 0;
        if (ext2fs_bmap2(fs, ino, &inode, NULL, 0, pos / fs->blocksize, &flags, &block) ||
            block >= ext2fs_blocks_count(fs->super))
            return 1;
        // Missing and unwritten blocks must never expose unrelated disk contents.
        int hole = !block || (flags & BMAP_RET_UNINIT);
        const char *device = hole ? argv[3] : argv[1];
        unsigned long long offset = hole ? pos : block * fs->blocksize;
        if (device != run.device || offset != run.offset + run.length) {
            if (run.length)
                emit(run, pos);
            run = (struct run){device, offset, 0};
        }
        run.length += size - pos < fs->blocksize ? size - pos : fs->blocksize;
    }
    emit(run, size);
    ext2fs_close(fs);
    return fflush(stdout) == EOF;
}
