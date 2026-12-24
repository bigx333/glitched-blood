// IconSpec.fill (Glitched Nova addition, see pkg/UPSTREAM.md). Included by metal_mac.m before
// lookup_or_raster_icon.
//
// The symbol is drawn into a bitmap of exactly the box's pixels, its ink (not its image, which has
// margins) scaled so that it takes `fill` of the box, and centred between pixels where that's the middle.
// That is what MyGo's sfsymbols plugin does, step for step, so the same symbol gets the same pixels.
static inline void snap_edges(float r[4], float sc);

#define UI_ICON_FILL 0x8000u // In IconRun.size_milli: the rest is the share in ten thousandths.

static inline bool icon_is_filled(uint8_t kind, uint16_t size_milli) {
    return kind == UI_ICON_SYMBOL && (size_milli & UI_ICON_FILL) != 0u;
}

#if !TARGET_OS_IOS
static bool raster_symbol_filled(NSString *name, uint8_t weight, uint16_t size_milli, uint16_t pw, uint16_t ph, uint8_t *dst) {
    const double fill = (double)(size_milli & ~UI_ICON_FILL) / 10000.0;
    const NSFontWeight weights[] = { NSFontWeightRegular, NSFontWeightMedium, NSFontWeightSemibold, NSFontWeightBold };
    NSImage *img = [NSImage imageWithSystemSymbolName:name accessibilityDescription:nil];
    if (!img) return false;
    // The point size is the box's in pixels, so the image is never smaller than the box.
    NSImageSymbolConfiguration *cfg = [NSImageSymbolConfiguration configurationWithPointSize:MAX(pw, ph) weight:weights[MIN(weight & 7u, 3u)]];
    if (weight & UI_ICON_MULTICOLOR) {
        if (@available(macOS 12.0, *)) {
            cfg = [cfg configurationByApplyingConfiguration:[NSImageSymbolConfiguration configurationPreferringMulticolor]];
        }
    }
    img = [img imageWithSymbolConfiguration:cfg];
    CGImageRef cg = [img CGImageForProposedRect:NULL context:nil hints:nil];
    if (!cg) return false;
    const size_t w = CGImageGetWidth(cg), h = CGImageGetHeight(cg);
    if (w == 0 || h == 0 || w > 4096 || h > 4096) return false;

    CGColorSpaceRef cs = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    const CGBitmapInfo info = (CGBitmapInfo)(kCGBitmapByteOrder32Little | kCGImageAlphaPremultipliedFirst);
    uint8_t *src = calloc(h, w * 4u);
    CGContextRef ctx = src && cs ? CGBitmapContextCreate(src, w, h, 8, w * 4u, cs, info) : NULL;
    size_t x0 = w, y0 = h, x1 = 0, y1 = 0; // The ink, up to but not including (x1, y1).
    if (ctx) {
        CGContextDrawImage(ctx, CGRectMake(0, 0, w, h), cg);
        CGContextRelease(ctx);
        for (size_t y = 0; y < h; y++) {
            for (size_t x = 0; x < w; x++) {
                if (src[(y * w + x) * 4u + 3u] == 0u) continue;
                x0 = MIN(x0, x); x1 = MAX(x1, x + 1u);
                y0 = MIN(y0, y); y1 = MAX(y1, y + 1u);
            }
        }
    }
    free(src);
    ctx = x1 > x0 && cs ? CGBitmapContextCreate(dst, pw, ph, 8, (size_t)pw * 4u, cs, info) : NULL;
    if (cs) CGColorSpaceRelease(cs);
    if (!ctx) return false;
    const double gw = (double)(x1 - x0), gh = (double)(y1 - y0);
    const double sc = fmin(fill * pw / gw, fill * ph / gh);
    // CoreGraphics counts y from the bottom: what is under the ink are the rows from y1.
    CGContextDrawImage(ctx, CGRectMake((pw - gw * sc) / 2.0 - (double)x0 * sc, (ph - gh * sc) / 2.0 - (double)(h - y1) * sc,
                                       (double)w * sc, (double)h * sc), cg);
    CGContextRelease(ctx);
    return true;
}
#endif
