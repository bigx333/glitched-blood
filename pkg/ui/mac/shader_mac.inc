// App-supplied fragment shaders (Glitched Nova addition, see pkg/UPSTREAM.md and ui/shader.blood).
// Included by metal_mac.m just before draw_images.
//
// A shader draw travels as an ImageInst whose image has UI_IMAGE_SHADER set, so layout, clips,
// fades and draw order are an image's. uv holds the byte offset and length of its payload in the
// frame's text bytes, and its time; ui.engine.shader_payload writes the payload:
//
//   8 words: magic, pass count, text offset, text length, text size (1/16 pt), text key, align, whether it follows the clock
//   12 words a pass: program, w, h, uniform bytes, instances, stride, 4 images, whether the shader makes them, 0
//   each pass's uniforms, then its instances (x, y, w, h and `stride` floats each); then the text
//
// The last pass draws in the window, the others into textures of w by h pixels that later passes
// read. An image is kind << 28 | id: 1 an uploaded image, 2 an external slot, 3 an earlier pass.
#define UI_IMAGE_SHADER       0x40000000u
#define UI_SHADER_MAGIC       0x31444853u
#define UI_MAX_SHADERS        64u
#define UI_MAX_SHADER_DRAWS   128u
#define UI_MAX_SHADER_PASSES  256u
#define UI_SHADER_ALIGN       32u
#define UI_SHADER_HEAD        32u
#define UI_SHADER_PASS_HEAD   48u
#define UI_SHADER_TEXTS       64u

static const char ui_shader_prelude[] = {
#embed "shader_prelude.metal.inc" suffix(,)
    0
};
static const char ui_shader_entry[] = {
#embed "shader_entry.metal.inc" suffix(,)
    0
};

typedef struct {
    blood_f32x4 rect, clip, clip_radii, mask;
    blood_f32x2 viewport;
    float scale, time, alpha;
    uint32_t flags, stride, instances, images, pad[3];
} UiShaderUniforms;
_Static_assert(sizeof(UiShaderUniforms) == 112, "matches BloodShaderDraw");

typedef struct {
    uint32_t program, w, h, uniform_off, data_off, instances, stride;
    uint32_t image[4];
    bool made; // The vertex stage places the instances; they have no data.
} UiShaderPass;

typedef struct {
    uint32_t first, passes;
    int32_t text;       // Index in the slot's text masks, or -1.
    float text_box[4];  // Points in the window.
    float mask[4];      // Pixels in the target.
    float time;
    bool live; // `time` is the window's clock (again_mac.inc).
} UiShaderRec;

@interface UiShaderText : NSObject {
@public
    id<MTLTexture> tex;
    float width, height;
    uint64_t used;
}
@end
@implementation UiShaderText
@end

@interface UiShaderLane : NSObject {
@public
    id<MTLBuffer> buf[RING_COUNT];
    UiShaderRec recs[RING_COUNT][UI_MAX_SHADER_DRAWS];
    UiShaderPass passes[RING_COUNT][UI_MAX_SHADER_PASSES];
    uint32_t rec_n[RING_COUNT];
    uint32_t pass_n[RING_COUNT];
    NSMutableArray<UiShaderText *> *masks[RING_COUNT];
    NSMutableDictionary<NSData *, UiShaderText *> *texts;
    NSMutableDictionary<NSNumber *, id<MTLTexture>> *targets;
    id<MTLTexture> blank;
    uint64_t frame;
}
@end
@implementation UiShaderLane
@end

// Programs are the process's, not a window's: every window draws with the one default device.
static os_unfair_lock g_shader_mu = OS_UNFAIR_LOCK_INIT;
// For a linear target, for one that holds sRGB values, and for passes.
enum { SHADER_LINEAR, SHADER_ENCODED, SHADER_PASS, SHADER_KINDS };
static id<MTLRenderPipelineState> g_shader_pso[UI_MAX_SHADERS][SHADER_KINDS];

static id<MTLDevice> ui_default_device(void);

