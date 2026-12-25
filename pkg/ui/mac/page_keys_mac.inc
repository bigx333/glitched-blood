// The keys a page leaves (Glitched Nova addition, see pkg/UPSTREAM.md). A page with the keyboard gets every key
// first, those with Command too. WebKit sends one the page has no use for up the responder chain, where the view
// that holds the page gives it back here, some time later. The engine then runs a shortcut that has these keys
// (UI_MOD_LEFT), and nothing else: what is typed into a page isn't for the field that had the focus before.
// Included by shell_mac.m before the poll loop.
//
// Only one of the two has the keyboard, and shows it. When a page gets it, by a press or from the app, the engine's
// control loses the focus, as MyGo's goes to the page's element. And whatever gets the engine's focus while a page
// has the keyboard, as the shell does by a shortcut, takes it from the page. While something lies over all of the
// page, such as the palette, that only waits: the page has the keyboard again after, unless something else has the
// focus by then.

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

static void page_has_keys(MacShell *s) {
    s->focus_began = 0uLL;
    s->focus_shown = false;
    inbox_push(s, (HostEvent){ .kind = UI_EV_A11Y_ACTION, .mods = UI_A11Y_ACT_FOCUS, .t_ns = shell_now_ns(s) });
}

// After AppKit has had the press: one that only brings the window to the front leaves the keyboard where it was.
static void page_pressed(uint64_t handle) {
    BORROW_SHELL(s, handle);
    NSResponder *first = s && s->window ? s->window.firstResponder : nil;
    if ([first isKindOfClass:NSView.class] && hosted_sibling_root(s, (NSView *)first)) {
        s->page_had = true;
        page_has_keys(s);
    }
}

// A menu lets the pointer by to the page beside it, but closes when the page is pressed.
static void tell_press_by(MacShell *s, uint64_t handle, NSEvent *e) {
    if (e.type != NSEventTypeLeftMouseDown && e.type != NSEventTypeRightMouseDown && e.type != NSEventTypeOtherMouseDown) return;
    if (!s->metal_view || !hosted_sibling_root(s, shell_hit_view(s, e.locationInWindow))) return;
    uint32_t what = 0u;
    (void)shell_overlay_hits_point(handle, [s->metal_view convertPoint:e.locationInWindow fromView:nil], true, false, s->metal_view.bounds, &what);
    if ((what & 1u) == 0u) return;
    HostEvent ev = shell_pointer_event(s, e, 4u, 0u);
    ev.mods |= UI_MOD_LEFT;
    (void)inbox_push(s, ev);
}

// What gets the focus may lie in something that fades in, so that nothing covers the page in the first frame yet. So a
// frame tells only once nothing moves, or some frames later.
#define FOCUS_SETTLES_NS 50000000uLL

static void focus_frame(MacShell *s, uint32_t mark, bool moving) {
    if (mark != s->focus_mark) {
        s->focus_mark = mark;
        s->focus_began = mark != 0u ? shell_now_ns(s) : 0uLL;
        s->focus_shown = false;
    }
    if (s->focus_began != 0uLL && (!moving || shell_now_ns(s) - s->focus_began >= FOCUS_SETTLES_NS)) {
        s->focus_began = 0uLL;
        s->focus_shown = true;
    }
}

// Typing into what lies over a page needs the window's own view (`keys_need_focus`), which has the keyboard from the
// page only as a loan.
static void keys_are_lent(MacShell *s) {
    NSResponder *first = s->window.firstResponder;
    if (first != s->metal_view && [first isKindOfClass:NSView.class] && hosted_sibling_root(s, (NSView *)first)) s->keys_lent = (NSView *)first;
}

// Gives what is to have a lent keyboard now, or nil if that's right already.
static NSView *lent_keys(MacShell *s) {
    NSView *page = s->keys_lent, *root = page.window == s->window ? hosted_sibling_root(s, page) : nil;
    if (!root || s->window.firstResponder != s->metal_view) {
        s->keys_lent = nil; // The page is gone, or something else took the keyboard.
        return nil;
    }
    if (shell_overlay_blocks_view(s, s->overlay_metal_view && !s->overlay_metal_view.isHidden, root)) return nil;
    if (s->focus_mark == 0u) {
        s->keys_lent = nil;
        s->page_had = true;
        return page;
    }
    if (s->focus_shown) s->keys_lent = nil; // It closed for something else that has the focus.
    return nil;
}

static void page_keys_turn(uint64_t handle) {
    NSWindow *win = nil;
    NSView *mv = nil;
    {
        BORROW_SHELL(s, handle);
        if (!s || s->headless || !s->window || !s->metal_view) return;
        if (s->keys_lent) {
            mv = lent_keys(s);
            if (!mv) return;
            win = s->window;
        }
    }
    if (mv) {
        (void)[win makeFirstResponder:mv];
        return;
    }
    {
        BORROW_SHELL(s, handle);
        if (!s) return;
        NSResponder *first = s->window.firstResponder;
        NSView *page = [first isKindOfClass:NSView.class] ? hosted_sibling_root(s, (NSView *)first) : nil;
        const bool had = s->page_had;
        s->page_had = page != nil;
        if (!page) {
            s->focus_shown = false;
            return;
        }
        if (!had) {
            page_has_keys(s);
            return;
        }
        if (!s->focus_shown || shell_overlay_blocks_view(s, s->overlay_metal_view && !s->overlay_metal_view.isHidden, page)) return;
        s->focus_shown = false;
        s->page_had = false;
        win = s->window;
        mv = s->metal_view;
    }
    (void)[win makeFirstResponder:mv];
}
