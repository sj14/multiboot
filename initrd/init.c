// SPDX-License-Identifier: GPL-3.0-or-later
// Leave PID 1 and device discovery to the ISO.
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <sys/stat.h>
#include <unistd.h>

// Run synchronously after udev starts and before the ISO searches for media.
static int install_hook(void)
{
    if (access("/multiboot/md.udeb", F_OK) == 0)
        return symlink("/multiboot/setup", "/usr/lib/debian-installer-startup.d/S12multiboot");

    if (access("/scripts/init-top/ORDER", F_OK) != 0)
        return -1;

    // initramfs-tools sources ORDER. Some images omit empty stages entirely.
    if (mkdir("/scripts/init-premount", 0755) && errno != EEXIST)
        return -1;
    int fd = open("/scripts/init-premount/ORDER", O_WRONLY | O_APPEND | O_CREAT | O_NOFOLLOW, 0644);
    if (fd < 0)
        return -1;
    static const char hook[] = "\n/multiboot/setup || :\n";
    ssize_t written = write(fd, hook, sizeof(hook) - 1);
    close(fd);
    return written == sizeof(hook) - 1 ? 0 : -1;
}

static void start_worker(void)
{
    pid_t worker = fork();
    if (worker == 0) {
        for (int i = 0; i < 300; i++) {
            if (!access("/proc/cmdline", R_OK) && !access("/dev/null", F_OK)) {
                execl("/multiboot/setup", "setup", (char *)NULL);
                perror("Multiboot: cannot execute setup");
                _exit(1);
            }
            usleep(100000);
        }
        fprintf(stderr, "Multiboot: /proc or /dev unavailable\n");
        _exit(1);
    }
    if (worker < 0)
        perror("Multiboot: fork");
}

int main(int argc, char **argv)
{
    if (install_hook() != 0)
        start_worker();
    argv[0] = "/init";
    execv(argv[0], argv);
    perror("Multiboot: cannot execute the original /init");
    return 1;
}
