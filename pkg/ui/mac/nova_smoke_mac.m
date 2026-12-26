// Native checks for the macOS features Glitched Nova adds to pkg/ui (see pkg/UPSTREAM.md), run by
// nova_mac_tests.blood. Windows here open hidden and never activate the process.
#if !__has_feature(objc_arc)
#error "pkg/ui/mac requires -fobjc-arc"
#endif
#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#import <Metal/Metal.h>
#import <QuartzCore/QuartzCore.h>
#include <math.h>
#include <objc/message.h>
#include <stdatomic.h>
#include <objc/runtime.h>
#include <stdio.h>
#include <string.h>
#include <sys/sysctl.h>
#include <unistd.h>
#include "ui_abi.h"
#include "../ui_clips.h"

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

// Every shape of the pointer has a cursor, those of macOS their own. The window is hidden and only asked for it.
static NSCursor *g_rect_cursor;
static void note_cursor_rect(id self, SEL cmd, NSRect r, NSCursor *c) { (void)self; (void)cmd; (void)r; g_rect_cursor = c; }

static bool check_cursors(void) {
    uint64_t host = open_hidden(200, 200);
    CHECK(host != 0u, "open");
    Method add = class_getInstanceMethod(NSView.class, @selector(addCursorRect:cursor:));
    IMP real = method_setImplementation(add, (IMP)note_cursor_rect);
    NSCursor *own[27] = { [1] = NSCursor.pointingHandCursor, [9] = NSCursor.crosshairCursor, [10] = NSCursor.contextualMenuCursor,
                          [15] = NSCursor.IBeamCursorForVerticalLayout, [16] = NSCursor.dragLinkCursor, [17] = NSCursor.dragCopyCursor,
                          [18] = NSCursor.operationNotAllowedCursor };
    int arrows = 0;
    bool ok = true;
    for (uint32_t k = 1; k < 27u && ok; k++) {
        g_rect_cursor = nil;
        ok = blood_ui_set_cursor(host, k) == 1u;
        [metal_view_of(host) resetCursorRects];
        ok = ok && g_rect_cursor != nil && (own[k] == nil || g_rect_cursor == own[k]);
        if (!ok) fprintf(stderr, "shape %u: %s\n", k, g_rect_cursor.description.UTF8String);
        if (g_rect_cursor == NSCursor.arrowCursor) { arrows++; printf("arrow for %u ", k); }
    }
    method_setImplementation(add, real);
    CHECK(ok && blood_ui_set_cursor(host, 27u) == 0u, "shapes");
    // Help and the two of zooming may be missing; nothing else falls back to the arrow.
    CHECK(arrows <= 3, "%d arrows", arrows);
    blood_ui_close(host);
    printf("cursors=ok ");
    return true;
}

static float measure(uint64_t host, const char *text, float size, uint32_t key) {
    return blood_ui_measure_text(host, (const uint8_t *)text, strlen(text), size, key, NULL, 0);
}

// Rows of `px` (w x h BGRA) holding ink on the dark side of mid-gray, as [first, last] per line.
static uint32_t ink_lines(const uint8_t *px, uint32_t w, uint32_t h, uint32_t (*rows)[2], uint32_t cap) {
    uint32_t n = 0u;
    bool in = false;
    for (uint32_t y = 0; y < h; y++) {
        bool ink = false;
        for (uint32_t x = 0; x < w && !ink; x++) ink = px[(y * w + x) * 4u + 1u] < 128u;
        if (ink && !in && n < cap) rows[n][0] = y;
        if (ink && n < cap) rows[n][1] = y;
        if (!ink && in) n++;
        in = ink;
    }
    return n;
}

static bool check_text_style(void) {
    static const char title[] = "text";
    uint64_t host = blood_ui_open(300, 200, (const uint8_t *)title, 4, UI_WINDOW_STANDARD | UI_WINDOW_HEADLESS_DAEMON);
    CHECK(host != 0u, "open");
    // Font.feature_bits for -0.5 pt at 20 pt: 102/4096 em, negative.
    uint32_t tight = (1024u | 102u) << 8;
    float plain = measure(host, "Pull requests", 20.0f, 0u);
    float tracked = measure(host, "Pull requests", 20.0f, tight);
    CHECK(plain > 90.0f && fabsf(plain - tracked - 13.0f * 0.5f) < 0.02f, "widths %.3f, %.3f", plain, tracked);
    CHECK(fabsf(measure(host, "Pull requests", 20.0f, tight) - tracked) < 0.001f, "cached width");
    CHECK(fabsf(measure(host, "Pull requests", 20.0f, 0u) - plain) < 0.001f, "plain width after tracked");
    CHECK(fabsf(measure(host, "111", 20.0f, 512u << 8) - measure(host, "888", 20.0f, 512u << 8)) < 0.001f, "tabular digits");
    uint64_t stops[2] = { 0, 13 };
    float xs[2] = { 0 };
    CHECK(blood_ui_field_offsets(host, (const uint8_t *)"Pull requests", 13, 20.0f, tight, stops, 2, xs, 2) == 2u, "offsets");
    // CoreText puts the last caret at the ink, before the last glyph's own spacing; on macOS 14, after it.
    CHECK(fabsf(xs[1] - tracked - 0.5f) < 0.02f || fabsf(xs[1] - tracked) < 0.02f, "field end %.3f of %.3f", xs[1], tracked);

    // Tight text keeps the ink of its last glyph: as many inked columns as the same letters loose.
    static uint8_t px[600 * 400 * 4];
    uint32_t last_ink[2] = { 0u, 0u };
    for (int i = 0; i < 2; i++) {
        uint32_t none = UI_NO_CLIP, style = (1024u | 307u) << 8; // -1.5 pt at 20 pt.
        float w = measure(host, "HH", 20.0f, style);
        QuadInst sheet = { .rect = { 0, 0, 300, 200 }, .fill = { 1, 1, 1, 1 } };
        TextRun run = { .rect = { 10, 10, i ? 200.0f : w, 30 }, .byte_len = 2, .size_milli = 20 * 16,
                        .align = UI_RUN_CLIP_INDEX | UI_RUN_BANDED, .rgba = { 0, 0, 0, 255 } };
        memcpy(&run.clip, &none, 4);
        memcpy((uint8_t *)&run.clip + 4, &style, 4);
        (void)blood_ui_present_frame(host, &sheet, 1, NULL, 0, NULL, 0, &run, 1, (const uint8_t *)"HH", 2,
                                     NULL, 0, NULL, 0, NULL, 0, UI_PRESENT_OFFSCREEN, 0);
        CHECK(blood_ui_read_pixels(host, px, sizeof(px)) == sizeof(px), "pixels");
        for (uint32_t y = 0; y < 400u; y++) for (uint32_t x = 0; x < 600u; x++) {
            if (px[(y * 600u + x) * 4u + 1u] < 250u && x > last_ink[i]) last_ink[i] = x;
        }
    }
    CHECK(last_ink[0] == last_ink[1] && last_ink[0] > 0u, "last ink %u, unclipped %u", last_ink[0], last_ink[1]);

    // Three hard lines of 14 pt text at a pitch of 30 pt, trimmed, then one that keeps its leading.
    static const char text[] = "HHH\nHHH\nHHH";
    QuadInst paper = { .rect = { 0, 0, 300, 200 }, .fill = { 1, 1, 1, 1 } };
    float metrics[4];
    CHECK(blood_ui_font_metrics(host, 14.0f, 0, metrics, 4) == 4u, "metrics");
    float natural = metrics[0] + metrics[1] + metrics[2];
    for (int keep = 0; keep < 2; keep++) {
        uint32_t style = ((uint32_t)(30.0f * 16.0f) << 19) | (keep ? 0x80000000u : 0u);
        uint32_t none = UI_NO_CLIP;
        TextRun run = { .rect = { 10, 10, 200, keep ? 90.0f : natural + 60.0f }, .byte_len = sizeof(text) - 1,
                        .size_milli = 14 * 16, .align = UI_RUN_CLIP_INDEX | UI_RUN_BANDED, .rgba = { 0, 0, 0, 255 } };
        memcpy(&run.clip, &none, 4);
        memcpy((uint8_t *)&run.clip + 4, &style, 4);
        (void)blood_ui_present_frame(host, &paper, 1, NULL, 0, NULL, 0, &run, 1, (const uint8_t *)text, sizeof(text) - 1,
                                     NULL, 0, NULL, 0, NULL, 0, UI_PRESENT_OFFSCREEN, 0);
        CHECK(blood_ui_read_pixels(host, px, sizeof(px)) == sizeof(px), "pixels");
        uint32_t rows[8][2];
        uint32_t n = ink_lines(px, 600, 400, rows, 8);
        CHECK(n == 3u, "keep=%d: %u lines", keep, n);
        CHECK(rows[1][0] - rows[0][0] == 60u && rows[2][0] - rows[1][0] == 60u, "keep=%d: rows %u %u %u", keep, rows[0][0], rows[1][0], rows[2][0]);
        // The first baseline sits an ascent below the top, plus the leading kept above it.
        float base = metrics[2] * 0.5f + metrics[0];
        float want = 10.0f + base + (keep ? (30.0f - natural) * base / natural : 0.0f);
        CHECK(fabsf((float)(rows[0][1] + 1u) * 0.5f - want) <= 0.75f, "keep=%d: baseline %.2f, want %.2f", keep, (float)(rows[0][1] + 1u) * 0.5f, want);
    }
    blood_ui_close(host);
    printf("text=ok ");
    return true;
}

// ---- The app and its windows ------------------------------------------------------------------

static int g_drags, g_zooms;

// Stands in for NSWindow's, which would ask the window server to follow a mouse nobody pressed.
@interface NSWindow (NovaSmoke)
- (void)novaDrag:(NSEvent *)e;
- (void)novaZoom:(id)sender;
@end
@implementation NSWindow (NovaSmoke)
- (void)novaDrag:(NSEvent *)e { (void)e; g_drags++; }
- (void)novaZoom:(id)sender { (void)sender; g_zooms++; }
@end

// A left press as AppKit hands it to the view: it gives a hidden window none.
static void press(uint64_t host, double x, double y, NSInteger clicks) {
    NSView *mv = metal_view_of(host);
    [mv mouseDown:[NSEvent mouseEventWithType:NSEventTypeLeftMouseDown location:[mv convertPoint:NSMakePoint(x, y) toView:nil]
        modifierFlags:0 timestamp:0 windowNumber:mv.window.windowNumber context:nil eventNumber:0 clickCount:clicks pressure:1]];
}

typedef struct { uint32_t kind, count; uint64_t host; double num[6]; char text[4][256]; } AppEvent;

// Runs the main loop until an event of `kind` comes, for two seconds at most.
static bool next_app_event(uint32_t kind, AppEvent *out) {
    uint8_t buf[4096];
    for (int i = 0; i < 100; i++) {
        uint64_t n;
        while ((n = blood_ui_app_event_next(buf, sizeof(buf))) != 0u) {
            memset(out, 0, sizeof(*out));
            memcpy(out, buf, 64);
            const uint8_t *at = buf + 64;
            for (uint32_t k = 0; k < out->count && k < 4u; k++) {
                uint32_t len;
                memcpy(&len, at, 4);
                memcpy(out->text[k], at + 4, MIN(len, 255u));
                at += 4 + len;
            }
            if (out->kind == kind) return true;
        }
        CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0.02, true);
    }
    return false;
}

static void put_u32(NSMutableData *d, uint32_t x) { [d appendBytes:&x length:4]; }
static void put_text(NSMutableData *d, const char *s) { put_u32(d, (uint32_t)strlen(s)); [d appendBytes:s length:strlen(s)]; }
static void put_item(NSMutableData *d, const char *ident, const char *label, const char *keys, uint32_t flags, const char *badge, uint32_t color) {
    put_u32(d, 0); put_u32(d, flags);
    put_text(d, ident); put_text(d, label); put_text(d, keys); put_text(d, badge); put_u32(d, color);
}

static ImageInst place(float kind, uint32_t tag, float x, float y, float w, float h) {
    return (ImageInst){ .rect = { x, y, w, h }, .clip = { x, y, w, h }, .uv = { kind }, .image = 0x20000000u | tag, .flags = 2u };
}

static NSPoint light_at(NSWindow *win, NSWindowButton which) {
    NSView *b = [win standardWindowButton:which];
    NSRect r = [b convertRect:b.bounds toView:nil];
    return NSMakePoint(r.origin.x, win.frame.size.height - NSMaxY(r));
}

@interface NovaDrag : NSObject
@property(nonatomic) NSPasteboard *draggingPasteboard;
@property(nonatomic) NSPoint draggingLocation;
@end
@implementation NovaDrag
@end

