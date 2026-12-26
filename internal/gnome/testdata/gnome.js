// A stand-in for the parts of GNOME Shell that extension.js uses. See gnome_test.go.
let changed, app, starts, board = {};
const PRIMARY = 0, CLIPBOARD = 1;
// Everything runs one after the other without a clock, so a slow computer gives the same result.
const waiting = new Map();
let number = 0;
const later = f => {
    waiting.set(++number, f);
    return number;
};
const finish = () => {
    for (const [id, f] of waiting) { // also visits what is added meanwhile
        waiting.delete(id);
        f();
    }
};
const Meta = {SelectionType: {SELECTION_PRIMARY: PRIMARY, SELECTION_CLIPBOARD: CLIPBOARD}};
const own = (type, text) => {
    board[type] = text;
    later(() => changed(null, type));
};
const St = {ClipboardType: {PRIMARY, CLIPBOARD}, Clipboard: {get_default: () => ({
    get_text: (type, done) => later(() => done(null, board[type])),
    set_text: own,
})}};
const Clutter = {ModifierType: {BUTTON1_MASK: 256}};
// "khmer-font decode", for one piece only. Everything else stays, as in the real program.
const Gio = {Cancellable: class { cancel() {} }, SubprocessFlags: {}, IOErrorEnum: {}, Subprocess: {new: () => ({
    communicate_utf8_async(text, _cancel, done) {
        if (++starts > 20)
            throw new Error('khmer-font is started without end');
        const out = text.replaceAll('\u{100000}', '\u1780');
        later(() => done({communicate_utf8_finish: () => [true, out], get_successful: () => true}));
    },
})}};
const GLib = {
    SOURCE_CONTINUE: true, SOURCE_REMOVE: false, source_remove: id => waiting.delete(id),
    get_home_dir: () => '', build_filenamev: parts => parts.join('/'),
    timeout_add: (_priority, _ms, done) => later(done),
};
const logError = error => { throw error; };
const global = {get_pointer: () => [0, 0, 0], display: {
    get focus_window() { return {get_wm_class: () => app, get_monitor: () => 0}; },
    get_selection: () => ({connect: (_name, f) => (changed = f, 1), disconnect() {}}),
}};

// The "Copied" message: count how often it appears.
let said = 0, shown = 0, held = 0; // labels on screen, and fullscreen holds
St.Label = class {
    get_preferred_width() { return [0, 80]; }
    get_preferred_height() { return [0, 30]; }
    set_position() {}
    ease({onComplete}) { if (onComplete) later(onComplete); }
    destroy() { shown--; }
};
const Main = {uiGroup: {add_child: () => { said++; shown++; }}, layoutManager: {monitors: [{x: 0, y: 0, width: 800, height: 600}]}};
global.display.get_current_monitor = () => 0;
global.compositor = {disable_unredirect: () => held++, enable_unredirect: () => held--};

// EXTENSION

const extension = new KhmerCopy();
extension.enable();
const cases = [ // app, where the text goes, the text, what the clipboard must hold
    ['kitty', PRIMARY, 'hi', 'hi'],
    ['kitty', PRIMARY, '\u{100000}', '\u1780'],
    ['kitty', CLIPBOARD, '\u{100000}', '\u1780'],
    ['kitty', PRIMARY, '\u{10F000}', '\u{10F000}'], // the preview in khmer-font's menu
    ['kitty', CLIPBOARD, '\u{10F000}', '\u{10F000}'],
    ['firefox', PRIMARY, 'no', 'old'],
    ['firefox', CLIPBOARD, '\u{100000}', '\u{100000}'],
];
for (const [i, [name, type, text, want]] of cases.entries()) {
    app = 'firefox';
    own(CLIPBOARD, 'old');
    finish();
    app = name;
    starts = 0;
    said = 0;
    own(type, text);
    finish();
    const copied = name === 'kitty' && type === PRIMARY ? 1 : 0; // only a selection is announced
    if (said !== copied) {
        console.log(`case ${i}: "Copied" appeared ${said} times, want ${copied}`);
        process.exitCode = 1;
    }
    if (board[CLIPBOARD] !== want) {
        console.log(`case ${i}: the clipboard holds ${JSON.stringify(board[CLIPBOARD])}, want ${JSON.stringify(want)}`);
        process.exitCode = 1;
    }
}

// Switching the extension off while the message shows must leave nothing behind.
extension._show();
extension._show();
if (shown !== 1 || held !== 1)
    throw new Error(`two messages in a row: ${shown} on screen, ${held} holds, want 1 and 1`);
extension.disable();
if (shown !== 0 || held !== 0) // checked before the timers run, which would hide it too
    throw new Error(`after switching off: ${shown} on screen, ${held} holds`);
finish();