static bool shader_build(id<MTLDevice> dev, const char *msl, size_t len, id<MTLRenderPipelineState> __strong out[SHADER_KINDS],
                         char *err, size_t cap) {
    // Reading the pixel below lets a shader blend in sRGB, as the original does. Other GPUs blend
    // linearly in fixed function.
    bool fetch = [dev supportsFamily:MTLGPUFamilyApple1];
    const char *define = fetch ? "#define BLOOD_BLEND_SRGB 1\n" : "#define BLOOD_BLEND_SRGB 0\n";
    NSMutableData *src = [NSMutableData dataWithBytes:define length:strlen(define)];
    [src appendBytes:ui_shader_prelude length:sizeof(ui_shader_prelude) - 1];
    [src appendBytes:msl length:len];
    [src appendBytes:ui_shader_entry length:sizeof(ui_shader_entry) - 1];
    id<MTLLibrary> lib = source_library(dev, src.bytes, src.length, err, cap);
    if (!lib) return false;
    static NSString *const names[SHADER_KINDS] = { @"blood_shader_fs", @"blood_shader_encoded_fs", @"blood_shader_pass_fs" };
    for (int i = 0; i < SHADER_KINDS; i++) {
        MTLRenderPipelineDescriptor *pd = [MTLRenderPipelineDescriptor new];
        pd.vertexFunction = [lib newFunctionWithName:@"blood_shader_vs"];
        pd.fragmentFunction = [lib newFunctionWithName:names[i]];
        MTLRenderPipelineColorAttachmentDescriptor *color = pd.colorAttachments[0];
        color.pixelFormat = i == SHADER_PASS ? MTLPixelFormatRGBA8Unorm : target_format(i == SHADER_ENCODED);
        if (i != SHADER_PASS && !fetch) {
            color.blendingEnabled = YES;
            color.sourceRGBBlendFactor = MTLBlendFactorOne;
            color.sourceAlphaBlendFactor = MTLBlendFactorOne;
            color.destinationRGBBlendFactor = MTLBlendFactorOneMinusSourceAlpha;
            color.destinationAlphaBlendFactor = MTLBlendFactorOneMinusSourceAlpha;
        }
        NSError *e = nil;
        id<MTLRenderPipelineState> pso = [dev newRenderPipelineStateWithDescriptor:pd error:&e];
        if (!pso) { copy_shader_diag(e.localizedDescription.UTF8String, err, cap); return false; }
        out[i] = pso;
    }
    return true;
}

// Compiles `msl` into `slot` (1..UI_MAX_SHADERS), or clears the slot when it is empty. Returns 0, or
// 1 plus the length of the message left in `err`; a slot whose new source fails keeps its old one.
uint64_t blood_ui_shader_set(uint64_t slot, const uint8_t *msl, uint64_t len, uint8_t *err, uint64_t cap) {
    char diag[1024] = { 0 };
    id<MTLRenderPipelineState> made[SHADER_KINDS] = { nil };
    bool ok = false;
    @autoreleasepool {
        if (slot == 0 || slot > UI_MAX_SHADERS) copy_shader_diag("shader slot out of range", diag, sizeof(diag));
        else if (len == 0) ok = true;
        else {
            id<MTLDevice> dev = ui_default_device();
            if (!dev) copy_shader_diag("no Metal device", diag, sizeof(diag));
            else ok = shader_build(dev, (const char *)msl, (size_t)len, made, diag, sizeof(diag));
        }
        if (ok) {
            os_unfair_lock_lock(&g_shader_mu);
            for (int i = 0; i < SHADER_KINDS; i++) g_shader_pso[slot - 1][i] = made[i];
            os_unfair_lock_unlock(&g_shader_mu);
            return 0;
        }
    }
    size_t n = strlen(diag);
    if (n > cap) n = (size_t)cap;
    if (err && n) memcpy(err, diag, n);
    return 1u + n;
}

static id<MTLRenderPipelineState> shader_program(UiMetal *m, uint32_t slot, bool pass) {
    if (slot == 0u || slot > UI_MAX_SHADERS) return nil;
    os_unfair_lock_lock(&g_shader_mu);
    id<MTLRenderPipelineState> pso = g_shader_pso[slot - 1u][pass ? SHADER_PASS : m->encoded ? SHADER_ENCODED : SHADER_LINEAR];
    os_unfair_lock_unlock(&g_shader_mu);
    return pso.device == m->device ? pso : nil;
}

