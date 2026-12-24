/* `ui.webview` where there is no engine for it yet: no view opens, so nothing else is reached. */
#include "webview_abi.h"

uint64_t blood_ui_webview_open(const uint8_t *packet, uint64_t len) { (void)packet; (void)len; return 0; }
uint64_t blood_ui_webview_op(uint64_t view, uint32_t op, double arg, const uint8_t *text, uint64_t len) {
    (void)view; (void)op; (void)arg; (void)text; (void)len;
    return 0;
}
uint64_t blood_ui_webview_state(uint64_t view) { (void)view; return 0; }
uint64_t blood_ui_webview_text(uint64_t view, uint32_t what, uint8_t *out, uint64_t cap) {
    (void)view; (void)what; (void)out; (void)cap;
    return 0;
}
int32_t blood_ui_webview_event_fd(void) { return -1; }
uint64_t blood_ui_webview_next(uint8_t *out, uint64_t cap) { (void)out; (void)cap; return 0; }
uint64_t blood_ui_webview_respond(uint64_t request, uint32_t status, const uint8_t *headers, uint64_t headers_len, const uint8_t *body, uint64_t body_len) {
    (void)request; (void)status; (void)headers; (void)headers_len; (void)body; (void)body_len;
    return 0;
}
void blood_ui_webview_pump(uint64_t ms) { (void)ms; }
