// Hosts without the macOS additions in pkg/UPSTREAM.md answer these calls with "unsupported".
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

uint64_t blood_ui_shader_set(uint64_t slot, const uint8_t *msl, uint64_t len, uint8_t *err, uint64_t cap) {
    static const char msg[] = "app shaders need the macOS host";
    uint64_t n = sizeof(msg) - 1u;
    (void)slot; (void)msl; (void)len;
    if (n > cap) n = cap;
    if (err && n) memcpy(err, msg, (size_t)n);
    return 1u + n;
}

uint64_t blood_ui_hold_picture(uint64_t host) { (void)host; return 0; }
uint64_t blood_ui_drop_held(uint64_t host) { (void)host; return 0; }
uint64_t blood_ui_has_held(uint64_t host) { (void)host; return 0; }

uint64_t blood_ui_set_face_smoothing(uint64_t face, uint64_t on) { (void)face; (void)on; return 0; }
uint64_t blood_ui_set_render_options(uint64_t host, uint64_t bits) {
    (void)host; (void)bits;
    return 0;
}

uint64_t blood_ui_set_window_chrome(uint64_t host, const float *v, uint64_t n) { (void)host; (void)v; (void)n; return 0; }
uint64_t blood_ui_set_app_menu(const uint8_t *packet, uint64_t len) { (void)packet; (void)len; return 0; }
uint64_t blood_ui_set_tray(const uint8_t *packet, uint64_t len) { (void)packet; (void)len; return 0; }
// With nothing to tell the other process, every one is the first.
uint64_t blood_ui_first_instance(const uint8_t *name, uint64_t name_len, const uint8_t *args, uint64_t args_len) {
    (void)name; (void)name_len; (void)args; (void)args_len;
    return 1;
}
uint64_t blood_ui_activate_app(void) { return 0; }
// There is no Dock, but tests ask what was set.
static uint8_t *dock_png;
static uint64_t dock_len;
uint64_t blood_ui_set_dock_icon(const uint8_t *png, uint64_t len) {
    uint8_t *own = NULL;
    if (len > 0u) {
        if (!png || !(own = malloc((size_t)len))) return 0;
        memcpy(own, png, (size_t)len);
    }
    free(dock_png);
    dock_png = own;
    dock_len = len;
    return 1;
}
uint64_t blood_ui_dock_icon(uint8_t *out, uint64_t cap) {
    if (dock_len > 0u && dock_len <= cap && out) memcpy(out, dock_png, (size_t)dock_len);
    return dock_len;
}
uint64_t blood_ui_always_show_bars(void) { return 0; }
int32_t blood_ui_app_event_fd(void) { return -1; }
uint64_t blood_ui_app_event_next(uint8_t *out, uint64_t cap) { (void)out; (void)cap; return 0; }
