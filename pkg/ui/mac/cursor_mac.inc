// The pointer's shapes AppKit has no name for (Glitched Nova addition, see pkg/UPSTREAM.md). Included by
// shell_mac.m before ns_cursor_for.
#define UI_CURSOR_RESIZE_NWSE 5u
#define UI_CURSOR_RESIZE_NESW 6u
#define UI_CURSOR_GRAB        7u
#define UI_CURSOR_GRABBING    8u
#define UI_CURSOR_CROSSHAIR   9u

// The one of a window's corner: from macOS 15 on a public one, before it AppKit's own.
static NSCursor *diagonal_cursor(bool nwse) {
    if (@available(macOS 15.0, *)) {
        return [NSCursor frameResizeCursorFromPosition:nwse ? NSCursorFrameResizePositionTopLeft : NSCursorFrameResizePositionTopRight
                                          inDirections:NSCursorFrameResizeDirectionsAll];
    }
    SEL older = NSSelectorFromString(nwse ? @"_windowResizeNorthWestSouthEastCursor" : @"_windowResizeNorthEastSouthWestCursor");
    if (![NSCursor respondsToSelector:older]) return NSCursor.arrowCursor;
    NSCursor *(*get)(id, SEL) = (NSCursor *(*)(id, SEL))[NSCursor methodForSelector:older];
    return get(NSCursor.class, older) ?: NSCursor.arrowCursor;
}