static bool check_app(const char *self_path) {
    method_exchangeImplementations(class_getInstanceMethod(NSWindow.class, @selector(performWindowDragWithEvent:)),
                                   class_getInstanceMethod(NSWindow.class, @selector(novaDrag:)));
    method_exchangeImplementations(class_getInstanceMethod(NSWindow.class, @selector(performZoom:)),
                                   class_getInstanceMethod(NSWindow.class, @selector(novaZoom:)));
    AppEvent ev;
    CHECK(blood_ui_app_event_fd() >= 0, "event fd");
    NSRect screen = NSScreen.mainScreen.visibleFrame;
    float chrome[13] = { 1, 14, 13, 1, 0.05f, 0.05f, 0.06f, 1, (float)screen.origin.x + 40, (float)screen.origin.y + 40, 640, 420, 0 };
    CHECK(blood_ui_set_window_chrome(0, chrome, 13) == 1u, "default chrome");
    uint64_t host = open_hidden(500, 300);
    CHECK(host != 0u, "open");
    NSWindow *win = window_of(host);
    CHECK(NSEqualRects(win.frame, NSMakeRect(screen.origin.x + 40, screen.origin.y + 40, 640, 420)), "frame %s", NSStringFromRect(win.frame).UTF8String);
    NSPoint at = light_at(win, NSWindowCloseButton);
    CHECK(fabs(at.x - 14) < 0.01 && fabs(at.y - 13) < 0.01, "close button at %.1f,%.1f", at.x, at.y);
    double gap = light_at(win, NSWindowMiniaturizeButton).x - at.x;
    [win setFrame:NSMakeRect(screen.origin.x + 60, screen.origin.y + 50, 700, 460) display:YES];
    win.title = @"another";
    CHECK(next_app_event(5, &ev), "frame event");
    CHECK(ev.host == host && ev.num[0] == screen.origin.x + 60 && ev.num[2] == 700 && ev.num[3] == 460 && ev.num[5] == 0, "told frame");
    at = light_at(win, NSWindowCloseButton);
    CHECK(fabs(at.x - 14) < 0.01 && fabs(at.y - 13) < 0.01, "close button after resizing at %.1f,%.1f", at.x, at.y);
    CHECK(fabs(light_at(win, NSWindowZoomButton).x - at.x - 2 * gap) < 0.01, "zoom button");
    // A second window takes the buttons but not the frame, and a frame off every screen is centered.
    uint64_t other = open_hidden(500, 300);
    CHECK(window_of(other).frame.size.width == 500, "second window's width %.0f", window_of(other).frame.size.width);
    chrome[8] = -90000;
    CHECK(blood_ui_set_window_chrome(other, chrome, 13) == 1u && NSIntersectsRect(window_of(other).frame, screen), "off screen");
    blood_ui_close(other);

    // A press on the bar drags the window, on the control over it is a click, and below neither.
    drain(host);
    ImageInst places[3] = { place(1, 0, 0, 0, 700, 40), place(2, 0, 100, 0, 60, 40), place(3, 7, 0, 100, 200, 50) };
    QuadInst paper = { .rect = { 0, 0, 700, 460 }, .fill = { 1, 1, 1, 1 } };
    (void)blood_ui_present_frame(host, &paper, 1, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, places, 3, NULL, 0, 0, 0);
    HostEvent got[8];
    press(host, 300, 20, 1);
    uint32_t n = collect_pointer(host, got, 8);
    CHECK(g_drags == 1 && n == 2u && got[0].kind == 4u && got[1].kind == 5u && got[1].a == 300 * 16, "drag: %d, %u events", g_drags, n);
    press(host, 120, 20, 1);
    press(host, 300, 60, 1);
    n = collect_pointer(host, got, 8);
    CHECK(g_drags == 1 && n == 2u && got[1].kind == 4u, "control and below: %d, %u events", g_drags, n);
    press(host, 300, 20, 2);
    (void)collect_pointer(host, got, 8);
    CHECK(g_drags == 1 && g_zooms <= 1, "double click");

    // Files over the place that takes them, then dropped.
    NovaDrag *drag = [NovaDrag new];
    drag.draggingPasteboard = [NSPasteboard pasteboardWithUniqueName];
    [drag.draggingPasteboard writeObjects:@[[NSURL fileURLWithPath:@"/tmp/one two.txt"], [NSURL fileURLWithPath:@"/tmp/b.png"]]];
    NSView *mv = metal_view_of(host);
    CHECK([mv.registeredDraggedTypes containsObject:NSPasteboardTypeFileURL], "registered");
    drag.draggingLocation = [mv convertPoint:NSMakePoint(50, 60) toView:nil];
    CHECK([mv draggingEntered:(id)drag] == NSDragOperationNone, "outside");
    drag.draggingLocation = [mv convertPoint:NSMakePoint(50, 120) toView:nil];
    CHECK([mv draggingUpdated:(id)drag] == NSDragOperationCopy, "inside");
    CHECK(next_app_event(6, &ev) && ev.num[0] == 7, "files over");
    CHECK([mv performDragOperation:(id)drag], "drop");
    CHECK(next_app_event(7, &ev) && ev.num[0] == 7 && ev.num[2] == 120 && ev.count == 2u, "dropped");
    CHECK(strcmp(ev.text[0], "/tmp/one two.txt") == 0 && strcmp(ev.text[1], "/tmp/b.png") == 0, "paths %s, %s", ev.text[0], ev.text[1]);
    [drag.draggingPasteboard releaseGlobally];

    // The menu bar: a shortcut picks an item, one that is off does nothing.
    NSMutableData *bar = [NSMutableData data];
    put_u32(bar, 4);
    put_u32(bar, 3); put_u32(bar, 0);
    put_u32(bar, 2); put_u32(bar, 0); put_text(bar, "File"); put_u32(bar, 3);
    put_item(bar, "file.new", "New", "cmd+n", 0, "", 0);
    put_u32(bar, 1); put_u32(bar, 0);
    put_item(bar, "file.reopen", "Reopen", "cmd+shift+t", 2, "Active", 0xFF22C55Eu);
    put_u32(bar, 4); put_u32(bar, 0);
    put_u32(bar, 5); put_u32(bar, 0);
    CHECK(blood_ui_set_app_menu(bar.bytes, bar.length) == 1u, "menu");
    CHECK(blood_ui_set_app_menu(bar.bytes, bar.length - 9u) == 0u, "cut packet");
    CHECK(NSApp.mainMenu.itemArray.count == 4u && [NSApp.mainMenu.itemArray[1].submenu.itemArray[2] state] == NSControlStateValueOn, "menu items");
    // A badge with a color is part of the title, which others can read without it.
    NSMenuItem *colored = NSApp.mainMenu.itemArray[1].submenu.itemArray[2];
    NSColor *ink = [colored.attributedTitle attribute:NSBackgroundColorAttributeName atIndex:colored.attributedTitle.length - 1 effectiveRange:NULL];
    CHECK([colored.attributedTitle.string isEqualToString:@"Reopen\t\u2002Active\u2002"] && fabs(ink.greenComponent - 197.0 / 255.0) < 0.001, "colored badge: %s", colored.attributedTitle.string.UTF8String);
    for (int i = 0; i < 2; i++) {
        NSEvent *key = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
            modifierFlags:NSEventModifierFlagCommand | (i ? NSEventModifierFlagShift : 0) timestamp:0 windowNumber:win.windowNumber
            context:nil characters:i ? @"T" : @"n" charactersIgnoringModifiers:i ? @"T" : @"n" isARepeat:NO keyCode:i ? 17 : 45];
        [NSApp postEvent:key atStart:NO];
        drain(host); // The turn after a pick takes no events.
        drain(host);
        CHECK(next_app_event(1, &ev) && strcmp(ev.text[0], i ? "file.reopen" : "file.new") == 0, "picked %s", ev.text[0]);
    }

    // Letters typed right after a shortcut of the menu wait until the app has read its pick, those before don't.
    drain(host);
    for (int i = 0; i < 4; i++) {
        NSString *c = i == 1 ? @"n" : [NSString stringWithFormat:@"%c", 'a' + i];
        [NSApp postEvent:[NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint modifierFlags:i == 1 ? NSEventModifierFlagCommand : 0 timestamp:0
            windowNumber:win.windowNumber context:nil characters:c charactersIgnoringModifiers:c isARepeat:NO keyCode:i == 1 ? 45 : 110] atStart:NO];
    }
    char typed[2][8] = { { 0 } };
    for (int read = 0; read < 2; read++) {
        if (read) CHECK(next_app_event(1, &ev) && strcmp(ev.text[0], "file.new") == 0, "pick among letters");
        for (int turn = 0; turn < 10; turn++) {
            HostEvent evs[16];
            uint64_t n = blood_ui_poll(host, 5, evs, 16);
            for (uint64_t k = 0; k < n; k++) if (evs[k].kind == 8u && strlen(typed[read]) < 7u) typed[read][strlen(typed[read])] = (char)evs[k].b;
            if (read && turn == 0) CHECK(!typed[1][0], "%s in the turn that shows what the pick does", typed[1]);
        }
    }
    CHECK(strcmp(typed[0], "a") == 0 && strcmp(typed[1], "cd") == 0, "%s before the pick is read and %s after", typed[0], typed[1]);

    // A click on an item of the Edit menu is its key, for the fields the engine draws.
    NSMenu *edit = NSApp.mainMenu.itemArray[2].submenu;
    CHECK([[edit itemWithTitle:@"Speech"].submenu.itemArray[1].title isEqualToString:@"Stop Speaking"], "speech");
    const struct { SEL act; int key; uint32_t mods; } picks[] = {
        { @selector(paste:), 'v', 1u }, { @selector(pasteAsPlainText:), 'v', 1u }, { @selector(delete:), 127, 0u }, { @selector(redo:), 'z', 3u },
    };
    for (size_t i = 0; i < sizeof(picks) / sizeof(picks[0]); i++) {
        CHECK([edit indexOfItemWithTarget:nil andAction:picks[i].act] >= 0, "no %s", sel_getName(picks[i].act));
        drain(host);
        [NSApp sendAction:picks[i].act to:mv from:nil];
        HostEvent evs[8];
        uint64_t told = blood_ui_poll(host, 20, evs, 8), at_key = 0;
        while (at_key < told && evs[at_key].kind != 7u) at_key++;
        CHECK(at_key < told && evs[at_key].a == picks[i].key && evs[at_key].mods == picks[i].mods, "%s gave %d", sel_getName(picks[i].act), at_key < told ? evs[at_key].a : 0);
    }

    [(id<NSApplicationDelegate>)NSApp.delegate application:NSApp openURLs:@[[NSURL URLWithString:@"nova://thread/42"]]];
    CHECK(next_app_event(2, &ev) && strcmp(ev.text[0], "nova://thread/42") == 0, "url %s", ev.text[0]);

    // Another process asks for the name this one has.
    char name[64];
    snprintf(name, sizeof(name), "nova-smoke-%d", getpid());
    CHECK(blood_ui_first_instance((const uint8_t *)name, strlen(name), NULL, 0) == 1u, "first");
    NSTask *second = [NSTask launchedTaskWithExecutableURL:[NSURL fileURLWithPath:@(self_path)]
        arguments:@[@"--second", @(name)] error:nil terminationHandler:nil];
    CHECK(next_app_event(3, &ev) && ev.count == 2u && strcmp(ev.text[1], "nova://thread/7") == 0, "second instance");
    [second waitUntilExit];
    CHECK(second.terminationStatus == 0, "second instance's answer");
    blood_ui_close(host);
    printf("app=ok ");
    return true;
}

// ---- Secret fields ----------------------------------------------------------------------------

extern int (*ui_test_secure_call)(bool on);
extern uint64_t ui_test_key_host;
static int g_secure_on_calls, g_secure_off_calls;
static bool g_secure_state;

static int count_secure(bool on) {
    // Each call must change something: an extra one would leave the machine's own count off by one.
    if (on == g_secure_state) return fprintf(stderr, "secure entry turned %s twice\n", on ? "on" : "off"), abort(), 1;
    g_secure_state = on;
    if (on) g_secure_on_calls++; else g_secure_off_calls++;
    return 0;
}

static void set_caret(uint64_t host, bool active, bool secret) {
    UiImeCursor c = { .x = 10, .y = 10, .w = 1.5f, .h = 16, .active = active, .pad = secret };
    (void)blood_ui_set_ime_cursor(host, &c, 1);
}

// Tells `host`'s delegate it became or stopped being key, as AppKit would.
static void set_key(uint64_t host, bool key) {
    ui_test_key_host = key ? host : 0uLL;
    NSWindow *win = window_of(host);
    NSNotification *n = [NSNotification notificationWithName:key ? NSWindowDidBecomeKeyNotification : NSWindowDidResignKeyNotification object:win];
    if (key) [win.delegate windowDidBecomeKey:n];
    else [win.delegate windowDidResignKey:n];
}

static bool check_secure(void) {
    ui_test_secure_call = count_secure;
    uint64_t a = open_hidden(300, 200), b = open_hidden(300, 200);
    CHECK(a && b, "open");
    set_caret(a, true, true);
    CHECK(!g_secure_state, "on in a window that isn't key");
    set_key(a, true);
    CHECK(g_secure_state && g_secure_on_calls == 1, "key window: %d", g_secure_on_calls);
    set_caret(a, true, true);
    set_key(a, true);
    CHECK(g_secure_on_calls == 1, "again: %d", g_secure_on_calls);
    CHECK([metal_view_of(a).inputContext.allowedInputSourceLocales isEqual:@[NSAllRomanInputSourcesLocaleIdentifier]], "input sources");
    // Input methods are told nothing, not even of a dead key.
    NSView<NSTextInputClient> *mv = (NSView<NSTextInputClient> *)metal_view_of(a);
    [mv setMarkedText:@"´" selectedRange:NSMakeRange(1, 0) replacementRange:NSMakeRange(NSNotFound, 0)];
    CHECK([mv attributedSubstringForProposedRange:NSMakeRange(0, 5) actualRange:NULL] == nil, "text for input methods");
    [mv unmarkText];
    // To an ordinary field, back, to no field.
    set_caret(a, true, false);
    CHECK(!g_secure_state && metal_view_of(a).inputContext.allowedInputSourceLocales == nil, "ordinary field");
    set_caret(a, true, true);
    CHECK(g_secure_state, "back");
    set_caret(a, false, false);
    CHECK(!g_secure_state, "no field");
    // The window stops being key, and is again.
    set_caret(a, true, true);
    set_key(a, false);
    CHECK(!g_secure_state, "not key");
    set_key(a, true);
    CHECK(g_secure_state, "key again");
    // Another window of ours becomes key: its field decides.
    set_key(b, true);
    CHECK(!g_secure_state, "other window");
    set_caret(b, true, true);
    CHECK(g_secure_state, "other window's secret field");
    blood_ui_close(b);
    CHECK(!g_secure_state, "closed while on");
    set_key(a, true);
    CHECK(g_secure_state, "first window again");
    blood_ui_close(a);
    CHECK(!g_secure_state && g_secure_on_calls == g_secure_off_calls, "%d on, %d off", g_secure_on_calls, g_secure_off_calls);

    // Assistive technology sees a secure text field.
    uint64_t c = open_hidden(300, 200);
    UiA11yNode node = { .id = 7, .w = 100, .h = 20, .label_len = 5, .role = 8, .flags = UI_A11Y_FLAG_SECURE };
    CHECK(blood_ui_a11y_update(c, &node, 1, NULL, 0, (const uint8_t *)"Token", 5, 7, 1), "a11y update");
    id el = metal_view_of(c).accessibilityChildren.firstObject;
    CHECK([[el accessibilitySubrole] isEqual:NSAccessibilitySecureTextFieldSubrole] && [[el accessibilityRole] isEqual:NSAccessibilityTextFieldRole], "subrole");
    CHECK([el accessibilityValue] == nil && [[el accessibilityLabel] isEqual:@"Token"], "value");
    blood_ui_close(c);
    ui_test_secure_call = NULL;
    printf("secure=ok ");
    return true;
}

