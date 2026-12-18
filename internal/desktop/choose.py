import sys
import json
import gi
gi.require_version("Gtk", "3.0")
from gi.repository import Gtk

labels = json.loads(sys.argv[1])
dialog = Gtk.FileChooserDialog(
    title=labels["folder"],
    action=Gtk.FileChooserAction.SELECT_FOLDER,
)
dialog.add_buttons(labels["cancel"], Gtk.ResponseType.CANCEL, labels["choose"], Gtk.ResponseType.OK)
dialog.set_local_only(True)
if dialog.run() == Gtk.ResponseType.OK:
    print(dialog.get_filename() or "")
dialog.destroy()
