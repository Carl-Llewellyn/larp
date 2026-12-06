# Large BAR1 on the GTX 1080 Ti: closed-driver study (started 2026-12-05)

Goal: the proprietary 580.196.07 driver using a BAR1 larger than 256 MB on GP102, so Vulkan exposes more (ideally
all) VRAM as host-visible. NvStrapsReBar's author reports the Linux driver "does not crash, but does not pick up the
new BAR size" on Pascal.

## What is known

- **Strap side** (`tools-src/nvstrapsrebar/ReBarDxe/SetupNvStraps.c`, envytools pstraps): BAR1 size lives in
  `0x101000` bits 14-15 (part 1) and `0x10100c` bits 20-22 (part 2); writing with bit 31 set overrides the strap.
  Pascal gets a fixed (not resizable) larger BAR this way.
- **Driver side** (nvdriver's study of 580.178.04 on GV100, `refs/nvdriver__nvdriver/analysis/closed-driver-580/`):
  - RM keeps BAR sizes at `KernelBus+0x550 + 8n` (count `+0x50c`), filled in KernelBus PreInitLocked
    (`_nv039599rm` in 580.178.04), which reads `0x8860c`, `0x88610`, `0x1708`, `0x10100c`. Its body was not read.
  - The size **does not come from the OS PCI resource**: on their fixture RM reported 32 GiB with a 16 GiB resource.
  - `apertureLength` = that size, shrinkable only by `RMBar1ApertureSizeMB`; `kbusInitBar1` asserts
    `apertureLength <= PCI BAR1 size`. 32 GiB BAR1 works on V100 with the same monolithic (non-GSP) RM.
- **Public source** `refs/NVIDIA__open-gpu-kernel-modules` at tag 580.196.07 has `kern_bus.c`, Pascal/Maxwell HALs
  (`kern_bus_gp100.c`, `kern_bus_gm107.c`); the physical-side BAR-size code is not in it.
- **Our blob**: `nv-kernel.o_binary` 580.196.07 (112 MB, symbols obfuscated `_nvNNNNNNrm`, ~59.5k functions).
  `kbusInitBar1_GM107` = `_nv039468rm` here (= `_nv039462rm` in 580.178.04: numbering shifted ~+6 in this area).

## Hypotheses to test (decompile `_nv0396xx` PreInitLocked + helpers)

1. RM derives BAR1 size from the strap fields but a Pascal HAL caps or ignores part 2 (`0x10100c` bits 20-22).
2. RM reads a config-mirror value (`0x8860c`/`0x88610`) that the strap override does not change.
3. Something else (VBIOS table, `0x1708`) fixes 256 MB on GeForce Pascal.

If RM can be made to use the larger size, the blob is a relocatable object linked by DKMS on this machine, so a
binary patch of `nv-kernel.o_binary` + DKMS rebuild is possible. The 1080 Ti is headless, so its strap writes could
also be done from Linux (unbind, write via BAR0 `resource0` mmap, PCI remove + rescan) instead of a BIOS mod.

## Analysis setup

`RE_BIN=work/nvrm/nv-kernel-580.196.07.o tools/linux/re.sh {status,start,decomp EA,pull}`; dfo1 dir
`/home/carl/ida-share/larp/24c741bc9b37`, Ghidra program in `/projects/larp`. Local disassembly
`work/nvrm/rm.disr` (objdump with relocations).
