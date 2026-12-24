// What hosted views say of themselves (`UiHostedSurface`, ui_surface.h). Included by shell_mac.m
// before the overlay and event code that asks.

static bool surface_is_overlay(NSView *v) {
    return [v respondsToSelector:@selector(uiSurfaceOverlay)] && [(id<UiHostedSurface>)v uiSurfaceOverlay];
}

static bool surface_passes_wheel(NSView *v) {
    return [v respondsToSelector:@selector(uiSurfacePassesWheel)] && [(id<UiHostedSurface>)v uiSurfacePassesWheel];
}

// The topmost view the overlay layer goes above.
static NSView *surface_top_below_overlay(NSView *root) {
    NSView *top = nil;
    for (NSView *v in root.subviews) if (!surface_is_overlay(v)) top = v;
    return top;
}

// app_mac.inc
static bool app_owns_drag(uint64_t handle);
static bool app_mouse_down(uint64_t handle, NSEvent *e);
