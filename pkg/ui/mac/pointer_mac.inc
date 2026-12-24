// Right and middle mouse buttons for UiMetalView (Glitched Nova addition, see pkg/UPSTREAM.md).
// Included by shell_mac.m just before blood_ui_poll_impl, so it can use the shell's statics.
//
// EV_DOWN / EV_UP carry the button in mods bits 16..17 (ui.engine.BUTTON_SHIFT): 0 left, 1 right,
// 2 middle. A press is owned by whoever was under it until its release: Blood, or AppKit for hosted
// sibling views, the title bar and window edges. Control + left click is a right click, as on the
// rest of macOS; its release is one too, even if Control was let go first.

#define UI_PTR_BUTTON_SHIFT 16u
#define UI_PTR_OWNER_NONE   0u
#define UI_PTR_OWNER_BLOOD  1u
#define UI_PTR_OWNER_APPKIT 2u

static HostEvent shell_pointer_event(const MacShell *s, NSEvent *e, uint32_t kind, uint32_t button) {
    double inv_ui = (s->ui_scale > 0.0f) ? (1.0 / (double)s->ui_scale) : 1.0;
    NSPoint pt = [s->metal_view convertPoint:e.locationInWindow fromView:nil];
    return (HostEvent){
        .kind = kind,
        .mods = translate_mods(e.modifierFlags) | (button << UI_PTR_BUTTON_SHIFT),
        .a = (int32_t)lround(pt.x * inv_ui * 16.0),
        .b = (int32_t)lround(pt.y * inv_ui * 16.0),
        .t_ns = shell_now_ns(s),
    };
}

// 1 right, 2 middle, 0 for an event this file does not route (including buttons past the middle).
static uint32_t shell_alt_button(const MacShell *s, NSEvent *e) {
    switch (e.type) {
    case NSEventTypeRightMouseDown:
    case NSEventTypeRightMouseUp:
    case NSEventTypeRightMouseDragged:
        return 1u;
    case NSEventTypeOtherMouseDown:
    case NSEventTypeOtherMouseUp:
    case NSEventTypeOtherMouseDragged:
        return e.buttonNumber == 2 ? 2u : 0u;
    case NSEventTypeLeftMouseDown:
        return (translate_mods(e.modifierFlags) & (UI_MOD_CTRL | UI_MOD_CMD)) == UI_MOD_CTRL ? 1u : 0u;
    case NSEventTypeLeftMouseUp:
    case NSEventTypeLeftMouseDragged:
        return s->ctrl_click ? 1u : 0u;
    default:
        return 0u;
    }
}

// Routes a non-left button event. Returns true when Blood took it, or false when the caller should
// handle it as it would have (a left click) or send it to AppKit.
static bool shell_route_alt_button(MacShell *s, NSEvent *e, bool has_sibling, bool overlay_active) {
    uint32_t button = shell_alt_button(s, e);
    if (button == 0u || !s->metal_view) return false;
    NSEventType t = e.type;
    bool down = t == NSEventTypeRightMouseDown || t == NSEventTypeOtherMouseDown || t == NSEventTypeLeftMouseDown;
    bool up = t == NSEventTypeRightMouseUp || t == NSEventTypeOtherMouseUp || t == NSEventTypeLeftMouseUp;
    if (down) {
        NSView *hit = shell_hit_view(s, e.locationInWindow);
        bool over_overlay = overlay_active && hit == s->overlay_metal_view;
        bool ours = over_overlay || hit == s->metal_view
            || (hit && [hit isDescendantOf:s->metal_view] && !(has_sibling && hosted_sibling_for_view(s, hit)));
        s->alt_owner[button] = ours ? UI_PTR_OWNER_BLOOD : UI_PTR_OWNER_APPKIT;
        if (!ours) return false;
        s->ctrl_click = t == NSEventTypeLeftMouseDown;
        s->pointer_on_sibling = false;
        (void)inbox_push(s, shell_pointer_event(s, e, 4u, button));
        return true;
    }
    if (s->alt_owner[button] != UI_PTR_OWNER_BLOOD) {
        if (up) s->alt_owner[button] = UI_PTR_OWNER_NONE;
        return false;
    }
    if (!up) {
        HostEvent mv = shell_pointer_event(s, e, 3u, 0u);
        mv.mods = 0u;
        (void)inbox_push(s, mv);
        return true;
    }
    s->alt_owner[button] = UI_PTR_OWNER_NONE;
    if (t == NSEventTypeLeftMouseUp) s->ctrl_click = false;
    (void)inbox_push(s, shell_pointer_event(s, e, 5u, button));
    NSPoint pt = [s->metal_view convertPoint:e.locationInWindow fromView:nil];
    if (!NSPointInRect(pt, s->metal_view.bounds)) {
        (void)inbox_push(s, (HostEvent){ .kind = 3u, .a = -16, .b = -16, .t_ns = shell_now_ns(s) });
    }
    return true;
}

// A press Blood takes also takes the keyboard from a hosted sibling, and makes a window of an active
// app key, so a menu it opens gets the arrow keys. Call without a shell borrow.
static void shell_focus_after_alt_press(NSWindow *win, NSView *metal_view, bool is_panel, bool resign_sibling) {
    if (!win) return;
    if (!is_panel && NSApp.isActive && win.isVisible && !win.isKeyWindow) [win makeKeyAndOrderFront:nil];
    if (resign_sibling) (void)[win makeFirstResponder:metal_view];
}
