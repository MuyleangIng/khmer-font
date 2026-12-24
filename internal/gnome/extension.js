// Installed by "khmer-font copy --auto on", removed by "khmer-font copy --auto off".
//
// Selecting text in a terminal copies it, and Khmer that khmer-font drew with its own
// pieces reaches the clipboard as normal Khmer. A Wayland program cannot watch the
// clipboard of GNOME from outside, so this has to run inside GNOME Shell.

import Clutter from 'gi://Clutter';
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';
import Meta from 'gi://Meta';
import St from 'gi://St';
import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import {Extension} from 'resource:///org/gnome/shell/extensions/extension.js';

// Only selections in these windows are copied. In other apps, selecting stays selecting.
const TERMINALS = /^(org\.gnome\.(ptyxis(\.devel)?|terminal|console)|gnome-terminal-server|kgx|kitty|alacritty|com\.mitchellh\.ghostty|org\.wezfurlong\.wezterm|org\.kde\.konsole|foot(client)?|xfce4-terminal)$/i;
const PIECES = /[\u{100000}-\u{10FFFD}]/u; // the characters khmer-font draws with
const SETTLE = 250; // ms without a change before a selection counts as finished
const SHOWN = 900; // ms the "Copied" message stays

// Fullscreen windows may go straight to the screen, past what the Shell draws on top.
// Every call with false needs one with true.
function redirect(allowed) {
    const name = allowed ? 'enable_unredirect' : 'disable_unredirect';
    if (global.compositor?.[name])
        global.compositor[name]();
    else
        Meta[`${name}_for_display`](global.display); // GNOME 45 to 47
}

export default class KhmerCopy extends Extension {
    enable() {
        this._clipboard = St.Clipboard.get_default();
        this._latest = 0;
        this._timer = 0;
        this._cancel = new Gio.Cancellable();
        this._selection = global.display.get_selection();
        this._changed = this._selection.connect('owner-changed', (_selection, type) => {
            if (type === Meta.SelectionType.SELECTION_PRIMARY)
                this._selected();
            else if (type === Meta.SelectionType.SELECTION_CLIPBOARD)
                this._copied();
        });
    }

    disable() {
        this._selection.disconnect(this._changed);
        if (this._timer)
            GLib.source_remove(this._timer);
        this._cancel.cancel();
        this._timer = 0;
        this._hide();
        this._selection = this._clipboard = this._cancel = null;
    }

    _inTerminal() {
        return TERMINALS.test(global.display.focus_window?.get_wm_class() ?? '');
    }

    // Something was selected: copy it once the mouse button is up.
    _selected() {
        if (!this._inTerminal())
            return;
        if (this._timer)
            GLib.source_remove(this._timer);
        this._timer = GLib.timeout_add(GLib.PRIORITY_DEFAULT, SETTLE, () => {
            const [, , buttons] = global.get_pointer();
            if (buttons & Clutter.ModifierType.BUTTON1_MASK)
                return GLib.SOURCE_CONTINUE; // still dragging
            this._timer = 0;
            const ticket = ++this._latest;
            this._clipboard.get_text(St.ClipboardType.PRIMARY, (_clipboard, text) => {
                if (text?.trim())
                    this._put(text, ticket, true);
            });
            return GLib.SOURCE_REMOVE;
        });
    }

    // Something was copied in a terminal: repair it if it holds pieces. Other apps use the
    // same characters for symbols of their own.
    _copied() {
        const ticket = ++this._latest;
        if (!this._inTerminal())
            return;
        this._clipboard?.get_text(St.ClipboardType.CLIPBOARD, (_clipboard, text) => {
            if (text && PIECES.test(text))
                this._put(text, ticket, false);
        });
    }

    // Say "Copied" at the bottom of the screen for a moment. Clicks go through it.
    _show() {
        this._hide();
        const label = this._label = new St.Label({text: 'Copied', style_class: 'osd-window'});
        Main.uiGroup.add_child(label);
        redirect(false); // or a fullscreen terminal is drawn over the message
        // The terminal's screen: the pointer can be on another one.
        const screen = Main.layoutManager.monitors[
            global.display.focus_window?.get_monitor() ?? global.display.get_current_monitor()];
        if (!screen) {
            this._hide();
            return;
        }
        const [, width] = label.get_preferred_width(-1);
        const [, height] = label.get_preferred_height(width);
        label.set_position(Math.round(screen.x + (screen.width - width) / 2),
            Math.round(screen.y + screen.height - height - 96));
        label.opacity = 0;
        label.ease({opacity: 255, duration: 120});
        this._fade = GLib.timeout_add(GLib.PRIORITY_DEFAULT, SHOWN, () => {
            this._fade = 0;
            label.ease({opacity: 0, duration: 200, onComplete: () => this._hide()});
            return GLib.SOURCE_REMOVE;
        });
    }

    _hide() {
        if (this._fade)
            GLib.source_remove(this._fade);
        this._fade = 0;
        if (this._label) {
            redirect(true);
            this._label.destroy();
        }
        this._label = null;
    }

    // Put text on the clipboard, unless something newer arrived in the meantime. What is
    // already on the clipboard (selected is false) is only written again when the repair
    // changed it: writing makes GNOME call _copied, so it would go on forever.
    _put(text, ticket, selected) {
        const set = value => {
            if (ticket !== this._latest || !this._clipboard)
                return;
            this._clipboard.set_text(St.ClipboardType.CLIPBOARD, value);
            if (selected)
                this._show(); // without it nobody can tell that selecting copied
        };
        if (!PIECES.test(text)) {
            set(text);
            return;
        }
        const program = GLib.build_filenamev(
            [GLib.get_home_dir(), '.local', 'share', 'khmer-font', 'bin', 'khmer-font']);
        try {
            const decode = Gio.Subprocess.new([program, 'decode'],
                Gio.SubprocessFlags.STDIN_PIPE | Gio.SubprocessFlags.STDOUT_PIPE);
            decode.communicate_utf8_async(text, this._cancel, (process, result) => {
                try {
                    const [, out] = process.communicate_utf8_finish(result);
                    if (process.get_successful() && (selected || out !== text))
                        set(out);
                } catch (error) {
                    if (!error.matches(Gio.IOErrorEnum, Gio.IOErrorEnum.CANCELLED))
                        logError(error);
                }
            });
        } catch (error) {
            logError(error); // khmer-font is gone: leave the clipboard as it is
        }
    }
}
