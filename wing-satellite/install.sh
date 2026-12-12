#!/bin/sh
set -eu
cd "$(dirname "$0")"
if ! /usr/bin/python3 -c 'import gi; gi.require_version("Gtk","3.0"); from gi.repository import Gtk; import cairo; gi.require_foreign("cairo")' 2>/dev/null; then
  apt-get install -y python3-gi python3-gi-cairo python3-cairo gir1.2-gtk-3.0
fi
/usr/bin/python3 -c 'import gi; gi.require_version("Gtk","3.0"); from gi.repository import Gtk; gi.require_foreign("cairo")'
install -m755 wing-satellite.py /usr/local/bin/wing-satellite
echo 'Start im Desktop-Terminal: wing-satellite'
