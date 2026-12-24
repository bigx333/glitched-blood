// Native checks for the macOS features Glitched Nova adds to pkg/ui (see pkg/UPSTREAM.md), run by
// nova_mac_tests.blood. Windows here open hidden and never activate the process.
#if !__has_feature(objc_arc)
#error "pkg/ui/mac requires -fobjc-arc"
#endif
#import <Cocoa/Cocoa.h>
#include <math.h>
#include <stdio.h>
#include <string.h>
#include "ui_abi.h"

#define CHECK(cond, ...) do { \
    if (!(cond)) { \
        fprintf(stderr, "%s:%d: %s: ", __FILE__, __LINE__, #cond); \
        fprintf(stderr, __VA_ARGS__); \
        fprintf(stderr, "\n"); \
        return false; \
    } \
} while (0)

static uint64_t open_hidden(uint64_t w, uint64_t h) {
    static const char title[] = "nova-smoke";
    return blood_ui_open(w, h, (const uint8_t *)title, sizeof(title) - 1,
        UI_WINDOW_STANDARD | UI_WINDOW_START_HIDDEN);
}

static NSWindow *window_of(uint64_t host) { return (__bridge NSWindow *)blood_mac_nswindow(host); }

static NSView *metal_view_of(uint64_t host) {
    for (NSView *v in window_of(host).contentView.subviews) {
        if ([NSStringFromClass(v.class) isEqualToString:@"UiMetalView"]) return v;
    }
    return nil;
}

static void drain(uint64_t host) {
    HostEvent evs[32];
    for (int i = 0; i < 16; i++) if (blood_ui_poll(host, 0, evs, 32) == 0u) break;
}

// Posts a mouse event at `x`, `y` in the metal view's top-left points.
static void post_mouse(uint64_t host, NSEventType type, double x, double y, NSEventModifierFlags flags, int64_t button) {
    NSWindow *win = window_of(host);
    NSPoint at = [metal_view_of(host) convertPoint:NSMakePoint(x, y) toView:nil];
    NSEvent *e = [NSEvent mouseEventWithType:type location:at modifierFlags:flags timestamp:0.0
                                windowNumber:win.windowNumber context:nil eventNumber:0 clickCount:1 pressure:1.0f];
    if (button >= 0) {
        // Only a CGEvent can carry a button number past right.
        CGEventRef cg = CGEventCreateCopy(e.CGEvent);
        CGEventSetIntegerValueField(cg, kCGMouseEventButtonNumber, button);
        NSEvent *with = [NSEvent eventWithCGEvent:cg];
        CFRelease(cg);
        if (with && with.window == win) e = with;
    }
    [NSApp postEvent:e atStart:NO];
}

// Polls until `cap` events of kinds EV_MOVE, EV_DOWN and EV_UP came, or nothing is left.
static uint32_t collect_pointer(uint64_t host, HostEvent *out, uint32_t cap) {
    uint32_t n = 0u;
    HostEvent evs[32];
    for (int pass = 0; pass < 8; pass++) {
        uint64_t got = blood_ui_poll(host, 0, evs, 32);
        for (uint64_t i = 0; i < got && n < cap; i++) {
            if (evs[i].kind >= 3u && evs[i].kind <= 5u) out[n++] = evs[i];
        }
        if (got == 0u) break;
    }
    return n;
}

static bool check_pointer(void) {
    uint64_t host = open_hidden(400, 300);
    CHECK(host != 0u, "open");
    CHECK(metal_view_of(host) != nil, "metal view");
    drain(host);
    HostEvent ev[8];

    post_mouse(host, NSEventTypeRightMouseDown, 120, 80, NSEventModifierFlagShift, -1);
    post_mouse(host, NSEventTypeRightMouseDragged, 130, 90, 0, -1);
    post_mouse(host, NSEventTypeRightMouseUp, 130, 90, 0, -1);
    uint32_t n = collect_pointer(host, ev, 8);
    CHECK(n == 3u, "right: %u events", n);
    CHECK(ev[0].kind == 4u && ev[0].mods == ((1u << 16) | UI_MOD_SHIFT) && ev[0].a == 120 * 16 && ev[0].b == 80 * 16,
        "right down kind=%u mods=%x at %d,%d", ev[0].kind, ev[0].mods, ev[0].a, ev[0].b);
    CHECK(ev[1].kind == 3u && ev[1].a == 130 * 16 && ev[1].b == 90 * 16, "right drag kind=%u", ev[1].kind);
    CHECK(ev[2].kind == 5u && ev[2].mods == (1u << 16), "right up kind=%u mods=%x", ev[2].kind, ev[2].mods);

    // Control + click is a right click, and stays one when Control is let go before the button.
    post_mouse(host, NSEventTypeLeftMouseDown, 50, 60, NSEventModifierFlagControl, -1);
    post_mouse(host, NSEventTypeLeftMouseUp, 50, 60, 0, -1);
    n = collect_pointer(host, ev, 8);
    CHECK(n == 2u, "control click: %u events", n);
    CHECK(ev[0].kind == 4u && ev[0].mods == ((1u << 16) | UI_MOD_CTRL), "control down mods=%x", ev[0].mods);
    CHECK(ev[1].kind == 5u && ev[1].mods == (1u << 16), "control up mods=%x", ev[1].mods);

    // The next plain left click is a left click again.
    post_mouse(host, NSEventTypeLeftMouseUp, 50, 60, 0, -1);
    n = collect_pointer(host, ev, 8);
    CHECK(n == 1u && ev[0].kind == 5u && ev[0].mods == 0u, "left up n=%u mods=%x", n, ev[0].mods);

    post_mouse(host, NSEventTypeOtherMouseDown, 20, 30, 0, 2);
    post_mouse(host, NSEventTypeOtherMouseUp, 20, 30, 0, 2);
    n = collect_pointer(host, ev, 8);
    CHECK(n == 2u && ev[0].kind == 4u && ev[0].mods == (2u << 16) && ev[1].kind == 5u && ev[1].mods == (2u << 16),
        "middle n=%u mods=%x", n, n ? ev[0].mods : 0u);

    // A right press on a hosted sibling stays AppKit's, release included.
    NSView *sib = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 100, 300)];
    [window_of(host).contentView addSubview:sib positioned:NSWindowAbove relativeTo:metal_view_of(host)];
    post_mouse(host, NSEventTypeRightMouseDown, 50, 100, 0, -1);
    post_mouse(host, NSEventTypeRightMouseUp, 200, 100, 0, -1);
    n = collect_pointer(host, ev, 8);
    CHECK(n == 0u, "sibling right: %u events", n);
    [sib removeFromSuperview];
    blood_ui_close(host);
    printf("pointer=ok ");
    return true;
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        bool ok = check_pointer();
        printf("done=%d\n", ok);
        return ok ? 0 : 1;
    }
}
