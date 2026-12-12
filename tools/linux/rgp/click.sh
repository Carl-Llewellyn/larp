#!/bin/bash
# rgp/click.sh X Y [OUT]: left click at (X,Y) inside the RGP window, then (with OUT) a screenshot of it after 2 s
export XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1 YDOTOOL_SOCKET=/run/user/1000/.ydotool_socket
export HYPRLAND_INSTANCE_SIGNATURE=$(ls /run/user/1000/hypr/ | head -1)
read wx wy < <(hyprctl clients -j | python3 -c '
import json,sys
for c in json.load(sys.stdin):
    if c["class"]=="RadeonGPUProfiler": print(*c["at"]); break')
hyprctl dispatch "hl.dsp.cursor.move({x=$((wx+$1)), y=$((wy+$2))})" >/dev/null
sleep 0.3
ydotool click 0xC0 >/dev/null
[ -n "$3" ] && { sleep ${WAIT:-2}; $(dirname "$0")/shot.sh "$3" >/dev/null; }
