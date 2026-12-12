#!/bin/bash
# rgp/drag.sh X1 Y X2 [OUT]: drag (left button) from (X1,Y) to (X2,Y) inside the RGP window; with OUT a screenshot after WAIT s
export XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1 YDOTOOL_SOCKET=/run/user/1000/.ydotool_socket
export HYPRLAND_INSTANCE_SIGNATURE=$(ls /run/user/1000/hypr/ | head -1)
read wx wy < <(hyprctl clients -j | python3 -c '
import json,sys
for c in json.load(sys.stdin):
    if c["class"]=="RadeonGPUProfiler": print(*c["at"]); break')
mv() { hyprctl dispatch "hl.dsp.cursor.move({x=$((wx+$1)), y=$((wy+$2))})" >/dev/null; }
mv $1 $2; sleep 0.3; ydotool click 0x40 >/dev/null; sleep 0.2
for f in 1 2 3 4 5 6 7 8; do mv $(( $1 + ($3-$1)*f/8 )) $2; sleep 0.05; done
sleep 0.2; ydotool click 0x80 >/dev/null
[ -n "$4" ] && { sleep ${WAIT:-2}; $(dirname "$0")/shot.sh "$4" >/dev/null; }
true
