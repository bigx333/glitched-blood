// Resizing a window by its edge from the app's own loop (Glitched Nova addition, see pkg/UPSTREAM.md).
// Included by shell_mac.m before its views.
//
// AppKit follows such a drag in a loop of its own, inside the event that started it, and the app's loop
// stands still until the button is let go: views can be laid out again there, but not drawn anew, so
// one that asks the window's size, `View.on_size`, or shows a page keeps its old layout. AppKit still
// decides what counts as an edge. As its loop starts, a release posted ahead of the real events ends it,
// and the drags that follow come to the app's loop, which moves the window and draws each size whole.

enum { RESIZE_LEFT = 1, RESIZE_RIGHT = 2, RESIZE_TOP = 4, RESIZE_BOTTOM = 8 };

// How far AppKit's edges reach into a window and out of it, and its corners along an edge (macOS 26).
#define RESIZE_REACH  8.0
#define RESIZE_CORNER 16.0

static struct {
    uint64_t handle; // 0 when no window is being resized.
    uint32_t edges;
    NSRect   from;
    NSPoint  at, now;
    bool     moved, even;
} g_resize;
static NSCursor *g_resize_cursor;
static struct { NSInteger window; NSPoint at; } g_resize_press; // Where the button went down last.

// Where an event happened on the screen. The window it names may have moved since, so not from there.
static NSPoint resize_point(NSEvent *e) {
    CGEventRef cg = e.CGEvent;
    if (!cg) return NSEvent.mouseLocation;
    CGPoint p = CGEventGetLocation(cg);
    return NSMakePoint(p.x, NSMaxY(NSScreen.screens.firstObject.frame) - p.y);
}

static uint32_t resize_edges(NSRect f, NSPoint p) {
    double l = p.x - NSMinX(f), r = NSMaxX(f) - p.x, b = p.y - NSMinY(f), t = NSMaxY(f) - p.y;
    bool side = l <= RESIZE_REACH || r <= RESIZE_REACH, end = b <= RESIZE_REACH || t <= RESIZE_REACH;
    if (!side && !end) return 0u;
    uint32_t edges = 0u;
    if (side || l <= RESIZE_CORNER || r <= RESIZE_CORNER) edges |= l < r ? RESIZE_LEFT : RESIZE_RIGHT;
    if (end || b <= RESIZE_CORNER || t <= RESIZE_CORNER) edges |= b < t ? RESIZE_BOTTOM : RESIZE_TOP;
    return edges;
}

static void resize_note_press(NSEvent *e) {
    if (e.type != NSEventTypeLeftMouseDown) return;
    g_resize_press.window = e.windowNumber;
    g_resize_press.at = resize_point(e);
}

// Takes over the resize AppKit is about to follow for `win`, if a press on its edge started it: with that
// press, or, on macOS 14, with the first drag after it.
static void resize_begin(uint64_t handle, NSWindow *win) {
    NSEvent *e = NSApp.currentEvent;
    if (!tl_live_poll.in_appkit_send || tl_live_poll.in_callback || !win || e.window != win) return;
    bool dragged = e.type == NSEventTypeLeftMouseDragged && g_resize_press.window == win.windowNumber;
    if (e.type != NSEventTypeLeftMouseDown && !dragged) return;
    NSPoint at = dragged ? g_resize_press.at : resize_point(e);
    uint32_t edges = resize_edges(win.frame, at);
    NSEvent *up = edges ? [NSEvent mouseEventWithType:NSEventTypeLeftMouseUp location:e.locationInWindow modifierFlags:0
        timestamp:e.timestamp windowNumber:win.windowNumber context:nil eventNumber:e.eventNumber clickCount:1 pressure:0.0f] : nil;
    if (!up) return;
    g_resize.handle = handle;
    g_resize.edges = edges;
    g_resize.from = win.frame;
    g_resize.at = at;
    g_resize.now = resize_point(e);
    g_resize.moved = dragged;
    g_resize_cursor = NSCursor.currentSystemCursor;
    [NSApp postEvent:up atStart:YES];
}

