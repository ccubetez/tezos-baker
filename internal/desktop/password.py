# Отдельный системный диалог. В stdout записываем только ответ для Octez.
import os
import sys
import json
import gi

gi.require_version("Gtk", "3.0")
from gi.repository import Gtk

labels = json.loads(sys.argv[1])
dialog = Gtk.Dialog(title=labels["title"], modal=True)
dialog.set_resizable(False)
dialog.add_button(labels["cancel"], Gtk.ResponseType.CANCEL)
dialog.add_button(labels["create"], Gtk.ResponseType.OK)
dialog.set_default_response(Gtk.ResponseType.OK)

box = dialog.get_content_area()
box.set_border_width(20)
box.set_spacing(12)
title = Gtk.Label(xalign=0)
title.set_markup("<b>" + labels["new"] + "</b>")
box.add(title)
note = Gtk.Label(label=labels["instructions"], xalign=0)
note.set_line_wrap(True)
note.set_max_width_chars(58)
box.add(note)

def field(placeholder):
    entry = Gtk.Entry()
    entry.set_visibility(False)
    entry.set_input_purpose(Gtk.InputPurpose.PASSWORD)
    entry.set_placeholder_text(placeholder)
    box.add(entry)
    return entry

first = field(labels["first"])
second = field(labels["second"])
first.connect("activate", lambda _: second.grab_focus())
second.set_activates_default(True)
error = Gtk.Label(xalign=0)
box.add(error)
dialog.show_all()
first.grab_focus()
dialog.present()
while dialog.run() == Gtk.ResponseType.OK:
    password = first.get_text()
    if not 12 <= len(password) <= 128 or not password.strip() or any(
        ord(ch) < 32 or ord(ch) == 127 for ch in password
    ):
        error.set_text(labels["length"])
        first.grab_focus()
    elif password != second.get_text():
        error.set_text(labels["mismatch"])
        second.set_text("")
        second.grab_focus()
    else:
        if os.isatty(1):
            sys.exit(1)
        data = b"K" + (password.encode("utf-8") + b"\n") * 2
        sys.stdout.buffer.write(data)
        sys.stdout.buffer.flush()
        break
else:
    # Явная отмена. Если процесс завершился без ответа, это ошибка.
    sys.stdout.buffer.write(b"C")
    sys.stdout.buffer.flush()
dialog.destroy()
