// Hosts without the macOS additions in pkg/UPSTREAM.md answer these calls with "unsupported".
#include <stdint.h>
#include <string.h>

uint64_t blood_ui_shader_set(uint64_t slot, const uint8_t *msl, uint64_t len, uint8_t *err, uint64_t cap) {
    static const char msg[] = "app shaders need the macOS host";
    uint64_t n = sizeof(msg) - 1u;
    (void)slot; (void)msl; (void)len;
    if (n > cap) n = cap;
    if (err && n) memcpy(err, msg, (size_t)n);
    return 1u + n;
}

uint64_t blood_ui_set_face_smoothing(uint64_t face, uint64_t on) { (void)face; (void)on; return 0; }
uint64_t blood_ui_set_render_options(uint64_t host, uint64_t bits) {
    (void)host; (void)bits;
    return 0;
}
