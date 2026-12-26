// Box shadows, blending in sRGB and font smoothing (Glitched Nova additions, see pkg/UPSTREAM.md and
// ui/render_options.blood). Included by metal_mac.m after build_pipeline.
//
// shaders.metal.inc keeps these behind UI_NOVA_PAINT and UI_SRGB_BLEND, both unset in the shipped
// Metal library, so its bytes still match. A window that needs either compiles the same source here
// with them set, once per process and mode.
#define UI_RENDER_SRGB_BLEND     1u
#define UI_RENDER_FONT_SMOOTHING 2u
#define UI_RENDER_SNAP_EDGES     4u
#define UI_FLAG_LOOSE            128u // A quad or image in a scaled group: its edges stay where they are.

static _Atomic uint32_t g_render_options = 0u;
static void shader_forget_text(UiMetal *m);
static pthread_mutex_t g_paint_mu = PTHREAD_MUTEX_INITIALIZER;
static id<MTLLibrary> g_paint_lib[2];
static id<MTLRenderPipelineState> g_shadow_pso;

static id<MTLLibrary> paint_library(id<MTLDevice> dev, bool encoded, char *diag, size_t cap) {
    pthread_mutex_lock(&g_paint_mu);
    id<MTLLibrary> lib = g_paint_lib[encoded];
    if (!lib || lib.device != dev) {
        const char *head = encoded ? "#define UI_NOVA_PAINT 1\n#define UI_SRGB_BLEND 1\n" : "#define UI_NOVA_PAINT 1\n#define UI_SRGB_BLEND 0\n";
        NSMutableData *src = [NSMutableData dataWithBytes:head length:strlen(head)];
        [src appendBytes:ui_shaders_msl length:sizeof(ui_shaders_msl) - 1];
        lib = source_library(dev, src.bytes, src.length, diag, cap);
        g_paint_lib[encoded] = lib;
    }
    pthread_mutex_unlock(&g_paint_mu);
    return lib;
}

// The kinds only UI_NOVA_PAINT draws: shadows and gradients at an angle.
static inline bool quad_is_shadow(uint32_t kind) { return kind >= 32u && kind <= 34u; }

// Moves the edges of `r` (x, y, w, h in points) to the nearest whole pixels, halves up. A thousandth
// short of a half counts as one, so what moves by whole pixels keeps its shape.
static inline void snap_edges(float r[4], float sc) {
    if (!(r[2] > 0.0f) || !(r[3] > 0.0f)) return;
    float x0 = floorf(r[0] * sc + 0.501f), y0 = floorf(r[1] * sc + 0.501f);
    float x1 = floorf((r[0] + r[2]) * sc + 0.501f), y1 = floorf((r[1] + r[3]) * sc + 0.501f);
    r[0] = x0 / sc;
    r[1] = y0 / sc;
    r[2] = (x1 - x0) / sc;
    r[3] = (y1 - y0) / sc;
}

static void snap_vec(blood_f32x4 *v, float sc) {
    float r[4] = { (*v)[0], (*v)[1], (*v)[2], (*v)[3] };
    snap_edges(r, sc);
    *v = (blood_f32x4){ r[0], r[1], r[2], r[3] };
}

static void snap_quads(QuadInst *q, uint32_t n, float sc) {
    for (uint32_t i = 0; i < n; i++) {
        if ((q[i].flags & UI_FLAG_LOOSE) != 0u) continue;
        snap_vec(&q[i].rect, sc);
        snap_vec(&q[i].clip, sc);
    }
}

static void snap_images(ImageInst *im, uint32_t n, float sc) {
    for (uint32_t i = 0; i < n; i++) {
        if ((im[i].flags & UI_FLAG_LOOSE) != 0u) continue;
        snap_vec(&im[i].rect, sc);
        snap_vec(&im[i].clip, sc);
    }
}

