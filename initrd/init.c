// SPDX-License-Identifier: GPL-3.0-or-later
// Leave PID 1 and device discovery to the ISO. Before /init starts, even
// /dev/null may not exist, so a shell cannot reliably start a background job.
#include <stdio.h>
#include <unistd.h>

int main(int argc, char **argv)
{
    pid_t worker = fork();
    if (worker == 0) {
        for (int i = 0; i < 30; i++) {
            if (!access("/proc/cmdline", R_OK) && !access("/dev/null", F_OK)) {
                execl("/multiboot/setup", "setup", (char *)NULL);
                perror("Multiboot: cannot execute setup");
                return 1;
            }
            usleep(100000);
        }
        fprintf(stderr, "Multiboot: /proc or /dev unavailable\n");
        return 1;
    }
    if (worker < 0)
        perror("Multiboot: fork");
    argv[0] = "/init";
    execv(argv[0], argv);
    perror("Multiboot: cannot execute the original /init");
    return 1;
}