static int say_secure(bool on) { printf(on ? "on " : "off "); fflush(stdout); return 0; }

// Ends the process while its key window is in a secret field.
static int secure_exit(void) {
    ui_test_secure_call = say_secure;
    uint64_t host = open_hidden(300, 200);
    set_caret(host, true, true);
    set_key(host, true);
    exit(0);
}

// By hand only: `nova_smoke --secure-real` shows a key window for a moment and uses the real thing.
static int secure_real(void) {
    if (IsSecureEventInputEnabled()) { printf("already on: another app has it\n"); return 2; }
    uint64_t host = open_hidden(200, 80);
    blood_ui_set_visible(host, 1);
    for (int i = 0; i < 50 && !window_of(host).isKeyWindow; i++) { drain(host); CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0.01, true); }
    bool key = window_of(host).isKeyWindow;
    set_caret(host, true, true);
    bool on = IsSecureEventInputEnabled();
    set_caret(host, true, false);
    bool off = !IsSecureEventInputEnabled();
    set_caret(host, true, true);
    bool again = IsSecureEventInputEnabled();
    blood_ui_set_visible(host, 0);
    drain(host);
    bool hidden = !IsSecureEventInputEnabled();
    blood_ui_close(host);
    printf("key=%d on=%d off=%d again=%d hidden=%d closed=%d\n", key, on, off, again, hidden, !IsSecureEventInputEnabled());
    return key && on && off && again && hidden ? 0 : 1;
}

// ---- Resizing by an edge ------------------------------------------------------------------------

// Posts a left button event at `p` on the screen.
static void post_screen(NSWindow *win, NSEventType type, NSPoint p, NSEventModifierFlags flags) {
    [NSApp postEvent:[NSEvent mouseEventWithType:type location:[win convertPointFromScreen:p] modifierFlags:flags
        timestamp:NSProcessInfo.processInfo.systemUptime windowNumber:win.windowNumber context:nil eventNumber:0 clickCount:1 pressure:1.0f] atStart:NO];
}

// One turn of an app's loop: the size it hears, or zeros, having drawn a frame of that size.
static NSSize resize_turn(uint64_t host) {
    HostEvent evs[32];
    NSSize got = NSZeroSize;
    uint64_t n = blood_ui_poll(host, 5, evs, 32);
    for (uint64_t i = 0; i < n; i++) if (evs[i].kind == 2u) got = NSMakeSize(evs[i].a / 16.0, evs[i].b / 16.0);
    if (got.width > 0.0) {
        QuadInst q[2] = { { .rect = { 0, 0, (float)got.width, (float)got.height }, .fill = { .02f, .05f, .2f, 1 } },
                          { .rect = { (float)got.width - 40, (float)got.height - 40, 40, 40 }, .fill = { 1, .4f, .1f, 1 } } };
        (void)blood_ui_present_frame(host, q, 2, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, 0, 0);
    }
    return got;
}

// Shows a window, never in front of the app in use, and drags its edges: `nova_smoke --resize [ms]`,
// waiting `ms` at each step to be looked at. AppKit follows no edge of a hidden window.
static bool resize_real(int ms) {
    uint64_t host = open_hidden(400, 300);
    CHECK(host != 0u, "open");
    CHECK(blood_ui_set_min_size(host, 300, 200) == 1u, "min size");
    NSWindow *win = window_of(host);
    NSRect vis = NSScreen.mainScreen.visibleFrame;
    [win setFrame:NSMakeRect(NSMinX(vis) + 200, NSMinY(vis) + 200, 400, 300) display:YES];
    [win orderFrontRegardless];
    for (int i = 0; i < 10; i++) (void)resize_turn(host);
    struct { NSPoint grab, by; NSEventModifierFlags flags; NSRect want; const char *name; } drags[] = {
        { { 399, 1 }, { 50, -30 }, 0, { { 0, -30 }, { 450, 330 } }, "bottom right" },
        { { 1, 150 }, { -40, 25 }, 0, { { -40, 0 }, { 440, 300 } }, "left" },
        { { 200, 299 }, { 9, 45 }, 0, { { 0, 0 }, { 400, 345 } }, "top" },
        { { 399, 150 }, { -900, 0 }, 0, { { 0, 0 }, { 300, 300 } }, "right, past the least" },
        { { 1, 150 }, { 900, 0 }, 0, { { 100, 0 }, { 300, 300 } }, "left, past the least" },
        { { 399, 150 }, { 30, 0 }, NSEventModifierFlagOption, { { -30, 0 }, { 460, 300 } }, "right with Option" },
    };
    for (size_t d = 0; d < sizeof(drags) / sizeof(drags[0]); d++) {
        NSRect f = NSMakeRect(NSMinX(vis) + 200, NSMinY(vis) + 200, 400, 300);
        [win setFrame:f display:YES];
        for (int i = 0; i < 6; i++) (void)resize_turn(host);
        NSPoint at = NSMakePoint(f.origin.x + drags[d].grab.x, f.origin.y + drags[d].grab.y);
        // On macOS 14 AppKit waits for the first drag before it lets go of the press, so that one is posted along.
        post_screen(win, NSEventTypeLeftMouseDown, at, drags[d].flags);
        // Each step of the drag is a turn of its own, that hears the size and draws it.
        int heard = 0;
        for (int step = 1; step <= 5; step++) {
            post_screen(win, NSEventTypeLeftMouseDragged, NSMakePoint(at.x + drags[d].by.x * step / 5, at.y + drags[d].by.y * step / 5), drags[d].flags);
            NSSize got = NSZeroSize;
            for (int i = 0; i < 4 && got.width == 0.0; i++) got = resize_turn(host);
            if (got.width > 0.0) {
                heard++;
                CHECK(NSEqualSizes(got, win.frame.size), "%s: heard %s of %s", drags[d].name, NSStringFromSize(got).UTF8String, NSStringFromSize(win.frame.size).UTF8String);
            }
            if (ms > 0) CFRunLoopRunInMode(kCFRunLoopDefaultMode, ms / 1000.0, false);
        }
        NSRect want = NSOffsetRect(drags[d].want, f.origin.x, f.origin.y);
        CHECK(NSEqualRects(win.frame, want), "%s: %s, not %s", drags[d].name, NSStringFromRect(win.frame).UTF8String, NSStringFromRect(want).UTF8String);
        CHECK(heard >= 1 && (d > 2 || heard == 5), "%s: heard %d sizes", drags[d].name, heard);
        post_screen(win, NSEventTypeLeftMouseUp, NSMakePoint(at.x + drags[d].by.x, at.y + drags[d].by.y), drags[d].flags);
        for (int i = 0; i < 4; i++) (void)resize_turn(host);
        // Let go, it no longer follows, and the next press is an ordinary one.
        post_screen(win, NSEventTypeLeftMouseDragged, NSMakePoint(at.x + 120, at.y + 80), 0);
        for (int i = 0; i < 4; i++) (void)resize_turn(host);
        CHECK(NSEqualRects(win.frame, want) && !win.inLiveResize, "%s: after letting go: %s", drags[d].name, NSStringFromRect(win.frame).UTF8String);
    }
    // A quick drag whose events all wait at once, with the release followed by a move or by a press.
    for (int next = 0; next < 2; next++) {
        NSRect f = NSMakeRect(NSMinX(vis) + 200, NSMinY(vis) + 200, 400, 300);
        [win setFrame:f display:YES];
        for (int i = 0; i < 6; i++) (void)resize_turn(host);
        NSPoint at = NSMakePoint(NSMaxX(f) - 1, NSMidY(f)), to = NSMakePoint(at.x + 90, at.y);
        post_screen(win, NSEventTypeLeftMouseDown, at, 0);
        for (int step = 1; step <= 3; step++) post_screen(win, NSEventTypeLeftMouseDragged, NSMakePoint(at.x + 30 * step, at.y), 0);
        post_screen(win, NSEventTypeLeftMouseUp, to, 0);
        post_screen(win, next == 0 ? NSEventTypeMouseMoved : NSEventTypeLeftMouseDown, NSMakePoint(to.x - 40, to.y), 0);
        if (next == 1) post_screen(win, NSEventTypeLeftMouseUp, NSMakePoint(to.x - 40, to.y), 0);
        for (int i = 0; i < 6; i++) (void)resize_turn(host);
        CHECK(win.frame.size.width == 490.0, "a quick drag, then a %s: %s", next == 0 ? "move" : "press", NSStringFromRect(win.frame).UTF8String);
    }
    blood_ui_close(host);
    printf("resize=ok\n");
    return true;
}

// Whether the window has the keyboard again after an alert on it: `nova_smoke --sheet`, only in a virtual machine,
// as it takes the focus.
static bool sheet_real(void) {
    int vm = 0;
    size_t size = sizeof vm;
    CHECK(sysctlbyname("kern.hv_vmm_present", &vm, &size, NULL, 0) == 0 && vm == 1, "only in a virtual machine");
    uint64_t host = open_hidden(400, 300);
    CHECK(host != 0u, "open");
    NSWindow *win = window_of(host);
    [NSApp activateIgnoringOtherApps:YES];
    [win makeKeyAndOrderFront:nil];
    for (int i = 0; i < 60; i++) (void)resize_turn(host);
    CHECK(NSApp.isActive && win.isKeyWindow, "active %d, key %d before", NSApp.isActive, win.isKeyWindow);
    int back = 0;
    for (int round = 0; round < 3; round++) {
        NSAlert *alert = [NSAlert new];
        alert.messageText = @"Sheet";
        __block bool closed = false;
        [alert beginSheetModalForWindow:win completionHandler:^(NSModalResponse r) { (void)r; closed = true; }];
        for (int i = 0; i < 60; i++) (void)resize_turn(host);
        CHECK(win.attachedSheet && !win.isKeyWindow, "sheet %d, key %d", win.attachedSheet != nil, win.isKeyWindow);
        [win endSheet:win.attachedSheet returnCode:NSAlertFirstButtonReturn];
        for (double end = CACurrentMediaTime() + 4.0; CACurrentMediaTime() < end && !(closed && !win.attachedSheet);) (void)resize_turn(host);
        CHECK(closed && !win.attachedSheet, "closed %d, still there %d", closed, win.attachedSheet != nil);
        for (int i = 0; i < 60; i++) (void)resize_turn(host);
        back += win.isKeyWindow;
    }
    printf("sheet: key again %d of 3, key window %s, active %d\n", back, NSApp.keyWindow ? NSApp.keyWindow.className.UTF8String : "none", NSApp.isActive);
    blood_ui_close(host);
    return back == 3;
}

// Drags a window's corner and takes it into full screen and back: `nova_smoke --fullscreen`, only in a
// virtual machine, as it takes the whole screen. AppKit puts a window back where it thinks it was left.
static bool fullscreen_real(void) {
    int vm = 0;
    size_t size = sizeof vm;
    CHECK(sysctlbyname("kern.hv_vmm_present", &vm, &size, NULL, 0) == 0 && vm == 1, "only in a virtual machine");
    uint64_t host = open_hidden(400, 300);
    CHECK(host != 0u, "open");
    NSWindow *win = window_of(host);
    NSRect vis = NSScreen.mainScreen.visibleFrame, f = NSMakeRect(NSMinX(vis) + 200, NSMinY(vis) + 200, 400, 300);
    [win setFrame:f display:YES];
    [NSApp activateIgnoringOtherApps:YES];
    [win makeKeyAndOrderFront:nil];
    for (int i = 0; i < 60; i++) (void)resize_turn(host);
    NSPoint at = NSMakePoint(NSMaxX(f) - 1, NSMinY(f) + 1);
    // On macOS 14 AppKit waits for the first drag before it lets go of the press, so that one is posted along.
    post_screen(win, NSEventTypeLeftMouseDown, at, 0);
    for (int step = 1; step <= 5; step++) {
        post_screen(win, NSEventTypeLeftMouseDragged, NSMakePoint(at.x + 20 * step, at.y - 10 * step), 0);
        for (int i = 0; i < 4; i++) (void)resize_turn(host);
    }
    post_screen(win, NSEventTypeLeftMouseUp, NSMakePoint(at.x + 100, at.y - 50), 0);
    for (int i = 0; i < 20; i++) (void)resize_turn(host);
    NSRect want = NSMakeRect(f.origin.x, f.origin.y - 50, 500, 350);
    CHECK(NSEqualRects(win.frame, want), "dragged to %s, not %s", NSStringFromRect(win.frame).UTF8String, NSStringFromRect(want).UTF8String);
    for (int to = 1; to >= 0; to--) {
        [win toggleFullScreen:nil];
        // AppKit moves the window once more a while after it says that it is back.
        for (double end = CACurrentMediaTime() + 3.0; CACurrentMediaTime() < end;) (void)resize_turn(host);
        CHECK(((win.styleMask & NSWindowStyleMaskFullScreen) != 0) == (to == 1), "full screen %s", to ? "on" : "off");
    }
    CHECK(NSEqualRects(win.frame, want), "back from full screen at %s, not %s", NSStringFromRect(win.frame).UTF8String, NSStringFromRect(want).UTF8String);
    blood_ui_close(host);

    // A window that filled the screen last time does so again once it shows, and goes back to its frame.
    float chrome[13] = { 0, 0, 0, 0, 0, 0, 0, 1, (float)f.origin.x, (float)f.origin.y, 640, 420, 2 };
    CHECK(blood_ui_set_window_chrome(0, chrome, 13) == 1u, "chrome");
    host = open_hidden(500, 300);
    win = window_of(host);
    want = NSMakeRect(f.origin.x, f.origin.y, 640, 420);
    for (double end = CACurrentMediaTime() + 0.5; CACurrentMediaTime() < end;) (void)resize_turn(host);
    CHECK(!(win.styleMask & NSWindowStyleMaskFullScreen) && !win.visible && NSEqualRects(win.frame, want), "hidden: %s", NSStringFromRect(win.frame).UTF8String);
    CHECK(blood_ui_set_visible(host, 1) == 1u, "show");
    for (double end = CACurrentMediaTime() + 3.0; CACurrentMediaTime() < end;) (void)resize_turn(host);
    CHECK((win.styleMask & NSWindowStyleMaskFullScreen) != 0, "opens in full screen");
    [win toggleFullScreen:nil];
    for (double end = CACurrentMediaTime() + 3.0; CACurrentMediaTime() < end;) (void)resize_turn(host);
    CHECK(!(win.styleMask & NSWindowStyleMaskFullScreen) && NSEqualRects(win.frame, want), "left full screen to %s", NSStringFromRect(win.frame).UTF8String);
    blood_ui_close(host);
    printf("fullscreen=ok\n");
    return true;
}

