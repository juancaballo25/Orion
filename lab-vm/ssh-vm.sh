#!/bin/sh
set -eu
exec ssh -o BatchMode=yes debian-vm "$@"
