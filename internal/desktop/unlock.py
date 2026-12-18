# Системное окно ввода. Ответ уходит в анонимный канал Octez.
import os
import sys
import json
import gi

gi.require_version("Gtk", "3.0")
from gi.repository import Gtk

if os.isatty(1):
    sys.exit(1)

labels = json.loads(sys.argv[1])
dialog = Gtk.Dialog(title=labels["title"] + " · " + labels["signer"], modal=True)
dialog.set_resizable(False)
dialog.add_button(labels["cancel"], Gtk.ResponseType.CANCEL)
dialog.add_button(labels["start"], Gtk.ResponseType.OK)
dialog.set_default_response(Gtk.ResponseType.OK)

box = dialog.get_content_area()
box.set_border_width(20)
box.set_spacing(12)
note = Gtk.Label(label=labels["unlock"], xalign=0)
note.set_line_wrap(True)
note.set_max_width_chars(58)
box.add(note)
entry = Gtk.Entry()
entry.set_visibility(False)
entry.set_input_purpose(Gtk.InputPurpose.PASSWORD)
entry.set_placeholder_text(labels["password"])
entry.set_activates_default(True)
box.add(entry)
dialog.show_all()
entry.grab_focus()
dialog.present()
data = b"C"
if dialog.run() == Gtk.ResponseType.OK:
    password = entry.get_text()
    if password.strip() and len(password) <= 128 and all(
        ord(ch) >= 32 and ord(ch) != 127 for ch in password
    ):
        data = b"K" + password.encode("utf-8") + b"\n"
    else:
        data = b"E"
dialog.destroy()
sys.stdout.buffer.write(data)
sys.stdout.buffer.flush()
