/* The C side of `ui.webview`: WKWebView on macOS (`mac/webview_mac.m`), nothing elsewhere
 * (`webview_stub.c`). Every call is made on the main thread; any other gets 0.
 *
 * Strings cross in packets: little-endian numbers, and each string as a u32 length and its UTF-8
 * bytes. `webview.blood` writes and reads the same order. */
#ifndef BLOOD_UI_WEBVIEW_ABI_H
#define BLOOD_UI_WEBVIEW_ABI_H

#include <stdint.h>

/* Flags of an options packet. */
enum {
    WV_TRANSPARENT = 1u << 0,
    WV_BACKGROUND = 1u << 1,
    WV_UNTRUSTED = 1u << 2,
    WV_MESSAGES = 1u << 3,
    WV_NO_THROTTLE = 1u << 4,
    WV_WHEEL_THROUGH = 1u << 5,
    WV_INSPECTABLE = 1u << 6,
    WV_SWIPE = 1u << 7,
    WV_PINCH = 1u << 8,
    WV_STORE_PRIVATE = 1u << 9,
};

/* Flags of a user script. */
enum { WV_SCRIPT_AT_END = 1u, WV_SCRIPT_ALL_FRAMES = 2u };

enum {
    WV_OP_LOAD_URL = 1, WV_OP_LOAD_HTML, WV_OP_RELOAD, WV_OP_RELOAD_FRESH, WV_OP_STOP, WV_OP_BACK,
    WV_OP_FORWARD, WV_OP_EVAL, WV_OP_SNAPSHOT, WV_OP_ZOOM, WV_OP_CLOSE, WV_OP_FOCUS, WV_OP_USER_AGENT,
    WV_OP_EDGES, /* The text is four numbers, for left, top, right and bottom. */
    WV_OP_CORNER, /* The text is sRGB red, green, blue and alpha, a size, and the marks' x and y. */
    WV_OP_END_DRAWER, /* For tests: ends WebKit's graphics process, as WebKit does when it is slow. */
};

/* Bits of `blood_ui_webview_state`. */
enum { WV_IS_OPEN = 1u, WV_IS_LOADING = 2u, WV_CAN_BACK = 4u, WV_CAN_FORWARD = 8u, WV_IS_PLACED = 16u, WV_HAS_FOCUS = 32u };

enum {
    WV_EV_LOADING = 1, WV_EV_NAVIGATED, WV_EV_URL, WV_EV_TITLE, WV_EV_LOADED, WV_EV_FAILED, WV_EV_WINDOW,
    WV_EV_GONE, WV_EV_MESSAGE, WV_EV_EVALUATED, WV_EV_SNAPSHOT, WV_EV_REQUEST, WV_EV_CANCELLED, WV_EV_DOWNLOADED,
    WV_EV_DIALOG, /* The code is a WV_ASKS. */
};

/* What a page asked for in a dialog. */
enum { WV_ASKS_ALERT = 0, WV_ASKS_CONFIRM, WV_ASKS_PROMPT, WV_ASKS_FILES };

/* u32 flags, f32 background[4] (sRGB), f64 zoom, then the strings url, html, user agent, store name,
 * schemes (one per line), downloads directory, u32 script count, and for each its u32 flags and source.
 * Returns the view's id, or 0. */
uint64_t blood_ui_webview_open(const uint8_t *packet, uint64_t len);

/* Does `op`. Returns 1, or the request's id for WV_OP_EVAL and WV_OP_SNAPSHOT; 0 when it can't. */
uint64_t blood_ui_webview_op(uint64_t view, uint32_t op, double arg, const uint8_t *text, uint64_t len);
uint64_t blood_ui_webview_state(uint64_t view);
/* The URL (0) or title (1): returns its length, having copied it when it fits. */
uint64_t blood_ui_webview_text(uint64_t view, uint32_t what, uint8_t *out, uint64_t cap);

/* Readable while events wait. */
int32_t blood_ui_webview_event_fd(void);
/* The next event's length, 0 with none. It is copied to `out` and taken off the queue when it fits:
 * u32 kind, u32 view, u64 request, i64 code, u32 string count, then the strings. */
uint64_t blood_ui_webview_next(uint8_t *out, uint64_t cap);

/* Answers a WV_EV_REQUEST: headers one `Name: value` per line. */
uint64_t blood_ui_webview_respond(uint64_t request, uint32_t status, const uint8_t *headers, uint64_t headers_len, const uint8_t *body, uint64_t body_len);

/* Runs the main run loop up to `ms`, returning as soon as an event waits: for programs with no window loop. */
void blood_ui_webview_pump(uint64_t ms);

#endif