// One glyph of a line, in pixels from the line's origin: its raster at `phase` goes at (x, y).
typedef struct { int32_t x, y; uint32_t phase; } UiShaderGlyph;

// Places every glyph of `line` as emit_glyph_inst does, starting `frac` into its first pixel. Its
// baseline is on one.
static NSMutableData *shader_place_glyphs(CTLineRef line, float frac, float sc, bool appkit, bool snap) {
    NSMutableData *out = [NSMutableData data];
    CFArrayRef runs = CTLineGetGlyphRuns(line);
    for (CFIndex r = 0; r < CFArrayGetCount(runs); r++) {
        CTRunRef run = CFArrayGetValueAtIndex(runs, r);
        CTFontRef rf = CFDictionaryGetValue(CTRunGetAttributes(run), kCTFontAttributeName);
        double em = appkit && rf ? CTFontGetSize(rf) * (double)sc : 0.0;
        CFIndex n = CTRunGetGlyphCount(run);
        CGPoint *at = n > 0 ? malloc((size_t)n * sizeof(*at)) : NULL;
        if (!at) continue;
        CTRunGetPositions(run, CFRangeMake(0, 0), at);
        for (CFIndex i = 0; i < n; i++) {
            float x = frac + (float)at[i].x * sc, whole = floorf(x);
            UiShaderGlyph g = { (int32_t)whole, (int32_t)-snap_baseline(-(float)at[i].y * sc, snap), glyph_phase(x - whole, em) };
            [out appendBytes:&g length:sizeof(g)];
        }
        free(at);
    }
    return out;
}

static void shader_draw_glyphs(CGContextRef ctx, CTLineRef line, NSData *placed, float sc) {
    const UiShaderGlyph *g = placed.bytes;
    CFArrayRef runs = CTLineGetGlyphRuns(line);
    for (CFIndex r = 0; r < CFArrayGetCount(runs); r++) {
        CTRunRef run = CFArrayGetValueAtIndex(runs, r);
        CTFontRef rf = CFDictionaryGetValue(CTRunGetAttributes(run), kCTFontAttributeName);
        CFIndex n = CTRunGetGlyphCount(run);
        CGGlyph *ids = n > 0 ? malloc((size_t)n * sizeof(*ids)) : NULL;
        if (!ids) continue;
        CTRunGetGlyphs(run, CFRangeMake(0, 0), ids);
        for (CFIndex i = 0; i < n; i++, g++) {
            CGPoint pos = { ((double)g->x + (double)glyph_phase_offset((uint8_t)g->phase)) / sc, (double)g->y / sc };
            if (rf) CTFontDrawGlyphs(rf, &ids[i], &pos, 1, ctx);
        }
        free(ids);
    }
}

