// The keys a page leaves (Glitched Nova addition, see pkg/UPSTREAM.md). A page with the keyboard gets every key
// first, those with Command too. WebKit sends one the page has no use for up the responder chain, where the view
// that holds the page gives it back here, some time later. The engine then runs a shortcut that has these keys
// (UI_MOD_LEFT), and nothing else: what is typed into a page isn't for the field that had the focus before.
// Included by shell_mac.m before the poll loop.

@implementation UiSurfaceHost (Keys)
+ (BOOL)keyLeft:(NSEvent *)e in:(NSView *)view {
    if (e && e.keyCode == kVK_Tab) return NO; // WebKit goes from one element to the next with it.
    uint32_t mods = e ? translate_mods(e.modifierFlags) : 0u;
    int32_t key = e ? named_key_code(e.keyCode) : named_key_code(kVK_Escape);
    if (key == 0 && (mods & (1u | 4u | 8u)) != 0u) {
        NSString *base = [e charactersByApplyingModifiers:0];
        uint32_t ch = first_scalar(base.length ? base : e.charactersIgnoringModifiers);
        if (ch >= 'A' && ch <= 'Z') ch += 32u;
        if (ch >= 32u && ch < 0xF700u) key = (int32_t)ch;
    }
    if (key == 0) return YES; // A letter: no shortcut, and no beep either, as in any browser.
    uint64_t handle = 0uLL;
    MacShell *s __attribute__((cleanup(shell_borrow_cleanup))) = borrow_shell_for_nswindow(view.window, &handle);
    if (!s) return NO;
    inbox_push(s, (HostEvent){ .kind = 7u, .mods = mods | UI_MOD_LEFT | (e && e.isARepeat ? UI_MOD_REPEAT : 0u), .a = key, .b = e ? (int32_t)e.keyCode : kVK_Escape, .t_ns = shell_now_ns(s) });
    post_wakeup_event();
    return YES;
}
@end
