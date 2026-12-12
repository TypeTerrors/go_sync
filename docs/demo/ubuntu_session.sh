#!/usr/bin/env bash
set -eu
# Recording fixture only. This replaces desktop settings inside a blank VM.
test "${GOSYNC_DISPOSABLE_GUEST:-}" = 1
case "$(id -un):$(id -u)" in
  tester:1000|studio:1001) ;;
  *) echo "Requires the two disposable recording accounts" >&2; exit 1 ;;
esac
test "$(hostname)" = mirror
test "$(systemd-detect-virt --vm)" = kvm
D="$HOME/.config/xfce4/xfconf/xfce-perchannel-xml"
mkdir -p "$D" "$HOME/.config/gtk-3.0" "$HOME/.config" "$HOME/Downloads" "$HOME/Desktop"
cat >"$D/xfce4-panel.xml" <<'XML'
<?xml version="1.0" encoding="UTF-8"?>
<channel name="xfce4-panel" version="1.0">
 <property name="configver" type="int" value="2"/>
 <property name="panels" type="array">
  <value type="int" value="1"/>
  <property name="dark-mode" type="bool" value="true"/>
  <property name="panel-1" type="empty">
    <property name="position" type="string" value="p=6;x=0;y=0"/>
    <property name="length" type="uint" value="100"/>
    <property name="position-locked" type="bool" value="true"/>
    <property name="icon-size" type="uint" value="24"/>
    <property name="size" type="uint" value="36"/>
    <property name="plugin-ids" type="array">
     <value type="int" value="3"/><value type="int" value="6"/><value type="int" value="11"/>
    </property>
  </property>
 </property>
 <property name="plugins" type="empty">
   <property name="plugin-3" type="string" value="separator">
     <property name="expand" type="bool" value="true"/>
     <property name="style" type="uint" value="0"/>
   </property>
   <property name="plugin-6" type="string" value="systray">
     <property name="square-icons" type="bool" value="true"/>
     <property name="icon-size" type="uint" value="24"/>
   </property>
   <property name="plugin-11" type="string" value="separator">
     <property name="style" type="uint" value="0"/>
   </property>
 </property>
</channel>
XML
cat >"$HOME/.config/gtk-3.0/settings.ini" <<'EOF'
[Settings]
gtk-application-prefer-dark-theme=1
gtk-icon-theme-name=Yaru
gtk-font-name=Ubuntu 11
gtk-theme-name=Yaru-dark
gtk-enable-animations=0
gtk-cursor-theme-name=Adwaita
EOF
export GTK_THEME=Yaru-dark GDK_BACKEND=x11 XDG_CURRENT_DESKTOP=XFCE GOSYNC_ISOLATED_DESKTOP=1
export GTK_A11Y=always
export DISPLAY=":$(id -u |sed -e 's/^100/7/')"
export XAUTHORITY="$HOME/.Xauthority"
touch "$XAUTHORITY";chmod 600 "$XAUTHORITY"
xauth add "$DISPLAY" . "$(mcookie)"
export PATH="/usr/local/bin:/usr/bin:/bin"
printf 'export DISPLAY=%s XAUTHORITY=%s GTK_THEME=Yaru-dark GDK_BACKEND=x11 XDG_CURRENT_DESKTOP=XFCE GOSYNC_ISOLATED_DESKTOP=1\n' "$DISPLAY" "$XAUTHORITY" > "$HOME/.display"
trap 'kill $(jobs -p) 2>/dev/null || true' EXIT
Xvfb "$DISPLAY" -screen 0 1440x1080x24 -nolisten tcp -auth "$XAUTHORITY" > "$HOME/xvfb.log" 2>&1 &
sleep .5
dbus-update-activation-environment --systemd DISPLAY XAUTHORITY GTK_THEME GDK_BACKEND XDG_CURRENT_DESKTOP
gsettings set org.gnome.desktop.interface color-scheme prefer-dark
gsettings set org.gnome.desktop.interface monospace-font-name 'JetBrains Mono 11'
gsettings set org.gnome.desktop.interface font-name 'Ubuntu 11'
gsettings set org.gnome.desktop.interface gtk-theme 'Yaru-dark'
gsettings set org.gnome.desktop.interface icon-theme 'Yaru'
gsettings set org.gnome.desktop.interface enable-animations false
gsettings set org.gnome.desktop.interface toolkit-accessibility true
gsettings set org.gtk.Settings.FileChooser show-hidden false || true
gsettings set org.gtk.Settings.FileChooser startup-mode cwd || true
uuid=$(gsettings get org.gnome.Terminal.ProfilesList default|tr -d "'")
p=org.gnome.Terminal.Legacy.Profile:/org/gnome/terminal/legacy/profiles:/:$uuid/
gsettings set "$p" default-size-columns 96
gsettings set "$p" default-size-rows 28
gsettings set "$p" use-system-font false
gsettings set "$p" font 'JetBrains Mono 11'
gsettings set "$p" use-theme-colors false
gsettings set "$p" foreground-color '#f3f3ff'
gsettings set "$p" background-color '#10192a'
gsettings set org.gnome.Terminal.Legacy.Settings default-show-menubar false
xdg-mime default thunar.desktop inode/directory
xsetroot -solid '#10192a' -cursor_name left_ptr
openbox --sm-disable > "$HOME/openbox.log" 2>&1 &
sleep .5
xfce4-panel --disable-wm-check > "$HOME/panel.log" 2>&1 &
if [ -e "$HOME/.config/autostart/gosync-desktop.desktop" ];then
  sleep 1
  dex -a -e XFCE -s "$HOME/.config/autostart" -v >"$HOME/autostart.log" 2>&1
fi
echo "Display ready for $USER"
while test ! -f "$HOME/.quitdisplay"; do sleep 2; done
rm "$HOME/.quitdisplay"
