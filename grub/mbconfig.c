// SPDX-License-Identifier: GPL-3.0-or-later
// Run the ISO's menu with two temporary, higher-priority GRUB commands.
#include <grub/command.h>
#include <grub/dl.h>
#include <grub/mm.h>

GRUB_MOD_LICENSE ("GPLv3+");

static grub_command_t command, linux_cmd, initrd_cmd;
static char *partition, *image;
static int extra_count;
static char **extra_files;

static grub_err_t
load_linux (grub_command_t cmd __attribute__ ((unused)), int argc, char **argv)
{
  char **args;
  grub_err_t result;
  int i;

  if (argc < 1)
    return grub_error (GRUB_ERR_BAD_ARGUMENT, "Expected a kernel");
  for (i = 1; i < argc; i++)
    if (grub_strncmp (argv[i], "rdinit=", 7) == 0)
      return grub_error (GRUB_ERR_BAD_ARGUMENT, "Existing rdinit: use native mode");

  // Put our parameters before any delimiter such as -- or ---.
  args = grub_calloc ((grub_size_t) argc + 5, sizeof (*args));
  if (!args)
    return grub_errno;
  args[0] = argv[0];
  args[1] = "rdinit=/multiboot/init";
  args[2] = partition;
  args[3] = image;
  args[4] = "live-media=/dev/mapper/multiboot";
  grub_memcpy (args + 5, argv + 1, (argc - 1) * sizeof (*args));
  result = linux_cmd->func (linux_cmd, argc + 4, args);
  grub_free (args);
  return result;
}

static grub_err_t
load_initrd (grub_command_t cmd __attribute__ ((unused)), int argc, char **argv)
{
  char **args = grub_calloc ((grub_size_t) argc + extra_count + 2, sizeof (*args));
  grub_err_t result;
  if (!args)
    return grub_errno;
  grub_memcpy (args, argv, argc * sizeof (*args));
  args[argc] = "(memdisk)/multiboot.cpio";
  grub_memcpy (args + argc + 1, extra_files, extra_count * sizeof (*args));
  result = initrd_cmd->func (initrd_cmd, argc + 1 + extra_count, args);
  grub_free (args);
  return result;
}

static grub_err_t
run_menu (grub_command_t cmd __attribute__ ((unused)), int argc, char **argv)
{
  grub_command_t kernel_hook = 0, initrd_hook = 0;
  grub_err_t result;
  if (argc < 3 || partition)
    return grub_error (GRUB_ERR_BAD_ARGUMENT, "Expected CONFIG PARTUUID ISO [FILE ...]");
  extra_count = argc - 3;
  extra_files = argv + 3;
  linux_cmd = grub_command_find ("linux");
  initrd_cmd = grub_command_find ("initrd");
  if (!linux_cmd || !initrd_cmd)
    return grub_error (GRUB_ERR_BAD_ARGUMENT, "Load the linux module first");

  partition = grub_xasprintf ("mb.part=%s", argv[1]);
  image = grub_xasprintf ("mb.iso=%s", argv[2]);
  if (partition && image)
    kernel_hook = grub_register_command_p1 ("linux", load_linux, 0, 0);
  if (kernel_hook)
    initrd_hook = grub_register_command_p1 ("initrd", load_initrd, 0, 0);
  if (initrd_hook)
    result = grub_command_execute ("configfile", 1, argv);
  else
    result = grub_errno;

  if (initrd_hook)
    grub_unregister_command (initrd_hook);
  if (kernel_hook)
    grub_unregister_command (kernel_hook);
  grub_free (partition);
  grub_free (image);
  partition = image = 0;
  return result;
}

GRUB_MOD_INIT (mbconfig)
{
  command = grub_register_command ("mbconfig", run_menu, "CONFIG PARTUUID ISO [FILE ...]",
                                   "Run a Linux menu with the multiboot initramfs.");
}

GRUB_MOD_FINI (mbconfig)
{
  grub_unregister_command (command);
}
