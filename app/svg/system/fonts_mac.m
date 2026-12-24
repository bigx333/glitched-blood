// Lays out lines of text with Core Text and rasterizes them with Core Graphics, as MyGo's
// internal/text/coretext_darwin.go and stroke.go do for the text of SVGs: the same fonts, fallbacks and
// synthetic italics, and glyphs without font smoothing at the exact place of their pen.

#import <AppKit/AppKit.h>
#import <CoreText/CoreText.h>
#include <math.h>
#include <os/lock.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

// A larger glyph draws nothing.
enum { MAX_GLYPH = 2048 };

// --- Fonts ---

// A CSS weight on Core Text's scale, from -1 to 1.
static double trait_weight(uint32_t w) {
    static const double steps[] = {-0.8, -0.6, -0.4, 0, 0.23, 0.3, 0.4, 0.56, 0.62};
    double f = ((double)(w < 100 ? 100 : w > 900 ? 900 : w) - 100) / 100;
    int i = (int)f;
    if (i > 7) i = 7;
    return steps[i] + (steps[i + 1] - steps[i]) * (f - i);
}

static CTFontRef system_font(double size, uint32_t weight, bool italic, bool mono) CF_RETURNS_RETAINED {
    NSFont *f = mono ? [NSFont monospacedSystemFontOfSize:size weight:trait_weight(weight)] : [NSFont systemFontOfSize:size weight:trait_weight(weight)];
    CTFontRef font = f ? (CTFontRef)CFBridgingRetain(f) : CTFontCreateUIFontForLanguage(kCTFontUIFontSystem, size, NULL);
    if (font && italic) {
        CTFontRef slanted = CTFontCreateCopyWithSymbolicTraits(font, 0, NULL, kCTFontItalicTrait, kCTFontItalicTrait);
        if (slanted) {
            CFRelease(font);
            font = slanted;
        }
    }
    return font;
}

// The face of a family the system has that best matches, NULL without the family.
static CTFontDescriptorRef named_descriptor(NSString *family, uint32_t weight, bool italic) CF_RETURNS_RETAINED {
    NSDictionary *attrs = @{
        (id)kCTFontFamilyNameAttribute : family,
        (id)kCTFontTraitsAttribute : @{(id)kCTFontWeightTrait : @(trait_weight(weight)), (id)kCTFontSymbolicTrait : @((int32_t)(italic ? kCTFontItalicTrait : 0))},
    };
    CTFontDescriptorRef d = CTFontDescriptorCreateWithAttributes((CFDictionaryRef)attrs);
    if (!d) return NULL;
    CTFontDescriptorRef found = CTFontDescriptorCreateMatchingFontDescriptor(d, (CFSetRef)[NSSet setWithObject:(id)kCTFontFamilyNameAttribute]);
    CFRelease(d);
    return found;
}

static CTFontRef named_font(NSString *family, double size, uint32_t weight, bool italic) CF_RETURNS_RETAINED {
    CTFontDescriptorRef d = named_descriptor(family, weight, italic);
    if (!d) return NULL;
    CTFontRef f = CTFontCreateWithFontDescriptor(d, size, NULL);
    CFRelease(d);
    return f;
}

typedef enum { NAMED, SYSTEM, SERIF, MONO } Generic;

static Generic generic_of(NSString *family) {
    NSString *f = family.lowercaseString;
    if ([@[ @"system-ui", @"ui-sans-serif", @"-apple-system", @"blinkmacsystemfont", @"sans-serif" ] containsObject:f]) return SYSTEM;
    if ([@[ @"serif", @"ui-serif" ] containsObject:f]) return SERIF;
    if ([@[ @"monospace", @"ui-monospace" ] containsObject:f]) return MONO;
    return NAMED;
}

