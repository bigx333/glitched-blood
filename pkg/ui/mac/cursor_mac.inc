// The pointer's shapes AppKit has no name for (Glitched Nova addition, see pkg/UPSTREAM.md). Included by
// shell_mac.m before ns_cursor_for.
#import <objc/runtime.h>

#define UI_CURSOR_RESIZE_NWSE 5u
#define UI_CURSOR_RESIZE_NESW 6u
#define UI_CURSOR_GRAB        7u
#define UI_CURSOR_GRABBING    8u
#define UI_CURSOR_CROSSHAIR   9u
#define UI_CURSOR_NAMED      10u // From here on by the names below.

// The others, in the order of `ui.PointerCursor`, and what to show where the system lacks one, as in MyGo.
static const char *const g_named_cursors[][2] = {
    { "contextualMenuCursor", NULL }, { "_helpCursor", NULL }, { "busyButClickableCursor", NULL },
    { "_waitCursor", "busyButClickableCursor" }, { "_cellCursor", "crosshairCursor" },
    { "IBeamCursorForVerticalLayout", NULL }, { "dragLinkCursor", NULL }, { "dragCopyCursor", NULL },
    { "operationNotAllowedCursor", NULL }, { "_zoomInCursor", NULL }, { "_zoomOutCursor", NULL },
    { "resizeUpCursor", NULL }, { "resizeRightCursor", NULL }, { "resizeDownCursor", NULL }, { "resizeLeftCursor", NULL },
    { "columnResizeCursor", "resizeLeftRightCursor" }, { "rowResizeCursor", "resizeUpDownCursor" }, // From macOS 15 on.
};
#define UI_CURSOR_LAST (UI_CURSOR_NAMED + (uint32_t)(sizeof(g_named_cursors) / sizeof(g_named_cursors[0])) - 1u)

// The cursor of this name, or nil. On macOS 27 NSCursor lacks some private ones, and asking for a cursor it
// doesn't implement itself raises an exception, so those have to be among its own methods.
static NSCursor *cursor_named(const char *name) {
    if (!name) return nil;
    SEL sel = sel_registerName(name);
    if (name[0] == '_') {
        bool own = false;
        unsigned n = 0u;
        Method *all = class_copyMethodList(object_getClass(NSCursor.class), &n);
        for (unsigned i = 0u; i < n && !own; i++) own = method_getName(all[i]) == sel;
        free(all);
        if (!own) return nil;
    } else if (![NSCursor respondsToSelector:sel]) return nil;
    return ((NSCursor *(*)(id, SEL))[NSCursor methodForSelector:sel])(NSCursor.class, sel);
}

static NSCursor *named_cursor(uint32_t kind) {
    const char *const *names = g_named_cursors[kind - UI_CURSOR_NAMED];
    return cursor_named(names[0]) ?: cursor_named(names[1]) ?: NSCursor.arrowCursor;
}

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
