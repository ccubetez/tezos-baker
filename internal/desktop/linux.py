# WebKitGTK. URL и команды контроллера читаем только из stdin.
import sys
import os
from urllib.parse import urlsplit
import gi
gi.require_version("Gtk", "3.0")
try:
    gi.require_version("WebKit2", "4.1")
except ValueError:
    gi.require_version("WebKit2", "4.0")
from gi.repository import Gtk, Gdk, WebKit2, GLib

url = sys.stdin.readline().rstrip("\n")
local = urlsplit(url).netloc
GLib.set_application_name("Tezos Baker")
GLib.set_prgname("tezos-baker")
window = Gtk.Window(title="Tezos Baker · " + sys.argv[1])
window.set_default_size(1180, 800)
window.set_position(Gtk.WindowPosition.CENTER)
window.set_icon_name("tezos-baker")
window.connect("delete-event", Gtk.Widget.hide_on_delete)
window.connect("destroy", Gtk.main_quit)
view = WebKit2.WebView.new_with_context(WebKit2.WebContext.new_ephemeral())
window.add(view)

def show(*args):
    window.show_all()
    window.deiconify()
    window.present()

def key_press(_widget, event):
    if event.state & Gdk.ModifierType.CONTROL_MASK and event.keyval == Gdk.KEY_w:
        window.hide()
        return True
    return False

def policy(_view, decision, kind):
    if kind == WebKit2.PolicyDecisionType.NEW_WINDOW_ACTION:
        decision.ignore()
        return True
    if kind == WebKit2.PolicyDecisionType.NAVIGATION_ACTION:
        target = urlsplit(decision.get_navigation_action().get_request().get_uri())
        if target.scheme != "http" or target.netloc != local:
            decision.ignore()
            return True
    return False

def receive(fd, condition):
    if condition & (GLib.IO_HUP | GLib.IO_ERR) or not os.read(fd, 4096):
        Gtk.main_quit()
        return False
    show()
    return True

def loaded(_view, event):
    if event == WebKit2.LoadEvent.FINISHED:
        print("ready", flush=True)

window.connect("key-press-event", key_press)
view.connect("decide-policy", policy)
view.connect("load-changed", loaded)
view.connect("web-process-terminated", lambda *_args: Gtk.main_quit())
# Некоторые среды рабочего стола не поддерживают трей.
if hasattr(Gtk, "StatusIcon"):
    tray = Gtk.StatusIcon.new_from_icon_name("network-server")
    tray.set_tooltip_text("Tezos Baker · " + sys.argv[1])
    tray.connect("activate", show)
    tray.set_visible(True)
GLib.io_add_watch(sys.stdin.fileno(), GLib.PRIORITY_DEFAULT,
                  GLib.IO_IN | GLib.IO_HUP | GLib.IO_ERR, receive)
view.load_uri(url)
show()
Gtk.main()