// The text as coverage on the target's pixel grid, placed as shape_runs_to_glyphs places one line.
// `style` is the alignment (2 bits), then from bit 8 the sRGB color whose smoothing it takes.
static UiShaderText *shader_text(UiMetal *m, UiShaderLane *lane, const ImageInst *in, const uint8_t *text, uint32_t len,
                                 uint16_t size_milli, uint32_t key, uint32_t style, UiShaderRec *rec) {
    CTFontRef font = copy_font(m, size_milli, key);
    if (!font) return nil;
    float sc = m->scale;
    TextRun run = { .rect = { in->rect[0], in->rect[1], in->rect[2], in->rect[3] }, .size_milli = size_milli };
    float asc = (float)CTFontGetAscent(font), desc = (float)CTFontGetDescent(font), lead = (float)CTFontGetLeading(font);

    CFStringRef str = CFStringCreateWithBytes(NULL, text, len, kCFStringEncodingUTF8, false);
    CFDictionaryRef plain = str ? copy_text_attrs(font, key, size_milli, NULL) : NULL;
    CFMutableDictionaryRef attrs = plain ? CFDictionaryCreateMutableCopy(NULL, 0, plain) : NULL;
    // CoreText draws black, whatever the context's fill, unless told to use it.
    if (attrs) CFDictionarySetValue(attrs, kCTForegroundColorFromContextAttributeName, kCFBooleanTrue);
    if (plain) CFRelease(plain);
    CFAttributedStringRef astr = attrs ? CFAttributedStringCreate(NULL, str, attrs) : NULL;
    CTLineRef line = astr ? CTLineCreateWithAttributedString(astr) : NULL;
    if (astr) CFRelease(astr);
    if (attrs) CFRelease(attrs);
    if (str) CFRelease(str);
    if (!line) { CFRelease(font); return nil; }
    double tw = CTLineGetTypographicBounds(line, NULL, NULL, NULL);
    if (tw > (double)run.rect[2] + UI_TRUNCATE_SLACK && run.rect[2] > 20.0f) {
        CTLineRef cut = copy_truncated(m, NULL, line, font, run.rect[2], &tw);
        if (cut) { CFRelease(line); line = cut; }
    }
    float ox = 0.0f, by = 0.0f;
    single_line_origin(&run, false, (uint8_t)(style & 3u), tw, asc, desc, 0.0f, &ox, &by);
    uint8_t shade = !m->font_smoothing ? 0u : face_is_flat(key) ? UI_SHADE_FLAT
        : text_shade((uint8_t)(style >> 8), (uint8_t)(style >> 16), (uint8_t)(style >> 24));
    float gx = floorf(ox * sc), gy = snap_baseline(by * sc, m->font_smoothing);
    NSMutableData *placed = shader_place_glyphs(line, ox * sc - gx, sc, m->font_smoothing && shade != UI_SHADE_FLAT, m->font_smoothing);
    float pad = 2.0f;
    float x0 = floorf(gx) - pad, y0 = floorf(gy - asc * sc) - pad;
    uint32_t w = (uint32_t)fminf(8192.0f, ceilf((float)tw * sc) + 2.0f * pad + 2.0f);
    uint32_t h = (uint32_t)fminf(2048.0f, ceilf((asc + desc) * sc) + 2.0f * pad + 1.0f);
    float at_x = gx - x0, at_y = gy - y0;
    memcpy(rec->text_box, (float[4]){ ox, by - asc - lead * 0.5f, (float)tw, asc + desc + lead }, sizeof(rec->text_box));
    memcpy(rec->mask, (float[4]){ x0, y0, (float)w, (float)h }, sizeof(rec->mask));

    NSMutableData *id_ = [NSMutableData dataWithBytes:text length:len];
    struct { CFHashCode font; uint64_t faces; uint32_t w, h, key, size, shade, pad; float x, y; } dims = { CFHash(font), m->width_gen, w, h, key, size_milli, shade, 0u, at_x, at_y };
    [id_ appendBytes:&dims length:sizeof(dims)];
    [id_ appendData:placed];
    UiShaderText *hit = lane->texts[id_];
    if (!hit) {
        size_t bpr = (w + 15u) & ~15u;
        uint8_t *px = calloc(h, bpr);
        CGColorSpaceRef gray = CGColorSpaceCreateDeviceGray();
        CGContextRef ctx = px && gray ? CGBitmapContextCreate(px, w, h, 8, bpr, m->font_smoothing ? NULL : gray,
            (CGBitmapInfo)(m->font_smoothing ? kCGImageAlphaOnly : kCGImageAlphaNone)) : NULL;
        MTLTextureDescriptor *td = [MTLTextureDescriptor texture2DDescriptorWithPixelFormat:MTLPixelFormatR8Unorm width:w height:h mipmapped:NO];
        td.usage = MTLTextureUsageShaderRead;
        td.storageMode = cpu_tex_storage_mode(m->device);
        id<MTLTexture> tex = ctx ? [m->device newTextureWithDescriptor:td] : nil;
        if (tex) {
            CGContextSetAllowsFontSmoothing(ctx, m->font_smoothing);
            CGContextSetShouldSmoothFonts(ctx, m->font_smoothing && shade != UI_SHADE_FLAT);
            CGContextSetShouldAntialias(ctx, true);
            CGContextSetAllowsFontSubpixelPositioning(ctx, true);
            CGContextSetShouldSubpixelPositionFonts(ctx, true);
            if (m->font_smoothing) smooth_glyph_fill(ctx, shade);
            else CGContextSetGrayFillColor(ctx, 1.0, 1.0);
            CGContextTranslateCTM(ctx, at_x, (CGFloat)h - at_y);
            CGContextScaleCTM(ctx, sc, sc);
            shader_draw_glyphs(ctx, line, placed, sc);
            CGContextFlush(ctx);
            [tex replaceRegion:MTLRegionMake2D(0, 0, w, h) mipmapLevel:0 withBytes:px bytesPerRow:bpr];
            hit = [UiShaderText new];
            hit->tex = tex;
            if (lane->texts.count >= UI_SHADER_TEXTS) {
                for (NSData *k in lane->texts.allKeys) if (lane->texts[k]->used + 1u < lane->frame) [lane->texts removeObjectForKey:k];
            }
            lane->texts[id_] = hit;
        }
        if (ctx) CGContextRelease(ctx);
        if (gray) CGColorSpaceRelease(gray);
        free(px);
    }
    if (hit) hit->used = lane->frame;
    CFRelease(line);
    CFRelease(font);
    return hit;
}