static NSRect resize_frame(NSWindow *win) {
    NSRect f = g_resize.from;
    double dx = g_resize.now.x - g_resize.at.x, dy = g_resize.now.y - g_resize.at.y;
    uint32_t edges = g_resize.edges;
    double w = f.size.width, h = f.size.height, both = g_resize.even ? 2.0 : 1.0;
    if (edges & RESIZE_RIGHT) w += dx * both;
    if (edges & RESIZE_LEFT) w -= dx * both;
    if (edges & RESIZE_TOP) h += dy * both;
    if (edges & RESIZE_BOTTOM) h -= dy * both;
    NSSize least = [win frameRectForContentRect:(NSRect){ .size = win.contentMinSize }].size;
    w = MIN(MAX(w, MAX(MAX(win.minSize.width, least.width), 40.0)), win.maxSize.width);
    h = MIN(MAX(h, MAX(MAX(win.minSize.height, least.height), 40.0)), win.maxSize.height);
    if ((edges & RESIZE_TOP) && !g_resize.even) {
        // Not under the menu bar.
        double top = win.screen ? NSMaxY(win.screen.visibleFrame) : INFINITY;
        if (NSMinY(f) + h > top && NSMaxY(f) <= top) h = top - NSMinY(f);
    }
    // The side across from the dragged one stays; with Option, the middle does.
    if (g_resize.even) f.origin = NSMakePoint(NSMidX(f) - w / 2.0, NSMidY(f) - h / 2.0);
    else {
        if (edges & RESIZE_LEFT) f.origin.x = NSMaxX(f) - w;
        if (edges & RESIZE_BOTTOM) f.origin.y = NSMaxY(f) - h;
    }
    f.size = NSMakeSize(w, h);
    return [win backingAlignedRect:f options:NSAlignAllEdgesNearest];
}

// Moves the window to `f` as a drag of AppKit's own does. AppKit keeps the frame someone left a window at
// for each screen, and puts it back there after full screen or a change of the displays. It takes frames
// set by the program for its own doing and forgets them, unless it was told that a resize begins.
static void resize_keep(NSWindow *win, NSRect f) {
    SEL begins = NSSelectorFromString(@"_windowLayoutWillResize"), keep = NSSelectorFromString(@"_saveWindowLayoutForScreenLayout");
    bool known = [win respondsToSelector:begins] && [win respondsToSelector:keep];
    if (known) ((void (*)(id, SEL))[win methodForSelector:begins])(win, begins);
    if (!NSEqualRects(f, win.frame)) [win setFrame:f display:NO];
    if (known) ((void (*)(id, SEL))[win methodForSelector:keep])(win, keep);
}

static void resize_end(NSWindow *win) {
    g_resize.handle = 0uLL;
    g_resize_cursor = nil;
    for (NSView *v in win.contentView.subviews) [win invalidateCursorRectsForView:v];
}

static void resize_apply(void);

// Ends the resize where the pointer was last. At once, as the next event is only read after this one: a
// move or a press that is waiting already finds the window as it was left.
static void resize_let_go(void) {
    g_resize.edges |= 1u << 31;
    g_resize.moved = true;
    resize_apply();
}

// Whether `e` belongs to the resize being followed, which then keeps it.
static bool resize_event(uint64_t handle, NSEvent *e) {
    if (g_resize.handle == 0uLL || g_resize.handle != handle) return false;
    NSEventType t = e.type;
    if (t == NSEventTypeLeftMouseDragged || t == NSEventTypeLeftMouseUp) {
        g_resize.now = resize_point(e);
        g_resize.even = (e.modifierFlags & NSEventModifierFlagOption) != 0;
        g_resize.moved = true;
        if (t == NSEventTypeLeftMouseUp) resize_let_go();
        return true;
    }
    // The button was let go where no one told us.
    if (t == NSEventTypeMouseMoved || t == NSEventTypeLeftMouseDown) resize_let_go();
    return false;
}

// Moves the window to where the events of one turn of the loop left the pointer.
static void resize_apply(void) {
    if (g_resize.handle == 0uLL || !g_resize.moved) return;
    g_resize.moved = false;
    NSWindow *win = nil;
    {
        BORROW_SHELL(s, g_resize.handle);
        win = s ? s->window : nil;
    }
    if (!win) { g_resize.handle = 0uLL; return; }
    [g_resize_cursor set];
    bool last = (g_resize.edges & (1u << 31)) != 0u;
    NSRect f = resize_frame(win);
    if (last) resize_keep(win, f);
    else if (!NSEqualRects(f, win.frame)) [win setFrame:f display:NO];
    if (last) resize_end(win);
}
