#!/bin/sh
/multiboot/setup || exit 1
echo 'LIVEMEDIA=/dev/mapper/multiboot' >> /conf/param.conf
