// No system text here yet: SVGs show without theirs.
#include <stddef.h>
#include <stdint.h>

uint32_t nova_svg_measure(const uint8_t *text, size_t n, const uint8_t *family, size_t fn, double size, uint32_t weight, uint32_t italic, double spacing,
                          double *advance, double *ascent, double *descent) {
    (void)text; (void)n; (void)family; (void)fn; (void)size; (void)weight; (void)italic; (void)spacing;
    *advance = *ascent = *descent = 0;
    return 0;
}

uint64_t nova_svg_rasterize(const uint8_t *text, size_t n, const uint8_t *family, size_t fn, double size, uint32_t weight, uint32_t italic, double spacing,
                            double x, double stroke, int64_t *left, int64_t *top, uint64_t *w, uint64_t *h) {
    (void)text; (void)n; (void)family; (void)fn; (void)size; (void)weight; (void)italic; (void)spacing; (void)x; (void)stroke;
    *left = *top = 0;
    *w = *h = 0;
    return 0;
}

void nova_svg_take(uint64_t bitmap, uint8_t *out, size_t n) { (void)bitmap; (void)out; (void)n; }
