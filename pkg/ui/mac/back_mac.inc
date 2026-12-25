// Back and Forward (Glitched Nova addition, see pkg/UPSTREAM.md), as MyGo's macOS host has them: a mouse's
// side buttons, swipeWithEvent:'s swipes, which touchpads set to three fingers and the software of some mice
// send, and, told by a bit of the wheel's events, two-finger swipes between pages (back.blood).
// Included by shell_mac.m before the poll loop.
#define UI_KEY_BACK    0xF7F0
#define UI_KEY_FORWARD 0xF7F1
#define UI_WHEEL_SWIPE (1u << 23)

static void back_push(MacShell *s, bool back, bool down, uint32_t mods, uint64_t ts) {
    inbox_push(s, (HostEvent){ .kind = down ? 7u : UI_EV_KEY_UP, .mods = mods, .a = back ? UI_KEY_BACK : UI_KEY_FORWARD, .t_ns = ts });
}

// Whether `e` is one of them, and sent on as a key.
static bool back_event(MacShell *s, NSEvent *e, uint64_t ts) {
    const uint32_t mods = translate_mods(e.modifierFlags);
    switch (e.type) {
    case NSEventTypeOtherMouseDown:
    case NSEventTypeOtherMouseUp:
        if (e.buttonNumber != 3 && e.buttonNumber != 4) return false;
        back_push(s, e.buttonNumber == 3, e.type == NSEventTypeOtherMouseDown, mods, ts);
        return true;
    case NSEventTypeOtherMouseDragged:
        return e.buttonNumber == 3 || e.buttonNumber == 4;
    case NSEventTypeSwipe:
        // To the left, as WebKit reads it, is back; up or down is neither.
        if (e.deltaX == 0.0) return false;
        back_push(s, e.deltaX > 0.0, true, mods, ts);
        back_push(s, e.deltaX > 0.0, false, mods, ts);
        return true;
    default:
        return false;
    }
}

// The bit for a wheel event of a gesture begun while the touchpad swipes between pages with two fingers
// (System Settings, Trackpad, More Gestures). AppKit sends only the scroll for those.
static uint32_t back_wheel_bit(NSEvent *e) {
    static bool on = false;
    if (!e.hasPreciseScrollingDeltas || e.phase == NSEventPhaseNone) return 0u;
    if (e.phase & NSEventPhaseBegan) on = NSEvent.isSwipeTrackingFromScrollEventsEnabled;
    return on && (e.phase & (NSEventPhaseBegan | NSEventPhaseChanged | NSEventPhaseEnded | NSEventPhaseCancelled)) ? UI_WHEEL_SWIPE : 0u;
}
