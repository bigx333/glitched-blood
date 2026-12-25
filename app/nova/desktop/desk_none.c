// Where there is no Mac to ask. The desktop app is for macOS, as the original is.

#include <stdint.h>

uint32_t nova_desk_look(void) { return 0; }
void nova_desk_copy(const uint8_t *p, uint64_t n) { (void)p; (void)n; }
uint32_t nova_desk_open(const uint8_t *p, uint64_t n, uint32_t is_path) { (void)p; (void)n; (void)is_path; return 0; }
void nova_desk_reveal(const uint8_t *p, uint64_t n) { (void)p; (void)n; }
double nova_desk_screen_height(void) { return 0; }
uint64_t nova_desk_screen_room(double x, double y) { (void)x; (void)y; return 0; }
uint64_t nova_desk_pick(const uint8_t *t, uint64_t tn, const uint8_t *b, uint64_t bn, uint32_t kind, uint8_t *out, uint64_t cap) {
    (void)t; (void)tn; (void)b; (void)bn; (void)kind; (void)out; (void)cap;
    return 0;
}
uint32_t nova_desk_ask(const uint8_t *t, uint64_t tn, const uint8_t *d, uint64_t dn, const uint8_t *b, uint64_t bn, const uint8_t *c, uint64_t cn) {
    (void)t; (void)tn; (void)d; (void)dn; (void)c; (void)cn;
    uint32_t last = 0;
    for (uint64_t i = 0; i < bn; i++) { if (b[i] == '\n') last++; }
    return last;
}
uint32_t nova_desk_notify(const uint8_t *t, uint64_t tn, const uint8_t *s, uint64_t sn, const uint8_t *b, uint64_t bn, const uint8_t *g, uint64_t gn) {
    (void)t; (void)tn; (void)s; (void)sn; (void)b; (void)bn; (void)g; (void)gn;
    return 0;
}
uint32_t nova_desk_notify_unless_seen(const uint8_t *t, uint64_t tn, const uint8_t *s, uint64_t sn, const uint8_t *b, uint64_t bn, const uint8_t *g, uint64_t gn) {
    return nova_desk_notify(t, tn, s, sn, b, bn, g, gn);
}
uint64_t nova_desk_pasted(uint32_t kind, uint8_t *out, uint64_t cap) { (void)kind; (void)out; (void)cap; return 0; }
uint32_t nova_desk_permission(uint32_t which) { (void)which; return 0; }
void nova_desk_open_permission(uint32_t which) { (void)which; }
void nova_desk_hear_quits(void) {}
uint32_t nova_desk_session_ends(void) { return 0; }
void nova_desk_show(void) {}
uint32_t nova_desk_macos_version(void) { return 0; }
#ifdef _WIN32
uint32_t nova_desk_private_dir(const uint8_t *p, uint64_t n) { (void)p; (void)n; return 0; }
#endif