static CTFontRef make_font(NSString *list, double size, uint32_t weight, bool italic) CF_RETURNS_RETAINED {
    NSMutableArray<NSString *> *families = [NSMutableArray array];
    for (NSString *part in [list componentsSeparatedByString:@","]) {
        NSString *f = [part stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
        f = [f stringByTrimmingCharactersInSet:[NSCharacterSet characterSetWithCharactersInString:@"\"'"]];
        if (f.length) [families addObject:f];
    }
    CTFontRef font = NULL;
    NSUInteger i = 0;
    for (; i < families.count && !font; i++) {
        switch (generic_of(families[i])) {
        case SYSTEM: font = system_font(size, weight, italic, false); break;
        case MONO: font = system_font(size, weight, italic, true); break;
        case SERIF:
            for (NSString *name in @[ @"Times New Roman", @"Times", @"Georgia" ])
                if (!font) font = named_font(name, size, weight, italic);
            break;
        case NAMED: font = named_font(families[i], size, weight, italic); break;
        }
    }
    if (!font) return system_font(size, weight, italic, false);
    // The families after it come before the system's for what it lacks.
    NSMutableArray *rest = [NSMutableArray array];
    for (; i < families.count; i++) {
        if (generic_of(families[i]) != NAMED) continue;
        CTFontDescriptorRef d = named_descriptor(families[i], weight, italic);
        if (d) [rest addObject:CFBridgingRelease(d)];
    }
    if (rest.count) {
        CTFontDescriptorRef d = CTFontDescriptorCreateWithAttributes((CFDictionaryRef) @{(id)kCTFontCascadeListAttribute : rest});
        CTFontRef with = CTFontCreateCopyWithAttributes(font, 0, NULL, d);
        CFRelease(d);
        if (with) {
            CFRelease(font);
            font = with;
        }
    }
    return font;
}

// The fonts used last: a document asks for the same few for every line.
enum { KEPT = 64 };
static os_unfair_lock kept_lock = OS_UNFAIR_LOCK_INIT;
static struct { CFStringRef key; CTFontRef font; uint64_t used; } kept[KEPT];
static uint64_t kept_clock;

static CTFontRef font_of(NSString *list, double size, uint32_t weight, bool italic) CF_RETURNS_RETAINED {
    NSString *key = [NSString stringWithFormat:@"%a %u %d %@", size, weight, italic, list];
    CTFontRef font = NULL;
    os_unfair_lock_lock(&kept_lock);
    for (int i = 0; i < KEPT && !font; i++) {
        if (!kept[i].key || !CFEqual(kept[i].key, (__bridge CFStringRef)key)) continue;
        kept[i].used = ++kept_clock;
        font = (CTFontRef)CFRetain(kept[i].font);
    }
    os_unfair_lock_unlock(&kept_lock);
    if (font) return font;
    font = make_font(list, size, weight, italic);
    if (!font) return NULL;
    CFStringRef old_key = NULL;
    CTFontRef old_font = NULL;
    os_unfair_lock_lock(&kept_lock);
    int slot = 0;
    for (int i = 1; i < KEPT; i++)
        if (kept[i].used < kept[slot].used) slot = i;
    old_key = kept[slot].key;
    old_font = kept[slot].font;
    kept[slot].key = CFBridgingRetain(key);
    kept[slot].font = (CTFontRef)CFRetain(font);
    kept[slot].used = ++kept_clock;
    os_unfair_lock_unlock(&kept_lock);
    if (old_key) CFRelease(old_key);
    if (old_font) CFRelease(old_font);
    return font;
}

// The font a run of italic text draws in: slanted by 14 degrees, as WebKit does, when it has no italic
// face. Glyphs in color stay upright.
static CTFontRef run_font(CTFontRef font, bool italic) CF_RETURNS_RETAINED {
    if (italic && !(CTFontGetSymbolicTraits(font) & (kCTFontTraitItalic | kCTFontTraitColorGlyphs))) {
        CGAffineTransform m = CTFontGetMatrix(font);
        if (m.c == 0) {
            m.c = tan(14 * M_PI / 180);
            CTFontRef with = CTFontCreateCopyWithAttributes(font, 0, &m, NULL);
            if (with) return with;
        }
    }
    return (CTFontRef)CFRetain(font);
}

// --- Lines ---

typedef struct { CTFontRef font; CGGlyph id; float x, y, advance; bool rtl; } Glyph;
typedef struct { Glyph *glyphs; size_t n; float ascent, descent; } Line;

static void free_line(Line *l) {
    for (size_t i = 0; i < l->n; i++) CFRelease(l->glyphs[i].font);
    free(l->glyphs);
}

// The direction of the first letter that has one.
static bool is_rtl(NSString *s) {
    NSCharacterSet *letters = NSCharacterSet.letterCharacterSet;
    for (NSUInteger i = 0; i < s.length; i++) {
        unichar c = [s characterAtIndex:i];
        if ((c >= 0x590 && c < 0x900) || (c >= 0xfb1d && c < 0xfe00) || (c >= 0xfe70 && c < 0xfeff)) {
            if ([letters characterIsMember:c]) return true;
        } else if ([letters characterIsMember:c]) return false;
    }
    return false;
}

// Gives the room Core Text leaves ahead of a letter to the advance of the one before it.
static void pen_advances(Glyph *g, size_t n) {
    float pen = 0;
    for (size_t i = 0; i < n; i++) {
        float adv = g[i].advance, gap = g[i].x - pen;
        if (i > 0 && !g[i - 1].rtl && !g[i].rtl) {
            if (gap > 1e-3f) {
                g[i - 1].advance += gap;
                pen += gap;
            }
        } else {
            if (g[i].rtl && (gap > 1e-3f || gap < -1e-3f)) g[i > 0 ? i - 1 : i].advance += gap;
            pen = g[i].x;
        }
        pen += adv;
    }
}

static bool lay_out(const uint8_t *text, size_t n, const uint8_t *family, size_t fn, double size, uint32_t weight, bool italic, double spacing, Line *out) {
    *out = (Line){0};
    NSString *s = [[NSString alloc] initWithBytes:text length:n encoding:NSUTF8StringEncoding];
    NSString *list = [[NSString alloc] initWithBytes:family length:fn encoding:NSUTF8StringEncoding];
    // MyGo's sizes are of 32 bits.
    size = (float)size;
    if (!s.length || !(size > 0) || !isfinite(size)) return false;
    CTFontRef font = font_of(list ?: @"", size, weight, italic);
    if (!font) return false;
    CTWritingDirection direction = is_rtl(s) ? kCTWritingDirectionRightToLeft : kCTWritingDirectionLeftToRight;
    CTParagraphStyleSetting setting = {kCTParagraphStyleSpecifierBaseWritingDirection, sizeof direction, &direction};
    id paragraph = CFBridgingRelease(CTParagraphStyleCreate(&setting, 1));
    NSMutableDictionary *attrs = [@{(id)kCTFontAttributeName : (__bridge id)font, (id)kCTParagraphStyleAttributeName : paragraph} mutableCopy];
    if ((float)spacing != 0 && isfinite(spacing)) attrs[(id)kCTTrackingAttributeName] = @((double)(float)spacing);
    CFRelease(font);
    NSAttributedString *styled = [[NSAttributedString alloc] initWithString:s attributes:attrs];
    CTLineRef line = CTLineCreateWithAttributedString((CFAttributedStringRef)styled);
    if (!line) return false;
    out->glyphs = calloc((size_t)CTLineGetGlyphCount(line) + 1, sizeof(Glyph));
    NSArray *runs = (__bridge NSArray *)CTLineGetGlyphRuns(line);
    for (id item in runs) {
        CTRunRef run = (__bridge CTRunRef)item;
        CFIndex count = CTRunGetGlyphCount(run);
        if (!out->glyphs || count <= 0) continue;
        CTFontRef own = run_font((CTFontRef)CFDictionaryGetValue(CTRunGetAttributes(run), kCTFontAttributeName), italic);
        out->ascent = fmaxf(out->ascent, (float)CTFontGetAscent(own));
        out->descent = fmaxf(out->descent, (float)CTFontGetDescent(own));
        bool rtl = CTRunGetStatus(run) & kCTRunStatusRightToLeft;
        CGGlyph *ids = malloc((size_t)count * sizeof *ids);
        CGPoint *at = malloc((size_t)count * sizeof *at);
        CGSize *advances = malloc((size_t)count * sizeof *advances);
        if (ids && at && advances) {
            CTRunGetGlyphs(run, CFRangeMake(0, 0), ids);
            CTRunGetPositions(run, CFRangeMake(0, 0), at);
            CTRunGetAdvances(run, CFRangeMake(0, 0), advances);
            for (CFIndex i = 0; i < count; i++)
                out->glyphs[out->n++] = (Glyph){(CTFontRef)CFRetain(own), ids[i], (float)at[i].x, -(float)at[i].y, (float)advances[i].width, rtl};
        }
        free(ids);
        free(at);
        free(advances);
        CFRelease(own);
    }
    CFRelease(line);
    if (out->n) pen_advances(out->glyphs, out->n);
    return out->n > 0;
}

// --- Bitmaps ---

typedef struct { long left, top, w, h; uint8_t *pix; } Bitmap;

static Bitmap draw_glyph(const Glyph *g, double x) {
    Bitmap b = {0};
    CGRect r;
    CTFontGetBoundingRectsForGlyphs(g->font, kCTFontOrientationDefault, &g->id, &r, 1);
    if (!(r.size.width > 0 && r.size.height > 0)) return b;
    // Core Graphics' y goes up.
    double l = floor(r.origin.x + x) - 1, rt = ceil(r.origin.x + r.size.width + x) + 1;
    double t = floor(-(r.origin.y + r.size.height)) - 1, bt = ceil(-r.origin.y) + 1;
    if (!(rt - l <= MAX_GLYPH && bt - t <= MAX_GLYPH)) return b;
    long w = (long)(rt - l), h = (long)(bt - t);
    bool color = CTFontGetSymbolicTraits(g->font) & kCTFontTraitColorGlyphs;
    size_t bytes = color ? 4 : 1;
    uint8_t *pix = calloc((size_t)(w * h), bytes);
    if (!pix) return b;
    CGColorSpaceRef space = color ? CGColorSpaceCreateWithName(kCGColorSpaceSRGB) : NULL;
    CGContextRef c = CGBitmapContextCreate(pix, (size_t)w, (size_t)h, 8, (size_t)w * bytes, space,
                                           color ? (CGBitmapInfo)kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big : (CGBitmapInfo)kCGImageAlphaOnly);
    if (space) CGColorSpaceRelease(space);
    if (!c) {
        free(pix);
        return b;
    }
    CGContextSetShouldAntialias(c, true);
    CGContextSetShouldSmoothFonts(c, false);
    CGContextSetAllowsFontSubpixelPositioning(c, true);
    CGContextSetShouldSubpixelPositionFonts(c, true);
    CGContextSetAllowsFontSubpixelQuantization(c, false);
    CGContextSetShouldSubpixelQuantizeFonts(c, false);
    CGContextSetRGBFillColor(c, 0, 0, 0, 1);
    CGPoint pos = {x - l, bt};
    CTFontDrawGlyphs(g->font, &g->id, &pos, 1, c);
    CGContextRelease(c);
    if (color)
        for (long i = 0; i < w * h; i++) pix[i] = pix[4 * i + 3];
    return (Bitmap){(long)l, (long)t, w, h, pix};
}

typedef struct { int dx, dy; float d; } Reach;

static int nearer(const void *a, const void *b) {
    float x = ((const Reach *)a)->d, y = ((const Reach *)b)->d;
    return x < y ? -1 : x > y;
}

static float value(const Bitmap *b, long x, long y) { return x < 0 || y < 0 || x >= b->w || y >= b->h ? 0 : b->pix[y * b->w + x] / 255.0f; }

// The coverage of a stroke reaching `r` pixels to each side of the glyph's edge, round at corners: what
// the glyph dilated by r covers and eroded by r does not.
static Bitmap stroke_glyph(Bitmap b, float r) {
    long pad = (long)ceilf(r) + 1;
    Bitmap out = {b.left - pad, b.top - pad, b.w + 2 * pad, b.h + 2 * pad, NULL};
    Reach *reach = malloc((size_t)((2 * pad + 1) * (2 * pad + 1)) * sizeof *reach);
    out.pix = calloc((size_t)(out.w * out.h), 1);
    if (!reach || !out.pix) {
        free(reach);
        free(out.pix);
        return (Bitmap){0};
    }
    size_t n = 0;
    for (int dy = (int)-pad; dy <= pad; dy++)
        for (int dx = (int)-pad; dx <= pad; dx++) {
            float d = (float)sqrt((double)(dx * dx + dy * dy));
            if (d < r + 1) reach[n++] = (Reach){dx, dy, d};
        }
    // Nearest first: that's where coverage saturates soonest.
    qsort(reach, n, sizeof *reach, nearer);
    for (long y = 0; y < out.h; y++)
        for (long x = 0; x < out.w; x++) {
            float in = 0, over = 0;
            for (size_t k = 0; k < n && (over < 1 || in < 1); k++) {
                float c = value(&b, x - pad + reach[k].dx, y - pad + reach[k].dy);
                if (c > 0) over = fmaxf(over, fminf(r + c - reach[k].d, 1));
                if (c < 1) in = fmaxf(in, fminf(r + 1 - c - reach[k].d, 1));
            }
            float v = over + in - 1;
            if (v > 0) out.pix[y * out.w + x] = (uint8_t)(v * 255 + 0.5f);
        }
    free(reach);
    return out;
}

uint32_t nova_svg_measure(const uint8_t *text, size_t n, const uint8_t *family, size_t fn, double size, uint32_t weight, uint32_t italic, double spacing,
                          double *advance, double *ascent, double *descent) {
    @autoreleasepool {
        *advance = *ascent = *descent = 0;
        Line l;
        bool ok = lay_out(text, n, family, fn, size, weight, italic != 0, spacing, &l);
        for (size_t i = 0; i < l.n; i++) *advance += l.glyphs[i].advance;
        *ascent = l.ascent;
        *descent = l.descent;
        free_line(&l);
        return ok;
    }
}

uint64_t nova_svg_rasterize(const uint8_t *text, size_t n, const uint8_t *family, size_t fn, double size, uint32_t weight, uint32_t italic, double spacing,
                            double x, double stroke, int64_t *left, int64_t *top, uint64_t *w, uint64_t *h) {
    @autoreleasepool {
        *left = *top = 0;
        *w = *h = 0;
        Line l;
        uint8_t *all = NULL;
        Bitmap *drawn = NULL;
        if (lay_out(text, n, family, fn, size, weight, italic != 0, spacing, &l) && (drawn = calloc(l.n, sizeof *drawn))) {
            long x0 = 0, y0 = 0, x1 = 0, y1 = 0;
            // A glyph placed behind the start moves the line to the right.
            float from = 0;
            for (size_t i = 0; i < l.n; i++) from = fminf(from, l.glyphs[i].x);
            for (size_t i = 0; i < l.n; i++) {
                double pen = x + (double)(l.glyphs[i].x - from), whole = floor(pen);
                Bitmap b = draw_glyph(&l.glyphs[i], (double)(float)(pen - whole));
                if (b.pix && stroke > 0) {
                    Bitmap s = stroke_glyph(b, fminf((float)stroke, 128) / 2);
                    free(b.pix);
                    b = s;
                }
                if (!b.pix) continue;
                b.left += (long)whole;
                b.top += (long)round((double)l.glyphs[i].y);
                bool first = x1 <= x0;
                x0 = first || b.left < x0 ? b.left : x0;
                y0 = first || b.top < y0 ? b.top : y0;
                x1 = first || b.left + b.w > x1 ? b.left + b.w : x1;
                y1 = first || b.top + b.h > y1 ? b.top + b.h : y1;
                drawn[i] = b;
            }
            // The caller leaves out lines far larger than this.
            if (x1 > x0 && (uint64_t)(x1 - x0) * (uint64_t)(y1 - y0) <= 1u << 28 && (all = calloc((size_t)((x1 - x0) * (y1 - y0)), 1))) {
                for (size_t i = 0; i < l.n; i++) {
                    Bitmap b = drawn[i];
                    if (!b.pix) continue;
                    for (long r = 0; r < b.h; r++) {
                        uint8_t *to = all + (b.top - y0 + r) * (x1 - x0) + b.left - x0;
                        for (long k = 0; k < b.w; k++) {
                            int v = to[k] + b.pix[r * b.w + k];
                            to[k] = (uint8_t)(v > 255 ? 255 : v);
                        }
                    }
                }
                *left = x0;
                *top = y0;
                *w = (uint64_t)(x1 - x0);
                *h = (uint64_t)(y1 - y0);
            }
            for (size_t i = 0; i < l.n; i++) free(drawn[i].pix);
        }
        free(drawn);
        free_line(&l);
        return (uint64_t)(uintptr_t)all;
    }
}

void nova_svg_take(uint64_t bitmap, uint8_t *out, size_t n) {
    memcpy(out, (void *)(uintptr_t)bitmap, n);
    free((void *)(uintptr_t)bitmap);
}
