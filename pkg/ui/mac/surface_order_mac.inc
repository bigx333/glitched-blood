// What hosted views say of themselves (`UiHostedSurface`, ui_surface.h). Included by shell_mac.m
// before the overlay and event code that asks.

static bool surface_is_overlay(NSView *v) {
    return [v respondsToSelector:@selector(uiSurfaceOverlay)] && [(id<UiHostedSurface>)v uiSurfaceOverlay];
}

static bool surface_passes_wheel(NSView *v) {
    return [v respondsToSelector:@selector(uiSurfacePassesWheel)] && [(id<UiHostedSurface>)v uiSurfacePassesWheel];
}

static bool surface_is_blocked(NSView *v) {
    return [v respondsToSelector:@selector(uiSurfaceBlocked)] && [(id<UiHostedSurface>)v uiSurfaceBlocked];
}

// Whether a page drawn in an overlay takes the pointer at `p`, in points of `root`. The overlay layer above it is
// cut open there. With `by`, any page does: what lies over it lets the pointer by.
static bool surface_takes_point(NSView *root, NSPoint p, bool by) {
    for (NSView *v in root.subviews) if ((by ? [v respondsToSelector:@selector(uiSurfaceOverlay)] : surface_is_overlay(v)) && !v.isHidden && [v hitTest:p]) return true;
    return false;
}

// app_mac.inc
static bool app_owns_drag(uint64_t handle);
static bool app_mouse_down(uint64_t handle, NSEvent *e);
