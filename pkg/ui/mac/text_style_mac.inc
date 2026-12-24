// Letter spacing, tabular digits and line height on macOS (Glitched Nova addition, see
// pkg/UPSTREAM.md). Included by metal_mac.m before the first text function.
//
// The wire is upstream's (ui.Font in slab/slab.blood). A text key is the face slot in the low byte
// and Font.feature_bits above it: tracking magnitude in 1/4096 em (9 bits, in steps of 3 past 256),
// tabular digits (1 bit) and the sign (1 bit). A TextRun carries the same bits, then the line pitch
// in sixteenths of a point (12 bits) and "keep the outer leading" (1 bit), in clip lane 1 above the
// draw band.
#define UI_TEXT_KEY_MASK     0x7FFFFu
#define UI_TEXT_KEY_FEATURES 0x7FF00u
#define UI_TEXT_KEY_TNUM     (512u << 8)
#define UI_TEXT_KEY_NEGATIVE (1024u << 8)
#define UI_RUN_UNTRIMMED     0x80000000u

// Text wider than its box by more than this ends in an ellipsis. It covers the rounding of a hugged
// width; upstream allows a whole point.
#define UI_TRUNCATE_SLACK    0.05

static inline uint32_t run_style_bits(const TextRun *tr) {
    if ((tr->align & (UI_RUN_BANDED | UI_RUN_CLIP_INDEX)) != (UI_RUN_BANDED | UI_RUN_CLIP_INDEX)) return 0u;
    uint32_t lane = 0u;
    memcpy(&lane, (const uint8_t *)&tr->clip + sizeof(float), sizeof(lane));
    return lane & ~0xFFu;
}

static inline uint32_t run_text_key(const TextRun *tr) {
    return (uint32_t)tr->face | (run_style_bits(tr) & UI_TEXT_KEY_FEATURES);
}

static inline float run_pitch_pt(const TextRun *tr) {
    return (float)((run_style_bits(tr) >> 19) & 0xFFFu) / 16.0f;
}

// Points added after every glyph. The key rounds to a fraction of an em, so give back the hundredth
// of a point the app most likely wrote.
static inline double text_key_tracking(uint32_t key, uint16_t size_milli) {
    uint32_t mag = (key >> 8) & 511u;
    if (mag == 0u) return 0.0;
    double units = mag > 256u ? 256.0 + (double)(mag - 256u) * 3.0 : (double)mag;
    double pt = units / 4096.0 * ((double)size_milli / 16.0);
    double nice = round(pt * 100.0) / 100.0;
    if (nice > 0.0) pt = nice;
    return (key & UI_TEXT_KEY_NEGATIVE) != 0u ? -pt : pt;
}

// The features of a face and a text key together, or NULL: setting them twice would keep only the last.
// `tnum` is asked for by its OpenType tag, which app fonts know as well as the system's; many of them
// ignore Core Text's older number spacing, and ignore the tag too when that is set beside it.
static CFArrayRef copy_key_features(CFArrayRef own, uint32_t key) {
    bool tnum = (key & UI_TEXT_KEY_TNUM) != 0u;
    if (!tnum) return own ? CFRetain(own) : NULL;
    CFMutableArrayRef all = own ? CFArrayCreateMutableCopy(NULL, 0, own) : CFArrayCreateMutable(NULL, 0, &kCFTypeArrayCallBacks);
    int on = 1;
    CFNumberRef one = CFNumberCreate(NULL, kCFNumberIntType, &on);
    const void *keys[2] = { kCTFontOpenTypeFeatureTag, kCTFontOpenTypeFeatureValue };
    const void *vals[2] = { CFSTR("tnum"), one };
    CFDictionaryRef feat = one ? CFDictionaryCreate(NULL, keys, vals, 2, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks) : NULL;
    if (all && feat) CFArrayAppendValue(all, feat);
    if (feat) CFRelease(feat);
    if (one) CFRelease(one);
    return all;
}