static void shader_forget_text(UiMetal *m) {
    if (m->shaders) [m->shaders->texts removeAllObjects];
}

static inline uint32_t shader_word(const uint8_t *p, uint32_t i) {
    uint32_t w;
    memcpy(&w, p + (size_t)i * 4u, 4u);
    return w;
}

// Parses one payload into slot `ri`, copying its data to `*at` in the slot's buffer. False leaves
// the draw out.
static bool shader_capture_one(UiMetal *m, UiShaderLane *lane, uint32_t ri, const ImageInst *in,
                               const uint8_t *p, uint64_t len, size_t *at) {
    if (len < UI_SHADER_HEAD || shader_word(p, 0) != UI_SHADER_MAGIC) return false;
    uint32_t n = shader_word(p, 1);
    if (n == 0u || n > 8u || lane->pass_n[ri] + n > UI_MAX_SHADER_PASSES) return false;
    uint64_t off = UI_SHADER_HEAD + (uint64_t)n * UI_SHADER_PASS_HEAD;
    if (off > len) return false;
    UiShaderRec rec = { .first = lane->pass_n[ri], .passes = n, .text = -1, .time = in->uv[2], .live = shader_word(p, 7) == 1u };
    uint8_t *dst = lane->buf[ri].contents;
    size_t cap = lane->buf[ri].length;
    for (uint32_t i = 0; i < n; i++) {
        const uint8_t *h = p + UI_SHADER_HEAD + (size_t)i * UI_SHADER_PASS_HEAD;
        UiShaderPass ps = { .program = shader_word(h, 0), .w = shader_word(h, 1), .h = shader_word(h, 2),
                            .instances = shader_word(h, 4), .stride = shader_word(h, 5), .made = shader_word(h, 10) == 1u };
        uint64_t ulen = shader_word(h, 3);
        if (ps.stride > 64u || ps.instances > 65536u) return false;
        uint64_t dlen = ps.made ? 0u : (uint64_t)ps.instances * (4u + ps.stride) * 4u;
        if (ulen > len - off || dlen > len - off - ulen) return false;
        if (i + 1u < n && (ps.w == 0u || ps.h == 0u || ps.w > 8192u || ps.h > 8192u)) return false;
        for (uint32_t k = 0; k < 4u; k++) {
            ps.image[k] = shader_word(h, 6u + k);
            if ((ps.image[k] >> 28) == 3u && (ps.image[k] & 0xFFFFFFFu) >= i) return false;
        }
        size_t need = ((size_t)ulen + 2u * UI_SHADER_ALIGN) + (size_t)dlen;
        if (*at + need > cap) return false;
        ps.uniform_off = (uint32_t)*at;
        memcpy(dst + *at, p + off, (size_t)ulen);
        *at = (*at + (size_t)ulen + UI_SHADER_ALIGN) & ~(size_t)(UI_SHADER_ALIGN - 1u);
        ps.data_off = (uint32_t)*at;
        memcpy(dst + *at, p + off + ulen, (size_t)dlen);
        *at = (*at + (size_t)dlen + UI_SHADER_ALIGN - 1u) & ~(size_t)(UI_SHADER_ALIGN - 1u);
        off += ulen + dlen;
        lane->passes[ri][rec.first + i] = ps;
    }
    uint32_t text_len = shader_word(p, 3);
    if (text_len > 0u) {
        uint64_t text_off = shader_word(p, 2);
        uint32_t size = shader_word(p, 4);
        if (text_off > len || text_len > len - text_off || size == 0u || size > 65535u) return false;
        UiShaderText *t = shader_text(m, lane, in, p + text_off, text_len, (uint16_t)size, shader_word(p, 5), shader_word(p, 6), &rec);
        if (!t) return false;
        rec.text = (int32_t)lane->masks[ri].count;
        [lane->masks[ri] addObject:t];
    }
    lane->pass_n[ri] += n;
    lane->recs[ri][lane->rec_n[ri]++] = rec;
    return true;
}

