#!/bin/bash
# rgp/shot.sh OUT: screenshot of the RGP window only (its geometry from hyprctl), to OUT
export XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1
export HYPRLAND_INSTANCE_SIGNATURE=$(ls /run/user/1000/hypr/ | head -1)
g=$(hyprctl clients -j | python3 -c '
import json,sys
for c in json.load(sys.stdin):
    if c["class"]=="RadeonGPUProfiler":
        (x,y),(w,h)=c["at"],c["size"]; print(f"{x},{y} {w}x{h}"); break')
[ -z "$g" ] && { echo "no RGP window"; exit 1; }
grim -g "$g" "$1" && echo "$g"
