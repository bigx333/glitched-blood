// Style.rotation (Glitched Nova addition, see pkg/UPSTREAM.md and ui/gpu/turn.blood). Included by
// metal_mac.m before draw_layer.
//
// A subtree that turns has draw bands of its own, named by a quad of kind QUAD_TURN. Those bands are
// drawn with the angle in buffer 8, which only the UI_NOVA_PAINT build of the shaders reads.
#define QUAD_TURN    35u
#define TURN_SLOT    8   // The engine uses 0 to 4, and custom shaders (shader_mac.inc) 5 to 7 in the same encoder.
#define UI_MAX_TURNS 32u // More turned subtrees than this in a layer are drawn straight.

typedef struct { float at[2]; float c, s; } UiTurn;

typedef struct {
    uint32_t n;
    struct { uint32_t first, last; UiTurn turn; } at[UI_MAX_TURNS];
    UiMetalPipelines psos;
    int32_t bound; // The entry of `at` the encoder has, or -1.
} UiTurns;

static UiMetalPipelines g_turn_psos;

static void turn_bind(id<MTLRenderCommandEncoder> enc, const UiTurn *t) {
    const UiTurn still = { { 0.0f, 0.0f }, 1.0f, 0.0f };
    [enc setVertexBytes:t ? t : &still length:sizeof(UiTurn) atIndex:TURN_SLOT];
    [enc setFragmentBytes:t ? t : &still length:sizeof(UiTurn) atIndex:TURN_SLOT];
}

// The turns among a layer's quads, and the pipelines to draw them with. A window that blends linearly
// has the shipped library, which can't turn, so it borrows from the one its shadows use.
static void turns_read(UiMetal *m, const QuadInst *q, uint32_t start, uint32_t count, const UiMetalPipelines *own, UiTurns *out) {
    out->n = 0u;
    out->bound = -1;
    for (uint32_t i = start; q && i < start + count && out->n < UI_MAX_TURNS; i++) {
        if (q[i].kind != QUAD_TURN) continue;
        out->at[out->n].first = ui_draw_band(q[i].flags);
        out->at[out->n].last = (uint32_t)q[i].clip[2];
        out->at[out->n++].turn = (UiTurn){ { q[i].rect[0], q[i].rect[1] }, q[i].clip[0], q[i].clip[1] };
    }
    if (out->n == 0u) return;
    out->psos = *own;
    if (own->encoded) return;
    char diag[512] = { 0 };
    id<MTLLibrary> lib = paint_library(m->device, false, diag, sizeof(diag));
    pthread_mutex_lock(&g_paint_mu);
    if (g_turn_psos.library != lib) g_turn_psos = (UiMetalPipelines){ .library = lib };
    bool ok = lib != nil;
    for (UiPipeline i = 0; ok && i < PIPE_BLUR; i++) {
        if (!g_turn_psos.state[i]) ok = build_pipeline(&g_turn_psos, i, diag, sizeof(diag));
    }
    if (ok) out->psos = g_turn_psos;
    pthread_mutex_unlock(&g_paint_mu);
    if (!ok) {
        fprintf(stderr, "ui metal: rotation: %s\n", diag);
        out->n = 0u;
    }
}

// Before band `b` is drawn, or UINT32_MAX after the last: binds its angle and answers its pipelines.
static const UiMetalPipelines *turn_band(id<MTLRenderCommandEncoder> enc, UiTurns *t, uint32_t b, const UiMetalPipelines *own) {
    int32_t want = -1;
    for (uint32_t i = 0; i < t->n; i++) if (b >= t->at[i].first && b <= t->at[i].last) want = (int32_t)i;
    if (want != t->bound) turn_bind(enc, want < 0 ? NULL : &t->at[want].turn);
    t->bound = want;
    return want < 0 ? own : &t->psos;
}