// Takes the frame's shader draws out of the borrowed text bytes into ring slot `ri`, and points each
// instance's uv at its record, so a replay of the frame needs nothing from the app.
static bool shader_capture(UiMetal *m, uint32_t ri, ImageInst *insts, uint32_t count, const uint8_t *text, uint64_t text_len) {
    size_t need = 0;
    uint32_t draws = 0;
    for (uint32_t i = 0; i < count; i++) {
        if ((insts[i].image & (UI_IMAGE_SHADER | UI_IMAGE_EXTERNAL)) != UI_IMAGE_SHADER) continue;
        float off = insts[i].uv[0], len = insts[i].uv[1];
        if (!(off >= 0.0f && len >= (float)UI_SHADER_HEAD && (double)off + (double)len <= (double)text_len)) insts[i].uv[1] = 0.0f;
        else need += (size_t)len + 8u * 3u * UI_SHADER_ALIGN;
        draws++;
    }
    if (!m->shaders && draws == 0u) return true;
    if (!m->shaders) {
        UiShaderLane *made = [UiShaderLane new];
        made->texts = [NSMutableDictionary dictionary];
        made->targets = [NSMutableDictionary dictionary];
        for (uint32_t i = 0; i < RING_COUNT; i++) made->masks[i] = [NSMutableArray array];
        MTLTextureDescriptor *td = [MTLTextureDescriptor texture2DDescriptorWithPixelFormat:MTLPixelFormatRGBA8Unorm width:1 height:1 mipmapped:NO];
        td.usage = MTLTextureUsageShaderRead;
        td.storageMode = cpu_tex_storage_mode(m->device);
        made->blank = [m->device newTextureWithDescriptor:td];
        if (!made->blank) return false;
        [made->blank replaceRegion:MTLRegionMake2D(0, 0, 1, 1) mipmapLevel:0 withBytes:(const uint8_t[4]){ 0, 0, 0, 0 } bytesPerRow:4];
        m->shaders = made;
    }
    UiShaderLane *lane = m->shaders;
    lane->frame++;
    lane->rec_n[ri] = 0u;
    lane->pass_n[ri] = 0u;
    [lane->masks[ri] removeAllObjects];
    if (draws == 0u) { [lane->targets removeAllObjects]; return true; }
    if (!lane->buf[ri] || lane->buf[ri].length < need) {
        size_t cap = lane->buf[ri] ? lane->buf[ri].length : 4096u;
        while (cap < need) cap *= 2u;
        lane->buf[ri] = [m->device newBufferWithLength:cap options:MTLResourceStorageModeShared];
        if (!lane->buf[ri]) return false;
    }
    size_t at = 0;
    for (uint32_t i = 0; i < count; i++) {
        ImageInst *in = &insts[i];
        if ((in->image & (UI_IMAGE_SHADER | UI_IMAGE_EXTERNAL)) != UI_IMAGE_SHADER) continue;
        uint32_t ix = lane->rec_n[ri];
        bool ok = in->uv[1] > 0.0f && ix < UI_MAX_SHADER_DRAWS
            && shader_capture_one(m, lane, ri, in, text + (size_t)in->uv[0], (uint64_t)in->uv[1], &at);
        in->uv[0] = ok ? (float)ix : -1.0f;
        in->uv[3] = (float)ri;
    }
    return true;
}