// Stands in for a web page: a view of the window's that has the keyboard.
@interface NovaPageView : NSTextView
@end
@implementation NovaPageView
@end

// A page that is covered or hidden still has AppKit's focus. Keys are ours then, and so must be the text.
static bool check_page_keys(void) {
    uint64_t host = open_hidden(300, 200);
    CHECK(host != 0u, "open");
    NSWindow *win = window_of(host);
    NovaPageView *page = [[NovaPageView alloc] initWithFrame:NSMakeRect(0, 0, 100, 100)];
    [win.contentView addSubview:page];
    CHECK([win makeFirstResponder:page], "page focus");
    page.hidden = YES;
    if (win.firstResponder != page) [win makeFirstResponder:page];
    UiImeCursor at = { .x = 10, .y = 10, .w = 1, .h = 16, .active = 1 };
    CHECK(blood_ui_set_ime_cursor(host, &at, 1) == 1u, "input method");
    drain(host);
    int got = 0;
    for (int i = 0; i < 3; i++) {
        NSString *c = [NSString stringWithFormat:@"%c", 'a' + i];
        [NSApp postEvent:[NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:win.windowNumber
            context:nil characters:c charactersIgnoringModifiers:c isARepeat:NO keyCode:110] atStart:NO];
        for (int turn = 0; turn < 10 && got <= i; turn++) {
            HostEvent evs[16];
            uint64_t n = blood_ui_poll(host, 5, evs, 16);
            for (uint64_t k = 0; k < n; k++) {
                uint8_t text[1024] = { 0 };
                if (evs[k].kind == UI_EV_COMMIT) { (void)blood_ui_ime_commit(host, text, sizeof(text)); got += text[0] == 'a' + i; }
            }
        }
    }
    CHECK(got == 3 && page.string.length == 0u, "%d of 3 letters, %lu in the page", got, (unsigned long)page.string.length);
    CHECK(win.firstResponder == metal_view_of(host), "first responder");
    blood_ui_close(host);
    printf("page_keys=ok ");
    return true;
}

// Three hundred letters typed while nobody reads the window's events: none is lost, in either way they come.
static bool check_typed(void) {
    uint64_t host = open_hidden(300, 200);
    CHECK(host != 0u, "open");
    NSWindow *win = window_of(host);
    for (int ime = 0; ime < 2; ime++) {
        UiImeCursor at = { .x = 10, .y = 10, .w = 1, .h = 16, .active = (uint32_t)ime };
        CHECK(blood_ui_set_ime_cursor(host, &at, 1) == 1u, "input method");
        drain(host);
        for (int i = 0; i < 300; i++) {
            NSString *c = [NSString stringWithFormat:@"%c", 'a' + i % 26];
            for (int up = 0; up < 2; up++) {
                NSEvent *key = [NSEvent keyEventWithType:up ? NSEventTypeKeyUp : NSEventTypeKeyDown location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:win.windowNumber
                    context:nil characters:c charactersIgnoringModifiers:c isARepeat:NO keyCode:110];
                [NSApp postEvent:key atStart:NO];
            }
        }
        int seen = 0;
        for (int turn = 0; turn < 200 && seen < 300; turn++) {
            HostEvent evs[64];
            uint64_t n = blood_ui_poll(host, 5, evs, 64);
            for (uint64_t i = 0; i < n; i++) {
                uint8_t text[1024] = { 0 };
                if (evs[i].kind == UI_EV_COMMIT) CHECK(blood_ui_ime_commit(host, text, sizeof(text)) == 1u, "commit %d", seen);
                else if (evs[i].kind == 8u) text[0] = (uint8_t)evs[i].b;
                else continue;
                CHECK(text[0] == 'a' + seen % 26, "letter %d is %c", seen, text[0]);
                seen++;
            }
        }
        CHECK(seen == 300, "%d of 300 letters, input method %d", seen, ime);
    }
    // Shift Command Y is a service's, and Option Command U nobody's. Both are the app's, the first time too.
    for (int i = 0; i < 4; i++) {
        bool y = i % 2 == 0;
        drain(host);
        NSString *c = y ? @"y" : @"u";
        [NSApp postEvent:[NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint modifierFlags:NSEventModifierFlagCommand | (y ? NSEventModifierFlagShift : NSEventModifierFlagOption)
            timestamp:0 windowNumber:win.windowNumber context:nil characters:c charactersIgnoringModifiers:y ? @"Y" : c isARepeat:NO keyCode:y ? 16 : 32] atStart:NO];
        HostEvent evs[16];
        int got = 0;
        for (int turn = 0; turn < 20 && !got; turn++) {
            uint64_t n = blood_ui_poll(host, 5, evs, 16);
            for (uint64_t k = 0; k < n; k++) got = got || (evs[k].kind == 7u && evs[k].a == (y ? 'y' : 'u'));
        }
        CHECK(got, "press %d of %s went elsewhere", i / 2 + 1, y ? "Shift Command Y" : "Option Command U");
    }
    blood_ui_close(host);
    printf("typed=ok ");
    return true;
}

// Rows that a scroll area has out of view: VoiceOver can ask for one, and the pointer doesn't find it under
// what it is hidden by.
static bool check_reveal(void) {
    uint64_t host = open_hidden(200, 200);
    CHECK(host != 0u, "open");
    static const char text[] = "HeadRow";
    UiA11yNode n[3] = { { .id = 20, .w = 100, .h = 40, .label_len = 4, .role = UI_A11Y_ROLE_BUTTON },
                        { .id = 21, .y = 40, .w = 100, .h = 100, .role = UI_A11Y_ROLE_SCROLL_VIEW },
                        { .id = 22, .parent = 21, .y = -40, .w = 100, .h = 40, .label_at = 4, .label_len = 3, .role = UI_A11Y_ROLE_LIST_ITEM } };
    CHECK(blood_ui_a11y_update(host, n, 3, NULL, 0, (const uint8_t *)text, sizeof(text) - 1, 0, 0) == 1u, "update");
    id head = nil, area = nil;
    for (id c in metal_view_of(host).accessibilityChildren) {
        if ([[c accessibilityRole] isEqualToString:NSAccessibilityButtonRole]) head = c;
        if ([[c accessibilityRole] isEqualToString:NSAccessibilityScrollAreaRole]) area = c;
    }
    CHECK(head && [[area accessibilityChildren] count] == 1, "elements");
    id row = [area accessibilityChildren][0];
    NSRect at = [row accessibilityFrame];
    CHECK(NSEqualRects(at, [head accessibilityFrame]), "the row lies under the head");
    NSPoint p = NSMakePoint(NSMidX(at), NSMidY(at));
    CHECK([area accessibilityHitTest:p] == nil && [head accessibilityHitTest:p] == head, "hit");
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
    CHECK([[row accessibilityActionNames] containsObject:@"AXScrollToVisible"] && [[row accessibilityActionNames] containsObject:NSAccessibilityPressAction], "actions");
    drain(host);
    [row accessibilityPerformAction:@"AXScrollToVisible"];
    [row accessibilityPerformAction:NSAccessibilityPressAction];
#pragma clang diagnostic pop
    HostEvent evs[8];
    uint64_t got = blood_ui_poll(host, 20, evs, 8);
    int step = 0;
    for (uint64_t i = 0; i < got; i++) {
        if (evs[i].kind != UI_EV_A11Y_ACTION || evs[i].a != 22) continue;
        if (step == 0 && evs[i].mods == UI_A11Y_ACT_REVEAL) step = 1;
        else if (step == 1 && evs[i].mods == UI_A11Y_ACT_PRESS) step = 2;
    }
    CHECK(step == 2, "asked: %d", step);
    blood_ui_close(host);
    printf("reveal=ok ");
    return true;
}

// A text field of the app's own, as VoiceOver asks for it: byte places become UTF-16 ones.
static bool check_own_text(void) {
    uint64_t host = open_hidden(200, 100);
    CHECK(host != 0u, "open");
    static const char text[] = "Message" "h\u00e9 \U0001F600\nyou";
    UiA11yNode n = { .id = 7, .w = 100, .h = 20, .label_len = 7, .value_at = 7, .value_len = 12, .pos_in_set = 3, .set_size = 8, .role = UI_A11Y_ROLE_TEXT_FIELD, .reserved = 3 };
    CHECK(blood_ui_a11y_update(host, &n, 1, NULL, 0, (const uint8_t *)text, sizeof(text) - 1, 0, 0) == 1u, "update");
    id el = nil;
    for (id c in metal_view_of(host).accessibilityChildren) if ([[c accessibilityLabel] isEqualToString:@"Message"]) el = c;
    CHECK(el != nil, "not found");
    CHECK([[el accessibilityRole] isEqualToString:NSAccessibilityTextAreaRole], "role %s", [[el accessibilityRole] UTF8String]);
    CHECK([[el accessibilityValue] isEqualToString:@"h\u00e9 \U0001F600\nyou"] && [el accessibilityNumberOfCharacters] == 9, "value %s", [[el accessibilityValue] UTF8String]);
    NSRange r = [el accessibilitySelectedTextRange];
    CHECK(r.location == 2 && r.length == 3 && [[el accessibilitySelectedText] isEqualToString:@" \U0001F600"], "selection %lu, %lu", r.location, r.length);
    CHECK([[el accessibilityStringForRange:NSMakeRange(6, 99)] isEqualToString:@"you"], "string for range");
    CHECK([el accessibilityLineForIndex:7] == 1 && NSEqualRanges([el accessibilityRangeForLine:1], NSMakeRange(6, 3)), "lines");
    // To an input method, once the app takes what it replaces: it reads all of it, and names a range before its text.
    NSView<NSTextInputClient> *view = (NSView<NSTextInputClient> *)metal_view_of(host);
    CHECK(view.selectedRange.location == NSNotFound && [view attributedSubstringForProposedRange:NSMakeRange(0, 9) actualRange:NULL] == nil, "told without being asked to");
    n.reserved = 7;
    CHECK(blood_ui_a11y_update(host, &n, 1, NULL, 0, (const uint8_t *)text, sizeof(text) - 1, 7, 1) == 1u, "update");
    UiImeCursor caret = { .w = 1, .h = 16, .sel_start = 3, .sel_end = 8, .active = 1 };
    CHECK(blood_ui_set_ime_cursor(host, &caret, 1) == 1u, "caret");
    NSRange got;
    CHECK(NSEqualRanges(view.selectedRange, NSMakeRange(2, 3)) && [[view attributedSubstringForProposedRange:NSMakeRange(4, 99) actualRange:&got].string isEqualToString:@"\U0001F600\nyou"] && got.location == 3, "read");
    drain(host);
    [view insertText:@"e" replacementRange:NSMakeRange(1, 1)];
    [view insertText:@"x" replacementRange:NSMakeRange(2, 3)];
    [view insertText:@"y" replacementRange:NSMakeRange(7, 9)];
    HostEvent said[8];
    uint64_t heard = blood_ui_poll(host, 20, said, 8);
    CHECK(heard >= 4 && said[0].kind == UI_EV_SELECT_TEXT && said[0].a == 1 && said[0].b == 3 && said[1].kind == UI_EV_COMMIT && said[2].kind == UI_EV_COMMIT && said[3].kind == UI_EV_COMMIT, "a range before its text: %llu", heard);
    [view setMarkedText:@"yo" selectedRange:NSMakeRange(2, 0) replacementRange:NSMakeRange(6, 3)];
    heard = blood_ui_poll(host, 20, said, 8);
    CHECK(heard >= 2 && said[0].kind == UI_EV_SELECT_TEXT && said[0].a == 9 && said[0].b == 12 && said[1].kind == UI_EV_PREEDIT, "a range before what is composed: %llu", heard);
    [view unmarkText];
    // A node that says what it is: a heading\'s value is its level, a tab's whether it's chosen.
    UiA11yNode as[2] = { { .id = 8, .w = 100, .h = 20, .label_len = 7, .role = UI_A11Y_ROLE_LABEL, .reserved = (3u << 8) | (2u << 13) },
                         { .id = 9, .w = 100, .h = 20, .label_len = 7, .role = UI_A11Y_ROLE_BUTTON, .flags = UI_A11Y_FLAG_SELECTED, .reserved = 4u << 8 } };
    CHECK(blood_ui_a11y_update(host, as, 2, NULL, 0, (const uint8_t *)text, sizeof(text) - 1, 0, 0) == 1u, "update");
    int right = 0;
    for (id c in metal_view_of(host).accessibilityChildren) {
        if ([[c accessibilityRole] isEqualToString:@"AXHeading"]) right += [[c accessibilityValue] isEqual:@2] && [[c accessibilityLabel] isEqualToString:@"Message"];
        if ([[c accessibilitySubrole] isEqualToString:NSAccessibilityTabButtonSubrole]) right += [[c accessibilityValue] isEqual:@1] && [[c accessibilityTitle] isEqualToString:@"Message"];
    }
    CHECK(right == 2, "roles: %d", right);
    // A splitter in a column: it lies flat, and VoiceOver's increment is the focus and Down.
    UiA11yNode grip = { .id = 10, .w = 100, .h = 4, .label_len = 7, .role = UI_A11Y_ROLE_GROUP, .reserved = (1u << 8) | (2u << 13) };
    CHECK(blood_ui_a11y_update(host, &grip, 1, NULL, 0, (const uint8_t *)text, sizeof(text) - 1, 0, 0) == 1u, "update");
    for (id c in metal_view_of(host).accessibilityChildren) {
        bool is = [[c accessibilityRole] isEqualToString:NSAccessibilitySplitterRole];
        CHECK([c isAccessibilitySelectorAllowed:@selector(accessibilityPerformIncrement)] == is, "who steps");
        if (!is) continue;
        CHECK([c accessibilityOrientation] == NSAccessibilityOrientationHorizontal, "orientation");
        drain(host);
        CHECK([c accessibilityPerformIncrement], "increment");
        HostEvent evs[8];
        uint64_t n = blood_ui_poll(host, 20, evs, 8);
        int step = 0;
        for (uint64_t i = 0; i < n; i++) {
            if (step == 0 && evs[i].kind == UI_EV_A11Y_ACTION && evs[i].mods == UI_A11Y_ACT_FOCUS && evs[i].a == 10) step = 1;
            else if (step == 1 && evs[i].kind == 7u && evs[i].a == 0xF701) step = 2;
        }
        CHECK(step == 2, "steps: %d", step);
        right++;
    }
    CHECK(right == 3, "no splitter");
    // A table of two rows and two columns, the second sorted downwards, and words that are painted.
#define AS_NODE(ID, PARENT, AS, LEVEL) { .id = ID, .parent = PARENT, .w = 100, .h = 20, .label_len = 7, .role = UI_A11Y_ROLE_GROUP, .reserved = (AS##u << 8) | (LEVEL##u << 13) }
    UiA11yNode t[] = { AS_NODE(20, 0, 19, 0), AS_NODE(21, 20, 20, 0), AS_NODE(22, 21, 22, 0), AS_NODE(23, 21, 22, 2),
                       AS_NODE(24, 20, 20, 0), AS_NODE(25, 24, 21, 0), AS_NODE(26, 24, 21, 0), AS_NODE(27, 0, 18, 0) };
    CHECK(blood_ui_a11y_update(host, t, 8, NULL, 0, (const uint8_t *)text, sizeof(text) - 1, 0, 0) == 1u, "update");
    id table = nil, words = nil;
    for (id c in metal_view_of(host).accessibilityChildren) {
        if ([[c accessibilityRole] isEqualToString:NSAccessibilityTableRole]) table = c;
        if ([[c accessibilityRole] isEqualToString:NSAccessibilityStaticTextRole]) words = c;
    }
    CHECK(table && [table accessibilityRowCount] == 2 && [table accessibilityColumnCount] == 2 && [[table accessibilityRows] count] == 2, "table");
    NSAccessibilityElement *first = (id)[table accessibilityRows][0], *second = (id)[table accessibilityRows][1];
    id cell = [second accessibilityChildren][1], head = [first accessibilityChildren][1];
    CHECK([[second accessibilityRole] isEqualToString:NSAccessibilityRowRole] && [second accessibilityIndex] == 1, "row");
    CHECK(NSEqualRanges([cell accessibilityRowIndexRange], NSMakeRange(1, 1)) && NSEqualRanges([cell accessibilityColumnIndexRange], NSMakeRange(1, 1)), "cell's place");
    CHECK([[cell accessibilityColumnHeaderUIElements] isEqual:@[ head ]] && [head accessibilitySortDirection] == NSAccessibilitySortDirectionDescending, "header");
    // What AppKit leaves out by itself is told in the older way.
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
    CHECK([[cell accessibilityAttributeNames] containsObject:@"AXRowIndexRange"] && [[head accessibilityAttributeValue:@"AXSortDirection"] isEqualToString:@"AXDescendingSortDirection"], "older names");
#pragma clang diagnostic pop
    CHECK([[words accessibilityValue] isEqualToString:@"Message"] && [words accessibilityLabel] == nil, "words");
    // Empty, it's still found, with the caret at its start.
    n.value_len = n.pos_in_set = n.set_size = 0;
    n.reserved = 1;
    CHECK(blood_ui_a11y_update(host, &n, 1, NULL, 0, (const uint8_t *)text, sizeof(text) - 1, 0, 0) == 1u, "update");
    CHECK([[el accessibilityRole] isEqualToString:NSAccessibilityTextFieldRole] && [el accessibilitySelectedTextRange].location == 0, "empty");
    blood_ui_close(host);
    printf("own_text=ok ");
    return true;
}