// Attributes for text in `font`: an owned dictionary, with tracking when the key asks for it.
static CFDictionaryRef copy_text_attrs(CTFontRef font, uint32_t key, uint16_t size_milli, CTParagraphStyleRef para) {
    const void *keys[3];
    const void *vals[3];
    CFIndex n = 0;
    keys[n] = kCTFontAttributeName;
    vals[n++] = font;
    double track = text_key_tracking(key, size_milli);
    CFNumberRef num = track != 0.0 ? CFNumberCreate(NULL, kCFNumberDoubleType, &track) : NULL;
    if (num) { keys[n] = kCTTrackingAttributeName; vals[n++] = num; }
    if (para) { keys[n] = kCTParagraphStyleAttributeName; vals[n++] = para; }
    CFDictionaryRef attrs = CFDictionaryCreate(NULL, keys, vals, n, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    if (num) CFRelease(num);
    return attrs;
}

// Upstream's ui.line_inset: extra leading splits by the ascent ratio, a tighter line reverses it.
static inline float text_line_inset(float pitch, float natural, float base) {
    if (!(natural > 0.0f)) return 0.0f;
    float ratio = base / natural;
    float extra = pitch - natural;
    return extra * (extra >= 0.0f ? ratio : 1.0f - ratio);
}

// The whole pixel a baseline rests on. AppKit's text, which UI_RENDER_FONT_SMOOTHING asks for, goes to
// the one at or below it. Every glyph on macOS comes through here: runs, wrapped lines, fields and the
// text shaders fill. Icons have no baseline and round their box instead.
static inline float snap_baseline(float y_px, bool appkit) {
    return appkit ? ceilf(y_px - 1e-3f) : roundf(y_px);
}

// Where in a pixel a glyph's raster starts: position `phase & 7` of n, where bits 4..6 hold n ^ 4, so
// upstream's four positions are the plain numbers 0 to 3.
#define UI_PHASE_BITS(phase) ((uint64_t)((phase) & 3u) | ((uint64_t)((phase) & 0x74u) << 51))

static inline float glyph_phase_offset(uint8_t phase) {
    return (float)(phase & 7u) / (float)(((phase >> 4) & 7u) ^ 4u);
}

// The phase for a pen `frac` of a pixel in. Core Graphics gives AppKit's text fewer positions the larger
// it is: five at most, one from 34 pixels an em. `em_px` is 0 for text drawn upstream's way.
static inline uint8_t glyph_phase(float frac, double em_px) {
    int n = em_px > 0.0 ? (int)fmin(5.0, fmax(1.0, ceil(100.0 / (3.0 * em_px) - 1e-9))) : 4;
    int q = (int)((double)frac * n);
    return (uint8_t)((q < n ? q : n - 1) | ((n ^ 4) << 4));
}

// Core Graphics' font smoothing emboldens glyphs more the lighter their color is, in four steps of its
// relative luminance, so smoothed glyphs are cached for each.
static inline uint8_t text_shade(uint8_t r, uint8_t g, uint8_t b) {
    float y = 0.2126f * srgb_to_lin(r) + 0.7152f * srgb_to_lin(g) + 0.0722f * srgb_to_lin(b);
    return (uint8_t)fminf(y * 4.0f + 0.5f, 3.0f);
}

// The shade of a face whose smoothing is off (`blood_ui_set_face_smoothing`).
#define UI_SHADE_FLAT 4u

static _Atomic uint64_t g_flat_faces[4];

static inline bool face_is_flat(uint32_t face) {
    face &= 0xFFu;
    return ((atomic_load_explicit(&g_flat_faces[face >> 6], memory_order_relaxed) >> (face & 63u)) & 1u) != 0u;
}

// Turns smoothing on or off for one face slot in every window, from its next frame.
uint64_t blood_ui_set_face_smoothing(uint64_t face, uint64_t on) {
    if (face > 255u) return 0u;
    uint64_t bit = 1uLL << (face & 63u);
    if (on) atomic_fetch_and(&g_flat_faces[face >> 6], ~bit);
    else atomic_fetch_or(&g_flat_faces[face >> 6], bit);
    return 1u;
}

// Fills with the gray a shade stands for. The context keeps alpha alone; the gray only sets how much
// smoothing emboldens.
static void smooth_glyph_fill(CGContextRef ctx, uint8_t shade) {
    double y = (double)shade / 4.0;
    double gray = y <= 0.0031308 ? y * 12.92 : 1.055 * pow(y, 1.0 / 2.4) - 0.055;
    CGContextSetAllowsFontSubpixelQuantization(ctx, false);
    CGContextSetShouldSubpixelQuantizeFonts(ctx, false);
    CGContextSetRGBFillColor(ctx, gray, gray, gray, 1.0);
}