// Binds a pass's images; bit i of the result says image i holds straight alpha.
static uint32_t shader_bind_images(UiMetal *m, id<MTLRenderCommandEncoder> enc, const UiShaderPass *ps, uint32_t rec_ix) {
    UiShaderLane *lane = m->shaders;
    uint32_t straight = 0u;
    for (uint32_t k = 0; k < 4u; k++) {
        uint32_t kind = ps->image[k] >> 28, img = ps->image[k] & 0xFFFFFFFu;
        id<MTLTexture> tex = nil;
        if (kind == 3u) {
            tex = lane->targets[@(rec_ix * 8u + img)];
        } else if (kind == 1u || kind == 2u) {
            uint32_t premul = 0u;
            uint32_t name = kind == 2u ? (img | UI_IMAGE_EXTERNAL) : img;
            tex = image_texture(m, name, &premul);
            if (tex && kind == 1u) {
                // As draw_images: this frame's slot reads the image, so an upload must not reuse it yet.
                uint32_t slot = img - 1u;
                uint8_t ak = m->image_active[slot];
                if (ak < RING_COUNT && m->image_ring[slot][ak] == tex) {
                    if (m->replay_pending) m->image_ring_mask[slot][ak] |= IMAGE_RING_REPLAY_BIT;
                    else if (m->encode_ri < RING_COUNT) m->image_ring_mask[slot][ak] |= (uint8_t)(1u << m->encode_ri);
                }
            }
            if (tex && premul == 0u) straight |= 1u << k;
            // Shaders read encoded sRGB numbers, so look past the format's conversion to linear.
            if (tex.pixelFormat == MTLPixelFormatRGBA8Unorm_sRGB) tex = [tex newTextureViewWithPixelFormat:MTLPixelFormatRGBA8Unorm];
            else if (tex.pixelFormat == MTLPixelFormatBGRA8Unorm_sRGB) tex = [tex newTextureViewWithPixelFormat:MTLPixelFormatBGRA8Unorm];
        }
        [enc setFragmentTexture:tex ? tex : lane->blank atIndex:k];
    }
    return straight;
}

static void shader_encode(UiMetal *m, id<MTLRenderCommandEncoder> enc, id<MTLRenderPipelineState> pso, uint32_t ri,
                          const UiShaderPass *ps, UiShaderUniforms *d, uint32_t rec_ix) {
    UiShaderLane *lane = m->shaders;
    d->stride = ps->stride;
    d->instances = ps->instances;
    d->images = shader_bind_images(m, enc, ps, rec_ix);
    [enc setRenderPipelineState:pso];
    [enc setVertexBytes:d length:sizeof(*d) atIndex:6];
    [enc setVertexBuffer:lane->buf[ri] offset:ps->data_off atIndex:7];
    if (ps->made) [enc setVertexBuffer:lane->buf[ri] offset:ps->uniform_off atIndex:5];
    [enc setFragmentBuffer:lane->buf[ri] offset:ps->uniform_off atIndex:5];
    [enc setFragmentBytes:d length:sizeof(*d) atIndex:6];
    [enc setFragmentBuffer:lane->buf[ri] offset:ps->data_off atIndex:7];
    [enc drawPrimitives:MTLPrimitiveTypeTriangle vertexStart:0 vertexCount:6 instanceCount:ps->instances ? ps->instances : 1u];
}