// A tree: an open folder with a file in it, a closed folder and a file. The level is in `pad`, whether it opens in
// the role's level.
#define TREE_NODE(ID, PARENT, AS, LEVEL, OPENS, FLAGS) { .id = ID, .parent = PARENT, .w = 100, .h = 20, .label_len = 7, .role = UI_A11Y_ROLE_GROUP, .flags = FLAGS, .reserved = (AS##u << 8) | (OPENS##u << 13), .pad = LEVEL }
#define TREE_NODES TREE_NODE(30, 0, 23, 0, 0, 0), TREE_NODE(31, 30, 24, 1, 1, UI_A11Y_FLAG_EXPANDED), TREE_NODE(32, 30, 24, 2, 0, UI_A11Y_FLAG_SELECTED), \
                   TREE_NODE(33, 30, 24, 1, 1, 0), TREE_NODE(34, 30, 24, 1, 0, 0)

// Whether opening or closing `row` sends the focus to node `id` and then the arrow `key`; with a `key` of 0, nothing.
static bool sends(uint64_t host, id row, BOOL open, int32_t id, int32_t key) {
    drain(host);
    [row setAccessibilityDisclosed:open];
    HostEvent evs[8];
    uint64_t n = blood_ui_poll(host, 20, evs, 8);
    int step = 0;
    for (uint64_t i = 0; i < n; i++) {
        if (evs[i].kind == UI_EV_A11Y_ACTION) step = step == 0 && evs[i].mods == UI_A11Y_ACT_FOCUS && evs[i].a == id ? 1 : 9;
        else if (evs[i].kind == 7u) step = step == 1 && evs[i].a == key ? 2 : 9;
    }
    return step == (key ? 2 : 0);
}

static bool check_tree(void) {
    uint64_t host = open_hidden(200, 200);
    CHECK(host != 0u, "open");
    static const char text[] = "Message";
    UiA11yNode t[] = { TREE_NODES };
    CHECK(blood_ui_a11y_update(host, t, 5, NULL, 0, (const uint8_t *)text, sizeof(text) - 1, 0, 0) == 1u, "update");
    id tree = nil;
    for (id c in metal_view_of(host).accessibilityChildren) if ([[c accessibilityRole] isEqualToString:NSAccessibilityOutlineRole]) tree = c;
    NSArray *rows = [tree accessibilityRows];
    CHECK(rows.count == 4, "rows: %lu", (unsigned long)rows.count);
    id folder = rows[0], inner = rows[1], closed = rows[2], file = rows[3];
    for (id r in rows) CHECK([[r accessibilityRole] isEqualToString:NSAccessibilityRowRole] && [[r accessibilitySubrole] isEqualToString:NSAccessibilityOutlineRowSubrole], "role");
    CHECK([folder accessibilityDisclosureLevel] == 0 && [inner accessibilityDisclosureLevel] == 1 && [file accessibilityDisclosureLevel] == 0, "levels");
    CHECK([folder isAccessibilityDisclosed] && ![inner isAccessibilityDisclosed] && ![closed isAccessibilityDisclosed], "open");
    CHECK([inner accessibilityDisclosedByRow] == folder && [closed accessibilityDisclosedByRow] == nil, "in what");
    CHECK([[folder accessibilityDisclosedRows] isEqual:@[ inner ]] && [[closed accessibilityDisclosedRows] count] == 0, "what is in it");
    CHECK([[tree accessibilitySelectedRows] isEqual:@[ inner ]] && [closed accessibilityIndex] == 2, "chosen");
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
    CHECK([folder accessibilityIsAttributeSettable:@"AXDisclosing"] && [closed accessibilityIsAttributeSettable:@"AXDisclosing"] && ![file accessibilityIsAttributeSettable:@"AXDisclosing"], "who opens");
    CHECK([[closed accessibilityAttributeNames] containsObject:@"AXDisclosureLevel"] && [[inner accessibilityAttributeValue:@"AXDisclosureLevel"] isEqual:@1], "older names");
#pragma clang diagnostic pop
    CHECK(sends(host, closed, YES, 33, 0xF703) && sends(host, folder, NO, 31, 0xF702), "the arrows");
    CHECK(sends(host, folder, YES, 31, 0) && sends(host, closed, NO, 33, 0) && sends(host, file, YES, 34, 0), "nothing to do");
    blood_ui_close(host);
    printf("tree=ok ");
    return true;
}

// nova_smoke --table SECONDS: a window with that table and that tree, for another program to ask about.
static bool show_table(int secs) {
    uint64_t host = blood_ui_open(300, 200, (const uint8_t *)"nova-table", 10, UI_WINDOW_STANDARD);
    CHECK(host != 0u, "open");
    static const char text[] = "Message";
    UiA11yNode t[] = { AS_NODE(20, 0, 19, 0), AS_NODE(21, 20, 20, 0), AS_NODE(22, 21, 22, 0), AS_NODE(23, 21, 22, 2),
                       AS_NODE(24, 20, 20, 0), AS_NODE(25, 24, 21, 0), AS_NODE(26, 24, 21, 0), AS_NODE(27, 0, 18, 0), TREE_NODES };
    CHECK(blood_ui_a11y_update(host, t, 13, NULL, 0, (const uint8_t *)text, sizeof(text) - 1, 0, 0) == 1u, "update");
    HostEvent evs[32];
    for (int i = 0; i < secs * 20; i++) (void)blood_ui_poll(host, 50, evs, 32);
    blood_ui_close(host);
    return true;
}

static double now_s(void) { return CACurrentMediaTime(); }

// Draws one red quad with ticks asked for; answers how long that took.
static double present_red(uint64_t host) {
    QuadInst q;
    memset(&q, 0, sizeof(q));
    q.rect = (blood_f32x4){ 0.0f, 0.0f, 400.0f, 300.0f };
    q.fill = (blood_f16x4){ (_Float16)1.0f, (_Float16)0.0f, (_Float16)0.0f, (_Float16)1.0f };
    double t = now_s();
    (void)blood_ui_present_frame(host, &q, 1, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, 1uLL | 6uLL, 0);
    return now_s() - t;
}

// Polls for `secs`, counting ticks and sizes, which ask for a frame.
static void hear(uint64_t host, double secs, int *ticks, int *sizes) {
    *ticks = *sizes = 0;
    for (double end = now_s() + secs; now_s() < end;) {
        HostEvent evs[32];
        uint64_t n = blood_ui_poll(host, 10, evs, 32);
        for (uint64_t i = 0; i < n; i++) {
            if (evs[i].kind == 1u) (*ticks)++;
            if (evs[i].kind == 2u) (*sizes)++;
        }
    }
}

static bool g_overlay; // Whether part of it lies in the overlay.

// The same with nothing left to move.
static double present_still(uint64_t host) {
    QuadInst q[2];
    memset(q, 0, sizeof(q));
    q[0].rect = (blood_f32x4){ 0.0f, 0.0f, 400.0f, 300.0f };
    q[1].rect = (blood_f32x4){ 10.0f, 10.0f, 100.0f, 100.0f };
    q[1].flags = UI_FLAG_OVERLAY;
    double t = now_s();
    (void)blood_ui_present_frame(host, q, g_overlay ? 2 : 1, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, 6uLL, 0);
    return now_s() - t;
}

// Draws whenever a frame is asked for, until none has been for 0.7 s; answers how many were.
static int hear_out(uint64_t host) {
    int all = 0, ticks, sizes;
    for (double quiet = now_s(); now_s() - quiet < 0.7 && all < 60;) {
        hear(host, 0.02, &ticks, &sizes);
        if (!sizes) continue;
        all++;
        (void)present_still(host);
        quiet = now_s();
    }
    return all;
}

static double g_drawable_delay;
static _Atomic int g_refuse_overlay;
static atomic_int g_refusals, g_drawables; // How many are still refused, and how many were given.
static id slow_drawable(id self, SEL cmd) {
    if (g_drawable_delay > 0.0) usleep((useconds_t)(g_drawable_delay * 1e6));
    if (g_refuse_overlay > 0 && strcmp(object_getClassName(self), "SlowOverlay") == 0) {
        g_refuse_overlay--;
        return nil;
    }
    if (atomic_load(&g_refusals) > 0) {
        atomic_fetch_sub(&g_refusals, 1);
        return nil;
    }
    struct objc_super up = { self, class_getSuperclass(object_getClass(self)) };
    id d = ((id (*)(struct objc_super *, SEL))objc_msgSendSuper)(&up, cmd);
    if (d) atomic_fetch_add(&g_drawables, 1);
    return d;
}
// Stands in for a GPU that fails: the next command buffers say they ended in an error.
static atomic_int g_failures;
static IMP g_real_status;
static MTLCommandBufferStatus failed_status(id self, SEL cmd) {
    if (atomic_load(&g_failures) > 0) {
        atomic_fetch_sub(&g_failures, 1);
        return MTLCommandBufferStatusError;
    }
    return ((MTLCommandBufferStatus (*)(id, SEL))g_real_status)(self, cmd);
}

// What the host says on stderr meanwhile, so that what a check provokes itself isn't taken for a fault.
static FILE *g_told;
static int g_stderr = -1;
static void told_begin(void) {
    fflush(stderr);
    g_told = tmpfile();
    g_stderr = dup(STDERR_FILENO);
    if (g_told) (void)dup2(fileno(g_told), STDERR_FILENO);
}
static void told_end(char *out, size_t cap) {
    fflush(stderr);
    (void)dup2(g_stderr, STDERR_FILENO);
    close(g_stderr);
    size_t n = 0u;
    if (g_told) { rewind(g_told); n = fread(out, 1u, cap - 1u, g_told); fclose(g_told); }
    out[n] = 0;
}

static bool g_seen = true;
static NSWindowOcclusionState seen_state(id self, SEL cmd) { (void)self; (void)cmd; return g_seen ? NSWindowOcclusionStateVisible : 0; }

static void tell_seen(NSWindow *win, bool seen) {
    g_seen = seen;
    [win.delegate windowDidChangeOcclusionState:[NSNotification notificationWithName:NSWindowDidChangeOcclusionStateNotification object:win]];
}

static void slow_down(CALayer *layer, const char *name) {
    SEL sel = @selector(nextDrawable);
    Class c = objc_allocateClassPair(object_getClass(layer), name, 0);
    class_addMethod(c, sel, (IMP)slow_drawable, method_getTypeEncoding(class_getInstanceMethod(object_getClass(layer), sel)));
    objc_registerClassPair(c);
    object_setClass(layer, c);
}

