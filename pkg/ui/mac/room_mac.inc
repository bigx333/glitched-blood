// No event is lost between AppKit and the engine (Glitched Nova addition, see pkg/UPSTREAM.md). Included by
// shell_mac.m before the poll loop.
//
// A window's inbox holds 255 events and 16 committed texts, and drops what doesn't fit: letters, when a
// frame takes long and somebody, or a program that types for them, goes on. So the loop takes no more
// events from AppKit than there's room for; they wait in its queue, in order, for the next turn.
#define ROOM_EVENTS  8u // As many as one event of AppKit's may become.
#define ROOM_COMMITS 2u

// Asked of the window that's read, before the first event of a turn, and then of the one each went to: a window
// that nobody reads mustn't keep the others' events back.
static bool inbox_has_room(uint64_t handle) {
    if (app_pick_waits()) return false;
    BORROW_SHELL(s, handle);
    if (!s) return true;
    pthread_mutex_lock(&s->mu);
    bool room = inbox_free_locked(s) >= ROOM_EVENTS && s->ime_commits.count + ROOM_COMMITS <= UI_IME_COMMIT_MAX;
    pthread_mutex_unlock(&s->mu);
    return room;
}

// Text reaches an input method only through the view with AppKit's focus. A page that is covered or hidden may
// have it still, while the keys are the engine's already.
static void keys_need_focus(NSView *mv) {
    NSWindow *win = mv.window;
    if (win && win.firstResponder != mv) (void)[win makeFirstResponder:mv];
}