// Runs every draw's offscreen passes, before the frame's own render pass begins.
static void shader_encode_passes(UiMetal *m, id<MTLCommandBuffer> cb, uint32_t ri) {
    UiShaderLane *lane = m->shaders;
    if (!lane) return;
    for (uint32_t r = 0; r < lane->rec_n[ri]; r++) {
        const UiShaderRec *rec = &lane->recs[ri][r];
        for (uint32_t i = 0; i + 1u < rec->passes; i++) {
            const UiShaderPass *ps = &lane->passes[ri][rec->first + i];
            NSNumber *key = @(r * 8u + i);
            id<MTLTexture> tex = lane->targets[key];
            if (!tex || tex.width != ps->w || tex.height != ps->h) {
                MTLTextureDescriptor *td = [MTLTextureDescriptor texture2DDescriptorWithPixelFormat:MTLPixelFormatRGBA8Unorm width:ps->w height:ps->h mipmapped:NO];
                td.usage = MTLTextureUsageRenderTarget | MTLTextureUsageShaderRead;
                td.storageMode = MTLStorageModePrivate;
                tex = [m->device newTextureWithDescriptor:td];
                if (!tex) continue;
                lane->targets[key] = tex;
            }
            MTLRenderPassDescriptor *rpd = [MTLRenderPassDescriptor renderPassDescriptor];
            rpd.colorAttachments[0].texture = tex;
            rpd.colorAttachments[0].loadAction = MTLLoadActionClear;
            rpd.colorAttachments[0].storeAction = MTLStoreActionStore;
            rpd.colorAttachments[0].clearColor = MTLClearColorMake(0.0, 0.0, 0.0, 0.0);
            id<MTLRenderCommandEncoder> enc = [cb renderCommandEncoderWithDescriptor:rpd];
            if (!enc) continue;
            id<MTLRenderPipelineState> pso = shader_program(m, ps->program, true);
            if (pso) {
                UiShaderUniforms d = {
                    .rect = { 0.0f, 0.0f, (float)ps->w, (float)ps->h },
                    .viewport = { (float)ps->w, (float)ps->h }, .scale = 1.0f, .time = rec->time, .alpha = 1.0f,
                };
                shader_encode(m, enc, pso, ri, ps, &d, r);
            }
            [enc endEncoding];
        }
    }
}

static inline bool image_is_shader(uint32_t image) {
    return (image & (UI_IMAGE_SHADER | UI_IMAGE_EXTERNAL)) == UI_IMAGE_SHADER;
}

// Draws one shader instance in the frame's pass. The caller rebinds its own pipeline after it.
static void shader_draw(UiMetal *m, id<MTLRenderCommandEncoder> enc, const ImageInst *in, const ClipRect *clips, const FrameUniforms *u) {
    UiShaderLane *lane = m->shaders;
    if (!lane || in->uv[0] < 0.0f) return;
    uint32_t r = (uint32_t)in->uv[0], ri = (uint32_t)in->uv[3];
    if (ri >= RING_COUNT || r >= lane->rec_n[ri]) return;
    const UiShaderRec *rec = &lane->recs[ri][r];
    const UiShaderPass *ps = &lane->passes[ri][rec->first + rec->passes - 1u];
    id<MTLRenderPipelineState> pso = shader_program(m, ps->program, false);
    if (!pso) return;
    // A held picture that is gone takes with it what was made of it (held_mac.inc).
    if (!m->held) {
        for (uint32_t i = 0; i < rec->passes; i++)
            for (uint32_t k = 0; k < 4u; k++) if (lane->passes[ri][rec->first + i].image[k] == (0x20000000u | (UI_MAX_EXTERNAL + 1u))) return;
    }
    UiShaderUniforms d = {
        .rect = in->rect, .clip = in->clip, .viewport = u->viewport_pt,
        .scale = u->scale, .time = rec->time, .alpha = (float)in->tint[3],
    };
    if ((in->flags & 32u) != 0u) {
        uint32_t slot = in->flags >> 16;
        if (!clips || slot >= MAX_CLIPS) return;
        d.clip = clips[slot].rect;
        d.clip_radii = clips[slot].radii;
    }
    if (rec->text >= 0) {
        d.flags |= 2u;
        memcpy(&d.rect, rec->text_box, sizeof(rec->text_box));
        memcpy(&d.mask, rec->mask, sizeof(rec->mask));
        // The mask is on the pixel grid of the frame as captured; the draw keeps to the node's box.
        [enc setFragmentTexture:lane->masks[ri][(NSUInteger)rec->text]->tex atIndex:4];
    } else {
        [enc setFragmentTexture:lane->blank atIndex:4];
    }
    shader_encode(m, enc, pso, ri, ps, &d, r);
}