// A drawable that comes late costs a frame, not a wait, and brings another; a window nobody sees ticks
// slowly and draws itself once it's seen.
static bool check_cover(void) {
    // Shown, as only a shown window asks for frames, but off the screen, and it never takes the keyboard.
    uint64_t host = blood_ui_open(400, 300, (const uint8_t *)"cover", 5, UI_WINDOW_OVERLAY_HUD | UI_WINDOW_NO_KEY | UI_WINDOW_START_HIDDEN);
    CHECK(host != 0u, "open");
    NSWindow *win = window_of(host);
    Method state = class_getInstanceMethod(NSWindow.class, @selector(occlusionState));
    IMP real_state = method_setImplementation(state, (IMP)seen_state);
    [win setFrameOrigin:NSMakePoint(-9000, -9000)];
    (void)blood_ui_set_visible(host, 1);
    int ticks, sizes;
    (void)present_red(host);
    hear(host, 0.1, &ticks, &sizes);

    slow_down(metal_view_of(host).layer, "SlowLayer");
    // One that comes late: frames are skipped, not waited for, and asked for again once it's there.
    (void)hear_out(host);
    atomic_store(&g_drawables, 0);
    g_drawable_delay = 0.6;
    double first = present_still(host), second = present_still(host);
    CHECK(first < 0.3 && second < 0.3, "waited %.3f and %.3f s", first, second);
    g_drawable_delay = 0.0;
    (void)hear_out(host);
    CHECK(atomic_load(&g_drawables) >= 1, "nothing drawn once it came");

    // A frame is asked for again too after a command buffer the GPU fails. The renderer asks twice for the status, and frame_follow once.
    id<MTLDevice> dev = ((CAMetalLayer *)metal_view_of(host).layer).device;
    Class cb = object_getClass([[dev newCommandQueue] commandBuffer]);
    Method status = class_getInstanceMethod(cb, @selector(status));
    g_real_status = method_getImplementation(status);
    (void)class_replaceMethod(cb, @selector(status), (IMP)failed_status, method_getTypeEncoding(status));
    (void)hear_out(host);
    char told[600];
    told_begin();
    atomic_store(&g_failures, 3);
    (void)present_still(host);
    int again = hear_out(host);
    told_end(told, sizeof(told));
    static const char fault[] = "ui metal: command buffer failed (status=5): unknown\n";
    CHECK(strcmp(told, fault) == 0, "a failed frame said \"%s\"", told);
    CHECK(again >= 1 && again < 40 && atomic_load(&g_failures) == 0, "failed by the GPU: %d asks, %d left", again, atomic_load(&g_failures));
    (void)class_replaceMethod(cb, @selector(status), g_real_status, method_getTypeEncoding(status));

    // And for the layer above other views, whose drawable is its own.
    NSView *above = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 50, 50)];
    [win.contentView addSubview:above];
    g_overlay = true;
    (void)present_still(host);
    CALayer *over = nil;
    for (NSView *v in win.contentView.subviews) if ([NSStringFromClass(v.class) isEqualToString:@"UiOverlayMetalView"]) over = v.layer;
    CHECK(over != nil, "no overlay view");
    slow_down(over, "SlowOverlay");
    (void)hear_out(host);
    g_refuse_overlay = 2;
    (void)present_still(host);
    again = hear_out(host);
    CHECK(again >= 1 && again < 40 && g_refuse_overlay == 0, "overlay refused: %d asks, %d left", again, g_refuse_overlay);
    g_overlay = false;
    [above removeFromSuperview];

    // The last frame of an animation: whatever keeps it from the screen, others are asked for until one
    // gets there, and then no more.
    const struct { double delay; int refusals; const char *name; } ends[] = {
        { 0.0, 1, "refused once" }, { 0.0, 5, "refused five times" }, { 0.2, 0, "late" }, { 0.2, 2, "late, and refused twice" },
    };
    for (size_t e = 0; e < sizeof(ends) / sizeof(ends[0]); e++) {
        hear_out(host);
        g_drawable_delay = ends[e].delay;
        atomic_store(&g_refusals, ends[e].refusals);
        atomic_store(&g_drawables, 0);
        (void)present_still(host);
        int asks = hear_out(host);
        CHECK(atomic_load(&g_drawables) >= 1 && atomic_load(&g_refusals) == 0, "%s: never drawn, after %d asks", ends[e].name, asks);
        CHECK(asks >= 1 && asks < 40, "%s: %d asks", ends[e].name, asks);
    }
    g_drawable_delay = 0.0;

    tell_seen(win, false);
    hear(host, 0.2, &ticks, &sizes);
    (void)present_red(host);
    hear(host, 1.0, &ticks, &sizes);
    CHECK(ticks >= 4 && ticks <= 12, "%d ticks in a second unseen", ticks);
    tell_seen(win, true);
    hear(host, 0.2, &ticks, &sizes);
    CHECK(sizes >= 1, "no frame asked for when seen again");
    method_setImplementation(state, real_state);
    blood_ui_close(host);
    printf("cover=ok ");
    return true;
}

// nova_smoke --cover SECONDS: a small window drawing all the time, by hand, seen, then behind another of
// this process, then seen again. Neither takes the keyboard.
static bool cover_real(double secs) {
    uint64_t host = open_hidden(400, 300);
    CHECK(host != 0u, "open");
    NSWindow *win = window_of(host);
    NSRect vis = NSScreen.mainScreen.visibleFrame;
    NSRect at = NSMakeRect(NSMinX(vis) + 60, NSMinY(vis) + 60, 400, 300);
    [win setFrame:at display:YES];
    win.level = NSFloatingWindowLevel;
    [win orderFrontRegardless];
    NSWindow *cover = [[NSWindow alloc] initWithContentRect:NSInsetRect(at, -40, -40) styleMask:NSWindowStyleMaskBorderless backing:NSBackingStoreBuffered defer:NO];
    cover.releasedWhenClosed = NO;
    cover.backgroundColor = NSColor.darkGrayColor;
    cover.level = NSFloatingWindowLevel;
    const char *names[] = { "seen", "covered", "seen again" };
    for (int phase = 0; phase < 3; phase++) {
        if (phase == 1) [cover orderFrontRegardless];
        if (phase == 2) [cover orderOut:nil];
        int frames = 0, all_ticks = 0, all_sizes = 0;
        double worst = 0.0;
        (void)present_red(host);
        for (double end = now_s() + secs; now_s() < end;) {
            int ticks, sizes;
            hear(host, 0.004, &ticks, &sizes);
            all_ticks += ticks;
            all_sizes += sizes;
            if (!ticks && !sizes) continue;
            worst = fmax(worst, present_red(host));
            frames++;
        }
        printf("%s: visible=%d ticks=%d asks=%d frames=%d worst=%.1f ms\n", names[phase],
               (win.occlusionState & NSWindowOcclusionStateVisible) != 0, all_ticks, all_sizes, frames, worst * 1000.0);
    }
    [cover close];
    blood_ui_close(host);
    return true;
}

// nova_smoke --watch SECONDS: an ordinary window that draws all the time and says each second how that went,
// to be minimised, covered, moved to another space or pointed at by hand. A click gives the pointer its
// next shape, and keys are named, so Back and Forward can be tried.
static bool watch(int secs) {
    uint64_t host = blood_ui_open(400, 300, (const uint8_t *)"nova-watch", 10, UI_WINDOW_STANDARD);
    CHECK(host != 0u, "open");
    NSWindow *win = window_of(host);
    uint32_t shape = 0;
    (void)present_red(host);
    for (int at = 0; at < secs; at++) {
        int ticks = 0, sizes = 0, frames = 0, w16 = 0;
        double worst = 0.0;
        for (double end = now_s() + 1.0; now_s() < end;) {
            HostEvent evs[32];
            uint64_t n = blood_ui_poll(host, 4, evs, 32);
            bool draw = false;
            for (uint64_t i = 0; i < n; i++) {
                if (evs[i].kind == 1u) { ticks++; draw = true; }
                if (evs[i].kind == 2u) { sizes++; draw = true; w16 = evs[i].a; }
                if (evs[i].kind == 7u) { printf("key %x mods %x\n", (unsigned)evs[i].a, evs[i].mods); }
                if (evs[i].kind == 4u) { shape = (shape + 1u) % 27u; (void)blood_ui_set_cursor(host, shape); printf("shape %u\n", shape); }
            }
            if (!draw) continue;
            worst = fmax(worst, present_red(host));
            frames++;
        }
        if (w16) printf("last width %d\n", w16 / 16);
        printf("%d: seen=%d mini=%d ticks=%d asks=%d frames=%d worst=%.0f ms\n", at,
               (win.occlusionState & NSWindowOcclusionStateVisible) != 0, win.isMiniaturized, ticks, sizes, frames, worst * 1000.0);
        fflush(stdout);
    }
    blood_ui_close(host);
    return true;
}

// The colour in the middle of the window as the screen shows it, from a picture taken by the system.
static int seen_shade(NSWindow *win) {
    char cmd[200], path[] = "/tmp/nova-ends.png";
    NSRect f = win.frame;
    const double top = NSScreen.screens[0].frame.size.height - NSMaxY(f);
    snprintf(cmd, sizeof(cmd), "/usr/sbin/screencapture -x -R%d,%d,20,20 %s", (int)(NSMinX(f) + 200), (int)(top + 150), path);
    if (system(cmd) != 0) return -1;
    NSBitmapImageRep *rep = [NSBitmapImageRep imageRepWithData:[NSData dataWithContentsOfFile:@(path)]];
    NSColor *c = [[rep colorAtX:rep.pixelsWide / 2 y:rep.pixelsHigh / 2] colorUsingColorSpace:NSColorSpace.sRGBColorSpace];
    return (int)lround(c.greenComponent * 255.0);
}

// nova_smoke --ends N: an animation of half a second that ends N times, each time on another shade. After
// each the screen must show the last one.
static bool ends(int n) {
    uint64_t host = blood_ui_open(400, 300, (const uint8_t *)"nova-ends", 9, UI_WINDOW_STANDARD);
    CHECK(host != 0u, "open");
    NSWindow *win = window_of(host);
    int wrong = 0, frames = 0;
    double worst = 0.0;
    float now = 0.0f;
    for (int k = 0; k < n; k++) {
        const float goal = k % 2 ? 0.2f : 0.8f, from = now;
        const double t0 = now_s();
        bool moving = true;
        for (double end = t0 + 0.9; now_s() < end;) {
            HostEvent evs[32];
            bool draw = now_s() - t0 < 0.02 && moving;
            const uint64_t got = blood_ui_poll(host, 8, evs, 32);
            for (uint64_t i = 0; i < got; i++) draw = draw || evs[i].kind == 1u || evs[i].kind == 2u;
            if (!draw) continue;
            const double p = fmin((now_s() - t0) / 0.5, 1.0);
            now = from + (goal - from) * (float)p;
            moving = p < 1.0;
            QuadInst q;
            memset(&q, 0, sizeof(q));
            q.rect = (blood_f32x4){ 0.0f, 0.0f, 400.0f, 300.0f };
            q.fill = (blood_f16x4){ (_Float16)0.0f, (_Float16)now, (_Float16)0.0f, (_Float16)1.0f };
            const double t = now_s();
            (void)blood_ui_present_frame(host, &q, 1, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, (moving ? 1uLL : 0uLL) | 6uLL, 0);
            worst = fmax(worst, now_s() - t);
            frames++;
        }
        // Linear light in, sRGB on the screen; the VM's colours may be off by a little.
        const int want = (int)lround((1.055 * pow(goal, 1.0 / 2.4) - 0.055) * 255.0), got = seen_shade(win);
        if (abs(got - want) > 40) { wrong++; printf("%d: %d, not %d\n", k, got, want); fflush(stdout); }
    }
    printf("ends: %d of %d wrong, %d frames, worst %.0f ms\n", wrong, n, frames, worst * 1000.0);
    blood_ui_close(host);
    return wrong == 0;
}

#ifdef UI_NOVA_PAGES
#include "../webview/webview_abi.h"

// The colour at a point of the window's contents, as the screen shows it, as 0xRRGGBB.
static uint32_t seen_at(NSWindow *win, double x, double y) {
    char cmd[200], path[] = "/tmp/nova-pages.png";
    NSRect f = win.frame;
    snprintf(cmd, sizeof(cmd), "/usr/sbin/screencapture -x -R%d,%d,4,4 %s", (int)(NSMinX(f) + x), (int)(NSScreen.screens[0].frame.size.height - NSMinY(f) - win.contentView.frame.size.height + y), path);
    if (system(cmd) != 0) return 0xFFFFFFFFu;
    NSColor *c = [[[NSBitmapImageRep imageRepWithData:[NSData dataWithContentsOfFile:@(path)]] colorAtX:2 y:2] colorUsingColorSpace:NSColorSpace.sRGBColorSpace];
    return (uint32_t)lround(c.redComponent * 255.0) << 16 | (uint32_t)lround(c.greenComponent * 255.0) << 8 | (uint32_t)lround(c.blueComponent * 255.0);
}

static bool looks(uint32_t got, uint32_t want) {
    for (int i = 0; i < 24; i += 8) if (abs((int)(got >> i & 255u) - (int)(want >> i & 255u)) > 70) return false;
    return true;
}

