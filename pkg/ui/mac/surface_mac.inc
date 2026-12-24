// Native views in `View.surface` slots (Glitched Nova addition, see pkg/UPSTREAM.md).
// Included by shell_mac.m before blood_ui_present_frame.
//
// A frame carries its placements as the last images it lists, marked with UI_IMAGE_SURFACE, so
// every run loop places them and they move in the same transaction as the frame. The renderer
// never sees them.

#define UI_IMAGE_SURFACE      0x20000000u
#define UI_SURFACE_CLIP_RADII 1u
#define UI_SURFACE_REGION     2u // A place of app_mac.inc: `image` holds its tag, `uv[0]` its kind.
#define UI_SURFACE_CAP        256u

static _Atomic(UiSurfacePlacer) g_surface_placer;

@implementation UiSurfaceHost
+ (void)setPlacer:(UiSurfacePlacer)fn { atomic_store(&g_surface_placer, fn); }
@end

// The number of images left once the placements at the end are cut off.
static uint32_t surface_split(const ImageInst *images, uint32_t n) {
    while (n > 0u && (images[n - 1u].image & 0xE0000000u) == UI_IMAGE_SURFACE) n--;
    return n;
}

static void shell_place_regions(MacShell *s, const ImageInst *at, uint32_t n) {
    if (s->is_panel || !s->metal_view) return;
    NSMutableData *regions = nil;
    double scale = s->ui_scale > 0.0f ? (double)s->ui_scale : 1.0;
    for (uint32_t i = 0u; i < n; i++) {
        if ((at[i].flags & UI_SURFACE_REGION) == 0u) continue;
        AppRegion r = {
            .rect = NSMakeRect(at[i].rect[0] * scale, at[i].rect[1] * scale, at[i].rect[2] * scale, at[i].rect[3] * scale),
            .kind = (uint32_t)at[i].uv[0], .tag = at[i].image & ~0xE0000000u, .overlay = (at[i].flags & 4u) != 0u,
        };
        if (!regions) regions = [NSMutableData data];
        [regions appendBytes:&r length:sizeof(r)];
    }
    app_set_regions(s, regions);
}

static void shell_place_views(MacShell *s, const ImageInst *at, uint32_t n) {
    UiSurfacePlacer place = atomic_load(&g_surface_placer);
    NSView *root = s->window.contentView;
    if (!place || !root || !s->metal_view) return;
    UiSurfacePlace *out = calloc(n ? n : 1u, sizeof(*out));
    if (!out) return;
    double k = s->ui_scale > 0.0f ? (double)s->ui_scale : 1.0;
    uint32_t m = 0u;
    for (uint32_t i = 0u; i < n && m < UI_SURFACE_CAP; i++) {
        const ImageInst *in = &at[i];
        if ((in->flags & UI_SURFACE_REGION) != 0u) continue;
        if ((in->flags & UI_SURFACE_CLIP_RADII) != 0u) {
            if (m > 0u) for (int c = 0; c < 4; c++) out[m - 1u].clip_radii[c] = (float)(in->uv[c] * k);
            continue;
        }
        UiSurfacePlace p = {
            .slot = in->image & ~0xE0000000u,
            .frame = NSMakeRect(in->rect[0] * k, in->rect[1] * k, in->rect[2] * k, in->rect[3] * k),
            .clip = NSMakeRect(in->clip[0] * k, in->clip[1] * k, in->clip[2] * k, in->clip[3] * k),
            .opacity = (float)in->tint[0],
            .scale = (float)((double)in->tint[1] * k),
            .overlay = (in->flags & 4u) != 0u,
        };
        for (int c = 0; c < 4; c++) p.radii[c] = (float)(in->uv[c] * k);
        out[m++] = p;
    }
    NSView *ov = s->overlay_metal_view;
    [CATransaction begin];
    [CATransaction setDisableActions:YES];
    place(root, s->metal_view, ov.superview == root ? ov : nil, out, m);
    [CATransaction commit];
    free(out);
}