// The pipeline for shadows in a window that blends linearly, whose own library lacks them.
static id<MTLRenderPipelineState> shadow_pipeline(UiMetal *m) {
    char diag[512] = { 0 };
    UiMetalPipelines p = { .library = paint_library(m->device, false, diag, sizeof(diag)) };
    pthread_mutex_lock(&g_paint_mu);
    id<MTLRenderPipelineState> pso = g_shadow_pso.device == m->device ? g_shadow_pso : nil;
    if (!pso && p.library && build_pipeline(&p, PIPE_QUAD, diag, sizeof(diag))) pso = g_shadow_pso = p.state[PIPE_QUAD];
    pthread_mutex_unlock(&g_paint_mu);
    if (!pso) fprintf(stderr, "ui metal: shadows: %s\n", diag);
    return pso;
}

static bool frame_has_shadows(const QuadInst *quads, uint32_t count) {
    for (uint32_t i = 0; i < count; i++) if (quad_is_shadow(quads[i].kind)) return true;
    return false;
}

// Quads that cut the overlay layer open for a page (`ui.engine.QUAD_PAGE`). As the shader's vibrancy they clear
// what the layer has there. In any other target there is no page below, and they stay the clear boxes they are.
#define UI_QUAD_PAGE 36u
static void open_page_holes(QuadInst *q, uint32_t n) { for (uint32_t i = 0; i < n; i++) if (q[i].kind == UI_QUAD_PAGE) q[i].kind = 1u; }

// Options for windows opened from now on.
void ui_metal_set_default_options(uint32_t bits) { atomic_store(&g_render_options, bits); }

// Switches a renderer between frames. False leaves it as it was.
bool ui_metal_set_options(UiMetal *m, uint32_t bits) {
    if (!m || !m->device) return false;
    bool encoded = (bits & UI_RENDER_SRGB_BLEND) != 0u;
    if (encoded != m->encoded) {
        char diag[512] = { 0 };
        UiMetalPipelines next = { .encoded = encoded };
        if (encoded) {
            next.library = paint_library(m->device, true, diag, sizeof(diag));
            if (!next.library || !build_pipeline(&next, PIPE_QUAD, diag, sizeof(diag))) {
                fprintf(stderr, "ui metal: sRGB blending: %s\n", diag);
                return false;
            }
        }
        pthread_mutex_lock(&m->pso_mu);
        m->pipelines = next;
        m->shader_reload_gen++;
        pthread_mutex_unlock(&m->pso_mu);
        if (!encoded && !open_ui_pipelines(m, diag, sizeof(diag))) return false;
        m->encoded = encoded;
        // Frames in flight keep the textures they use.
        m->held = nil;
        m->offscreen_tex = nil;
        m->blur_tex_a = nil;
        m->blur_tex_b = nil;
        if (m->layer) m->layer.pixelFormat = target_format(encoded);
        if (m->overlay_layer) m->overlay_layer.pixelFormat = target_format(encoded);
        atomic_store(&m->offscreen_fresh, false);
        m->last_frame.valid = false;
    }
    m->snap_edges = (bits & UI_RENDER_SNAP_EDGES) != 0u;
    // As AppKit, leave smoothing off for a user who turned it off.
    NSUserDefaults *defaults = NSUserDefaults.standardUserDefaults;
    bool allowed = ![defaults objectForKey:@"AppleFontSmoothing"] || [defaults integerForKey:@"AppleFontSmoothing"] != 0;
    bool smooth = (bits & UI_RENDER_FONT_SMOOTHING) != 0u && allowed;
    if (smooth != m->font_smoothing) {
        m->font_smoothing = smooth;
        m->glyph_shade = 0u;
        shader_forget_text(m);
        // The glyph bitmap's format differs, so make it again.
        if (m->txb_raster_ctx) CGContextRelease(m->txb_raster_ctx);
        free(m->txb_raster_buf);
        m->txb_raster_ctx = NULL;
        m->txb_raster_buf = NULL;
        m->txb_raster_w = m->txb_raster_h = 0u;
        atomic_fetch_or_explicit(&m->atlas_reset_bits, ATLAS_RESET_OTHER, memory_order_release);
    }
    return true;
}