// A page in an overlay, as the app's floating browser: the card it lies in is under it, and what opens later over
// it, for the eye, the pointer and the keys. The page stays the same view, wherever it is in the order.
static bool page_in_overlay(uint64_t host, NSWindow *win, uint32_t page) {
    NSView *view = nil;
    bool ok = true;
    for (int k = 0; k < 7; k++) {
        // 0 the card alone; 1 a box over a part of the page; 2 again without; 3 one over all of it that keeps
        // the keys; 4 without; 5 docked, under the card; 6 back
        const bool box = k == 1, whole = k == 3, docked = k == 5;
        QuadInst q[4];
        memset(q, 0, sizeof(q));
        q[0].rect = (blood_f32x4){ 0.0f, 0.0f, 480.0f, 320.0f };
        q[0].fill = (blood_f16x4){ (_Float16)0.0f, (_Float16)0.3f, (_Float16)0.0f, (_Float16)1.0f };
        q[1].rect = (blood_f32x4){ 180.0f, 40.0f, 240.0f, 240.0f };
        q[1].fill = (blood_f16x4){ (_Float16)1.0f, (_Float16)1.0f, (_Float16)1.0f, (_Float16)1.0f };
        q[2].rect = (blood_f32x4){ 200.0f, 60.0f, 200.0f, 200.0f };
        q[2].kind = docked ? 0u : 36u;
        q[3].rect = whole ? q[0].rect : (blood_f32x4){ 300.0f, 100.0f, 60.0f, 60.0f };
        q[3].fill = box || whole ? (blood_f16x4){ (_Float16)0.0f, (_Float16)0.0f, (_Float16)1.0f, (_Float16)1.0f } : (blood_f16x4){ 0 };
        for (int i = 1; i < 4; i++) q[i].flags = 4u;
        ImageInst at[2];
        memset(at, 0, sizeof(at));
        at[0].image = at[1].image = 0x20000000u | page;
        at[0].rect = at[0].clip = q[2].rect;
        at[0].tint = (blood_f16x4){ (_Float16)1.0f, (_Float16)1.0f, (_Float16)0.0f, (_Float16)0.0f };
        at[0].flags = docked ? 0u : 4u;
        at[1].rect = q[3].rect;
        at[1].flags = 8u;
        at[1].tint = (blood_f16x4){ (_Float16)0.0f, (_Float16)0.0f, (_Float16)0.0f, (_Float16)(whole ? 1.0f : 0.5f) };
        ClipRect hits[2];
        memset(hits, 0, sizeof(hits));
        hits[whole ? 1 : 0].rect = q[1].rect;
        hits[whole ? 0 : 1].rect = q[3].rect;
        (void)blood_ui_set_overlay_hits(host, hits, box || whole ? 2uLL : 1uLL, whole ? 1uLL : 0uLL);
        for (double end = now_s() + 0.5; now_s() < end;) {
            HostEvent evs[32];
            (void)blood_ui_poll(host, 20, evs, 32);
            (void)blood_ui_present_frame(host, q, 4, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, at, box || whole ? 2u : 1u, NULL, 0, 6uLL, 0);
        }
        NSView *cv = win.contentView;
        const uint32_t ground = seen_at(win, 60, 160), card = seen_at(win, 188, 160), low = seen_at(win, 250, 200), mid = seen_at(win, 330, 130);
        const uint32_t brown = 0xb45309u, blue = 0x0000ffu, white = 0xffffffu;
        const bool seen = whole ? looks(card, blue) && looks(low, blue) && looks(mid, blue) && looks(ground, blue)
            : looks(card, white) && looks(low, docked ? white : brown) && looks(mid, box ? blue : docked ? white : brown);
        NSView *(^under)(double, double) = ^NSView *(double x, double y) { return [cv hitTest:NSMakePoint(x, cv.isFlipped ? y : NSHeight(cv.bounds) - y)]; };
        NSView *found = nil;
        for (NSView *v in cv.subviews) if ([NSStringFromClass(v.class) isEqualToString:@"NovaClip"]) found = v;
        if (!view) view = found;
        NSView *a = under(250, 200), *b = under(330, 130), *c = under(188, 160);
        const bool page_a = [a isDescendantOf:found], page_b = [b isDescendantOf:found];
        const bool pointer = page_a == !(whole || docked) && page_b == !(whole || docked || box) && c && ![c isDescendantOf:found];
        // Beside a menu: what covers it only wants to hear of presses, so the page has the pointer, in a pane too.
        ClipRect all[2];
        memset(all, 0, sizeof(all));
        all[0].rect = q[0].rect;
        all[1].rect = q[3].rect;
        all[0].radii[0] = 1.0f;
        if (docked) {
            (void)blood_ui_set_overlay_hits(host, all, 2uLL, 0uLL);
            const bool by = [under(250, 200) isDescendantOf:found], item = ![under(330, 130) isDescendantOf:found];
            all[0].radii[0] = 0.0f;
            (void)blood_ui_set_overlay_hits(host, all, 2uLL, 0uLL);
            const bool covered = ![under(250, 200) isDescendantOf:found];
            printf("beside a menu: the page %d, its item %d, covered by another %d\n", by, item, covered);
            ok = ok && by && item && covered;
        }
        const bool keys = docked || [[found valueForKey:@"blocked"] boolValue] == whole;
        const bool order = cv.subviews.lastObject != found && found == view;
        printf("page in an overlay %d: %06x %06x %06x %06x, seen %d, pointer %d, keys %d, order %d\n", k, ground, card, low, mid, seen, pointer, keys, order);
        ok = ok && seen && pointer && keys && order;
    }
    return ok;
}

// A frame with the page in its card and, when `covered`, a palette over it all, as page_in_overlay's 6 and 3. `focus`
// is what has the engine's focus. Says whether the page has the keyboard after.
static bool page_frame(uint64_t host, NSWindow *win, uint32_t page, uint64_t focus, bool covered, bool moving) {
    QuadInst q[2];
    memset(q, 0, sizeof(q));
    q[0].rect = (blood_f32x4){ 180.0f, 40.0f, 240.0f, 240.0f };
    q[1].rect = (blood_f32x4){ 200.0f, 60.0f, 200.0f, 200.0f };
    q[1].kind = 36u;
    q[0].flags = q[1].flags = 4u;
    ImageInst at[2];
    memset(at, 0, sizeof(at));
    at[0].image = at[1].image = 0x20000000u | page;
    at[0].rect = at[0].clip = at[1].rect = q[1].rect;
    at[0].tint = (blood_f16x4){ (_Float16)1.0f, (_Float16)1.0f, (_Float16)0.0f, (_Float16)0.0f };
    at[0].flags = 4u;
    at[1].flags = 8u;
    at[1].tint = (blood_f16x4){ (_Float16)0.0f, (_Float16)0.0f, (_Float16)0.0f, (_Float16)1.0f };
    (void)blood_ui_present_frame(host, q, 2, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, at, covered ? 2u : 1u, NULL, 0, (moving ? 1uLL : 0uLL) | 6uLL | focus << UI_PRESENT_FOCUS_SHIFT, 0);
    HostEvent evs[16];
    (void)blood_ui_poll(host, 10, evs, 16);
    return win.firstResponder != metal_view_of(host);
}

// The page has the keyboard. Command J and Escape come back from it, as it has no use for them, and a letter and
// Tab don't. One that the page takes, as its Command E here, doesn't either.
static bool keys_left(uint64_t host, NSWindow *win, uint64_t page) {
    static const char js[] = "addEventListener('keydown', e => { if (e.metaKey && e.key == 'e') e.preventDefault(); })";
    (void)blood_ui_webview_op(page, WV_OP_EVAL, 0.0, (const uint8_t *)js, sizeof(js) - 1);
    (void)blood_ui_webview_op(page, WV_OP_FOCUS, 0.0, NULL, 0);
    drain(host);
    static const struct { const char *c; uint16_t code; NSEventModifierFlags mods; int32_t want; } keys[] = {
        { "e", kVK_ANSI_E, NSEventModifierFlagCommand, 0 }, { "j", kVK_ANSI_J, NSEventModifierFlagCommand, 'j' }, { "x", kVK_ANSI_X, 0, 0 },
        { "\t", kVK_Tab, 0, 0 }, { "\x1b", kVK_Escape, 0, 27 }, { "[", kVK_ANSI_LeftBracket, NSEventModifierFlagCommand, '[' } };
    bool ok = [win.firstResponder isKindOfClass:NSView.class] && win.firstResponder != metal_view_of(host);
    printf("keys a page leaves: focused %d", ok);
    for (size_t i = 0; i < sizeof(keys) / sizeof(keys[0]); i++) {
        NSString *c = @(keys[i].c);
        for (int up = 0; up < 2; up++) [NSApp postEvent:[NSEvent keyEventWithType:up ? NSEventTypeKeyUp : NSEventTypeKeyDown location:NSZeroPoint modifierFlags:keys[i].mods timestamp:0
            windowNumber:win.windowNumber context:nil characters:c charactersIgnoringModifiers:c isARepeat:NO keyCode:keys[i].code] atStart:NO];
        int32_t got = 0;
        uint32_t left = 0u;
        for (double end = now_s() + (keys[i].want ? 3.0 : 0.6); now_s() < end && !(got && got == keys[i].want);) {
            HostEvent evs[16];
            const uint64_t n = blood_ui_poll(host, 10, evs, 16);
            for (uint64_t k = 0; k < n; k++) if (evs[k].kind == 7u || evs[k].kind == 8u) { got = evs[k].kind == 7u ? evs[k].a : evs[k].b; left = evs[k].mods & UI_MOD_LEFT; }
        }
        const bool right = keys[i].want == 0 ? got == 0 : got != 0 && left != 0u && (keys[i].want == 27 || got == keys[i].want);
        printf(", %zu: %d%s", i, got, right ? "" : " WRONG");
        ok = ok && right;
    }
    // What gets the engine's focus takes the keyboard from the page, but what had it all along doesn't. A press on
    // the page gives it back, and the engine's focus goes.
    HostEvent evs[16];
    const bool page_first = win.firstResponder != metal_view_of(host);
    // In a window that isn't the active one, a press only brings it to the front.
    [NSApp activateIgnoringOtherApps:YES];
    [win makeKeyAndOrderFront:nil];
    for (double end = now_s() + 2.0; now_s() < end && !(win.isKeyWindow && NSApp.isActive);) (void)blood_ui_poll(host, 10, evs, 16);
    // A palette fades in: its field has the focus before anything covers the page. It closes, and the page still has
    // the keyboard.
    const uint32_t slot = (uint32_t)page;
    bool kept = page_frame(host, win, slot, 0uLL, false, false) && page_frame(host, win, slot, 5uLL, false, true);
    for (int i = 0; i < 4; i++) { [NSThread sleepForTimeInterval:0.03]; kept = page_frame(host, win, slot, 5uLL, true, i < 3) && kept; }
    kept = page_frame(host, win, slot, 0uLL, false, false) && kept;
    // The same with a letter typed into it, which needs the window's own view
    kept = page_frame(host, win, slot, 5uLL, true, false) && kept;
    const UiImeCursor at = { .x = 10, .y = 10, .w = 1, .h = 16, .active = 1 }, none = { 0 };
    (void)blood_ui_set_ime_cursor(host, &at, 1);
    for (int up = 0; up < 2; up++) [NSApp postEvent:[NSEvent keyEventWithType:up ? NSEventTypeKeyUp : NSEventTypeKeyDown location:NSZeroPoint modifierFlags:0 timestamp:0
        windowNumber:win.windowNumber context:nil characters:@"z" charactersIgnoringModifiers:@"z" isARepeat:NO keyCode:kVK_ANSI_Z] atStart:NO];
    drain(host);
    const bool lent = !page_frame(host, win, slot, 5uLL, true, false);
    (void)blood_ui_set_ime_cursor(host, &none, 1);
    (void)page_frame(host, win, slot, 0uLL, false, false);
    const bool returned = page_frame(host, win, slot, 0uLL, false, false);
    printf("; typed over the page: lent %d, given back %d", lent, returned);
    ok = ok && lent && returned;
    // It closes again, and what was chosen in it focuses something else.
    kept = page_frame(host, win, slot, 5uLL, true, false) && kept;
    const bool chosen = !page_frame(host, win, slot, 6uLL, false, false);
    // Back to the page, and then to the shell while something else always moves
    (void)blood_ui_webview_op(page, WV_OP_FOCUS, 0.0, NULL, 0);
    drain(host);
    kept = page_frame(host, win, slot, 6uLL, false, true) && kept;
    for (int i = 0; i < 4; i++) { (void)page_frame(host, win, slot, 7uLL, false, true); [NSThread sleepForTimeInterval:0.03]; }
    const bool field_first = chosen && win.firstResponder == metal_view_of(host);
    NSView *cv = win.contentView;
    const NSPoint on = [cv convertPoint:NSMakePoint(250, cv.isFlipped ? 200 : NSHeight(cv.bounds) - 200) toView:nil];
    for (int up = 0; up < 2; up++) [NSApp postEvent:[NSEvent mouseEventWithType:up ? NSEventTypeLeftMouseUp : NSEventTypeLeftMouseDown location:on modifierFlags:0 timestamp:0
        windowNumber:win.windowNumber context:nil eventNumber:1 clickCount:1 pressure:up ? 0 : 1] atStart:NO];
    const bool was_key = win.isKeyWindow, active = NSApp.isActive;
    ClipRect beside;
    memset(&beside, 0, sizeof(beside));
    beside.rect = (blood_f32x4){ 0.0f, 0.0f, 480.0f, 320.0f };
    beside.radii[0] = 1.0f;
    (void)blood_ui_set_overlay_hits(host, &beside, 1uLL, 0uLL);
    bool let_go = false, had = false, told = false;
    for (double end = now_s() + 1.5; now_s() < end;) {
        const uint64_t n = blood_ui_poll(host, 10, evs, 16);
        for (uint64_t k = 0; k < n; k++) told = told || (evs[k].kind == 4u && (evs[k].mods & UI_MOD_LEFT) != 0u);
        had = had || win.firstResponder != metal_view_of(host);
        for (uint64_t k = 0; k < n; k++) let_go = let_go || (evs[k].kind == UI_EV_A11Y_ACTION && evs[k].mods == UI_A11Y_ACT_FOCUS && evs[k].a == 0 && evs[k].b == 0);
    }
    const bool page_again = win.firstResponder != metal_view_of(host) && [win.firstResponder isKindOfClass:NSView.class];
    printf("; page first %d, a palette leaves it the keyboard %d, then what gets the focus %d, after a press the page %d, focus gone %d, the menu told %d (key %d, active %d, had it %d, now %s)\n", page_first, kept, field_first, page_again, let_go, told, was_key, active, had, object_getClassName(win.firstResponder));
    return ok && page_first && kept && field_first && page_again && let_go && told;
}

