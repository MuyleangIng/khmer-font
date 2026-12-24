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
    get focus_window() { return {get_wm_class: () => app}; },
    get_selection: () => ({connect: (_name, f) => (changed = f, 1), disconnect() {}}),
}};

// EXTENSION

new KhmerCopy().enable();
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
    own(type, text);
    finish();
    if (board[CLIPBOARD] !== want) {
        console.log(`case ${i}: the clipboard holds ${JSON.stringify(board[CLIPBOARD])}, want ${JSON.stringify(want)}`);
        process.exitCode = 1;
    }
}