// nova_smoke --pages N, built with ui/webview/mac/webview_mac.m: a real page over a part of the window, moved,
// hidden and shown again, while the rest changes its colour N times. Each change must show. It doesn't take the
// keyboard.
static bool pages(int n) {
    uint64_t host = open_hidden(480, 320);
    CHECK(host != 0u, "open");
    NSWindow *win = window_of(host);
    NSMutableData *o = [NSMutableData data];
    const float ink[4] = { 0 };
    const double zoom = 1.0;
    put_u32(o, WV_STORE_PRIVATE);
    [o appendBytes:ink length:sizeof(ink)];
    [o appendBytes:&zoom length:sizeof(zoom)];
    put_text(o, "");
    put_text(o, "<body style='background:#b45309'><script>let i=0;setInterval(()=>{document.body.textContent=i++},50)</script>");
    for (int i = 0; i < 4; i++) put_text(o, "");
    put_u32(o, 0);
    uint64_t page = blood_ui_webview_open(o.bytes, o.length);
    CHECK(page != 0u, "page");
    win.level = NSFloatingWindowLevel;
    [win orderFrontRegardless];
    int wrong = 0, frames = 0, gone = 0;
    float now = 0.0f;
    // Until its first picture a page shows WebKit's own ground.
    for (double end = now_s() + 5.0; now_s() < end && ((blood_ui_webview_state(page) & WV_IS_LOADING) != 0u || now_s() < end - 4.0);) { HostEvent e[8]; (void)blood_ui_poll(host, 20, e, 8); }
    for (int k = 0; k < n; k++) {
        const float goal = k % 2 ? 0.05f : 0.6f, from = now;
        const double t0 = now_s();
        bool first = true, moving = true;
        for (double end = t0 + 0.4; now_s() < end;) {
            HostEvent evs[32];
            const uint64_t got = blood_ui_poll(host, 4, evs, 32);
            bool draw = first;
            first = false;
            for (uint64_t i = 0; i < got; i++) draw = draw || evs[i].kind == 1u || evs[i].kind == 2u;
            if (!draw) continue;
            const double p = fmin((now_s() - t0) / 0.2, 1.0);
            now = from + (goal - from) * (float)p;
            moving = p < 1.0;
            QuadInst q[2];
            memset(q, 0, sizeof(q));
            q[0].rect = (blood_f32x4){ 0.0f, 0.0f, 480.0f, 320.0f };
            q[0].fill = (blood_f16x4){ (_Float16)0.0f, (_Float16)now, (_Float16)0.0f, (_Float16)1.0f };
            // As the app's tab strip: in the layer above while a page shows, in the one below without.
            const bool page_shows = k % 3 != 2;
            q[1].rect = (blood_f32x4){ 100.0f, 100.0f, 40.0f, 80.0f };
            q[1].fill = (blood_f16x4){ (_Float16)0.0f, (_Float16)0.0f, (_Float16)1.0f, (_Float16)1.0f };
            q[1].flags = page_shows ? 4u : 0u;
            // Hidden in every third run, and somewhere else in each of the others.
            const float x = 200.0f + 10.0f * (float)(k % 4) + 20.0f * (float)p;
            ImageInst at;
            memset(&at, 0, sizeof(at));
            at.image = 0x20000000u | (uint32_t)page;
            at.rect = at.clip = (blood_f32x4){ x, 60.0f, 200.0f, 200.0f };
            at.tint = (blood_f16x4){ (_Float16)1.0f, (_Float16)1.0f, (_Float16)0.0f, (_Float16)0.0f };
            (void)blood_ui_present_frame(host, q, 2, NULL, 0, NULL, 0, NULL, 0, NULL, 0, NULL, 0, &at, page_shows ? 1u : 0u, NULL, 0, (moving ? 1uLL : 0uLL) | 6uLL, 0);
            frames++;
        }
        const int want = (int)lround((1.055 * pow(goal, 1.0 / 2.4) - 0.055) * 255.0);
        char cmd[200], path[] = "/tmp/nova-pages.png";
        NSRect f = win.frame;
        snprintf(cmd, sizeof(cmd), "/usr/sbin/screencapture -x -R%d,%d,80,20 %s", (int)(NSMinX(f) + 60), (int)(NSScreen.screens[0].frame.size.height - NSMaxY(f) + 160), path);
        if (system(cmd) != 0) return false;
        NSBitmapImageRep *rep = [NSBitmapImageRep imageRepWithData:[NSData dataWithContentsOfFile:@(path)]];
        // The ground at the left, and the mark at the right.
        NSColor *ground = [[rep colorAtX:rep.pixelsWide / 8 y:rep.pixelsHigh / 2] colorUsingColorSpace:NSColorSpace.sRGBColorSpace];
        NSColor *mark = [[rep colorAtX:rep.pixelsWide * 3 / 4 y:rep.pixelsHigh / 2] colorUsingColorSpace:NSColorSpace.sRGBColorSpace];
        const int got = (int)lround(ground.greenComponent * 255.0);
        const bool marked = mark.blueComponent > 0.7;
        if (k % 3 == 2) gone++;
        if (abs(got - want) > 40 || !marked) { wrong++; printf("%d: %d, not %d, mark %d, page %d\n", k, got, want, marked, k % 3 != 2); fflush(stdout); }
    }
    if (!page_in_overlay(host, win, (uint32_t)page)) wrong++;
    if (!keys_left(host, win, page)) wrong++;
    const bool shown = (blood_ui_webview_state(page) & WV_IS_OPEN) != 0u;
    printf("pages: %d of %d wrong, the page gone %d times, %d frames, page open %d\n", wrong, n, gone, frames, shown);
    (void)blood_ui_webview_op(page, WV_OP_CLOSE, 0.0, NULL, 0);
    blood_ui_close(host);
    return wrong == 0;
}
#endif

// ---- The icon in the Dock ----

static NSImage *g_given; // What AppKit was given last,
static int g_gives;      // and how often.

static NSData *dock_png(int w, int h, bool jpeg) {
    NSBitmapImageRep *rep = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL pixelsWide:w pixelsHigh:h bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES isPlanar:NO colorSpaceName:NSDeviceRGBColorSpace bytesPerRow:0 bitsPerPixel:0];
    for (int y = 0; y < h; y++) for (int x = 0; x < w; x++) {
        uint8_t *p = rep.bitmapData + (size_t)y * (size_t)rep.bytesPerRow + (size_t)x * 4u;
        // A margin of a tenth, as an app's icon has.
        bool in = x >= w / 10 && x < w - w / 10 && y >= h / 10 && y < h - h / 10;
        p[0] = in ? 200 : 0; p[1] = 0; p[2] = 0; p[3] = in ? 255 : 0;
    }
    return [rep representationUsingType:jpeg ? NSBitmapImageFileTypeJPEG : NSBitmapImageFileTypePNG properties:@{}];
}

static uint64_t give_dock(NSData *d) { return blood_ui_set_dock_icon(d.bytes, d.length); }

// Nothing reaches the Dock of whoever runs this: the setter is stood in for, as is whether the process has a place there.
static bool check_dock(void) {
    Method set = class_getInstanceMethod(NSApplication.class, @selector(setApplicationIconImage:));
    Method policy = class_getInstanceMethod(NSApplication.class, @selector(activationPolicy));
    Method front = class_getInstanceMethod(NSApplication.class, @selector(activateIgnoringOtherApps:));
    static int fronts;
    NSData *good = dock_png(1024, 1024, false);
    IMP was_front = method_setImplementation(front, imp_implementationWithBlock(^(id me, BOOL y) { (void)me; (void)y; fronts++; }));
    IMP was_set = method_setImplementation(set, imp_implementationWithBlock(^(id me, NSImage *i) { (void)me; g_given = i; g_gives++; }));
    static NSInteger place;
    place = NSApplicationActivationPolicyAccessory;
    IMP was_policy = method_setImplementation(policy, imp_implementationWithBlock(^NSInteger(id me) { (void)me; return place; }));
    // Without a place in the Dock it is only remembered.
    CHECK(give_dock(good) == 1u && g_gives == 0 && blood_ui_dock_icon(NULL, 0) == good.length, "kept: %d", g_gives);
    place = NSApplicationActivationPolicyRegular;
    // The next window brings it.
    uint64_t host = open_hidden(300, 200);
    CHECK(host != 0u && g_gives == 1 && g_given != nil, "with the window: %d", g_gives);
    CHECK(g_given.representations.count == 6u, "%lu sizes", (unsigned long)g_given.representations.count);
    for (NSBitmapImageRep *rep in g_given.representations) {
        NSInteger n = rep.pixelsWide;
        CHECK(rep.pixelsHigh == n, "square");
        CHECK([rep colorAtX:n / 40 y:n / 2].alphaComponent < 0.05 && [rep colorAtX:n / 2 y:n / 2].alphaComponent > 0.95, "margins at %ld", (long)n);
    }
    NSImage *shown = g_given;
    NSMutableData *cut = [good mutableCopy];
    cut.length = good.length / 2;
    for (NSData *bad in @[dock_png(64, 32, false), dock_png(64, 64, true), cut, [@"no picture" dataUsingEncoding:NSUTF8StringEncoding]]) {
        CHECK(give_dock(bad) == 0u && g_gives == 1 && blood_ui_dock_icon(NULL, 0) == good.length, "a bad picture of %lu bytes", (unsigned long)bad.length);
    }
    // Another window changes nothing about it.
    uint64_t second = open_hidden(300, 200);
    CHECK(g_given == shown, "a second window");
    CHECK(give_dock([NSData data]) == 1u && g_given == nil && blood_ui_dock_icon(NULL, 0) == 0u, "back");
    int gives = g_gives;
    CHECK(give_dock([NSData data]) == 1u && g_gives == gives, "back once more");
    CHECK(fronts == 0, "it came to the front");
    double began = now_s();
    CHECK(give_dock(good) == 1u, "again");
    double took = now_s() - began;
    (void)give_dock([NSData data]);
    blood_ui_close(second);
    blood_ui_close(host);
    method_setImplementation(set, was_set);
    method_setImplementation(policy, was_policy);
    method_setImplementation(front, was_front);
    printf("dock=ok took %.0f ms\n", took * 1000.0);
    return true;
}

// `--dock SECONDS PNG...`, by hand and only in a virtual machine: a window whose icon in the Dock, with a badge, is each of
// the pictures for so long; - is the bundle's own.
static bool dock_real(double secs, char **pngs, int n) {
    uint64_t host = blood_ui_open(300, 200, (const uint8_t *)"dock", 4, UI_WINDOW_STANDARD);
    CHECK(host != 0u, "open");
    (void)present_red(host);
    // The Dock takes a badge only from an app it has seen start.
    for (double end = now_s() + 2.0; now_s() < end;) { HostEvent evs[32]; (void)blood_ui_poll(host, 20, evs, 32); }
    NSApp.dockTile.badgeLabel = @"3";
    for (int i = 0; i < n; i++) {
        NSData *d = strcmp(pngs[i], "-") == 0 ? [NSData data] : [NSData dataWithContentsOfFile:@(pngs[i])];
        bool active = NSApp.isActive;
        uint64_t took = give_dock(d);
        printf("%s: %llu, badge %s, active %d %d\n", pngs[i], took, NSApp.dockTile.badgeLabel.UTF8String, active, NSApp.isActive);
        fflush(stdout);
        for (double end = now_s() + secs; now_s() < end;) { HostEvent evs[32]; (void)blood_ui_poll(host, 20, evs, 32); }
    }
    blood_ui_close(host);
    return true;
}

static int second_instance(const char *name) {
    NSMutableData *args = [NSMutableData data];
    put_u32(args, 2);
    put_text(args, "nova");
    put_text(args, "nova://thread/7");
    return blood_ui_first_instance((const uint8_t *)name, strlen(name), args.bytes, args.length) == 0u ? 0 : 1;
}

// nova_smoke --measure FONT_FILE SIZE KEY TEXT: a width by hand, in a registered face.
static int measure_file(char **argv) {
    uint64_t host = blood_ui_open(100, 100, (const uint8_t *)"m", 1, UI_WINDOW_STANDARD | UI_WINDOW_HEADLESS_DAEMON);
    if (!host || !blood_ui_font(host, 16, (const uint8_t *)argv[0], strlen(argv[0]), 0)) return 1;
    printf("%.3f\n", measure(host, argv[3], strtof(argv[1], NULL), 16u | ((uint32_t)strtoul(argv[2], NULL, 0) << 8)));
    blood_ui_close(host);
    return 0;
}

int main(int argc, char **argv) {
    @autoreleasepool {
        if (argc == 6 && strcmp(argv[1], "--measure") == 0) return measure_file(argv + 2);
        if (argc == 3 && strcmp(argv[1], "--second") == 0) return second_instance(argv[2]);
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        if (argc == 2 && strcmp(argv[1], "--secure-exit") == 0) return secure_exit();
        if (argc == 2 && strcmp(argv[1], "--roles") == 0) return check_own_text() && check_tree() && check_reveal() ? 0 : 1;
        if (argc == 2 && strcmp(argv[1], "--typed") == 0) return check_typed() && check_page_keys() ? 0 : 1;
        if (argc >= 2 && strcmp(argv[1], "--sheet") == 0) return sheet_real() ? 0 : 1;
        if (argc >= 2 && strcmp(argv[1], "--fullscreen") == 0) return fullscreen_real() ? 0 : 1;
        if (argc >= 2 && strcmp(argv[1], "--resize") == 0) return resize_real(argc > 2 ? atoi(argv[2]) : 0) ? 0 : 1;
#ifdef UI_NOVA_PAGES
        if (argc >= 2 && strcmp(argv[1], "--pages") == 0) return pages(argc > 2 ? atoi(argv[2]) : 40) ? 0 : 1;
#endif
        if (argc >= 2 && strcmp(argv[1], "--table") == 0) {
            [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
            return show_table(argc > 2 ? atoi(argv[2]) : 20) ? 0 : 1;
        }
        if (argc >= 2 && strcmp(argv[1], "--watch") == 0) {
            [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
            return watch(argc > 2 ? atoi(argv[2]) : 20) ? 0 : 1;
        }
        if (argc >= 2 && strcmp(argv[1], "--ends") == 0) {
            [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
            return ends(argc > 2 ? atoi(argv[2]) : 60) ? 0 : 1;
        }
        if (argc >= 4 && strcmp(argv[1], "--dock") == 0) {
            [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
            return dock_real(atof(argv[2]), argv + 3, argc - 3) ? 0 : 1;
        }
        if (argc >= 2 && strcmp(argv[1], "--cover") == 0) return cover_real(argc > 2 ? atof(argv[2]) : 2.0) ? 0 : 1;
        if (argc == 2 && strcmp(argv[1], "--secure-real") == 0) return secure_real();
        bool ok = check_pointer();
        ok = check_text_style() && ok;
        ok = check_cursors() && ok;
        ok = check_app(argv[0]) && ok;
        ok = check_dock() && ok;
        ok = check_secure() && ok;
        ok = check_own_text() && ok;
        ok = check_tree() && ok;
        ok = check_reveal() && ok;
        ok = check_typed() && ok;
        ok = check_page_keys() && ok;
        ok = check_cover() && ok;
        printf("done=%d\n", ok);
        return ok ? 0 : 1;
    }
}
