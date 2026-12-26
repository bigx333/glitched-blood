// The picture a window showed last, held for app shaders (Glitched Nova addition, see pkg/UPSTREAM.md and ui/held.blood).
// Included by metal_mac.m before encode_frame_passes.
//
// A drawable can't be read once it's shown, and doesn't have to be: the renderer keeps what the last frame was made of
// (UiLastFrame), so it is drawn once more, into a texture. That stays on the GPU, and nobody waits for it: the next
// frame goes to the same queue and so comes after it.
//
// Its image ID is that of external slot UI_MAX_EXTERNAL + 1, one past those of an app.
#define UI_MAX_HELD_PAGES 8u

static bool encode_frame_passes(UiMetal *m, id<MTLCommandBuffer> cb, id<MTLTexture> target_tex, id<MTLTexture> overlay_tex,
                                bool skip_overlay, const UiLastFrame *f, bool post_pass_on);

// Clears what lies under the hosted pages, which are views of their own between the frame's two layers.
static void held_open_pages(UiMetal *m, id<MTLRenderCommandEncoder> enc, id<MTLRenderPipelineState> quad, id<MTLBuffer> clips, const FrameUniforms *u) {
    if (m->held_page_n == 0u || !quad) return;
    QuadInst q[UI_MAX_HELD_PAGES];
    memset(q, 0, sizeof(q));
    for (uint32_t i = 0; i < m->held_page_n; i++) {
        const float *r = m->held_pages[i];
        q[i].rect = q[i].clip = (blood_f32x4){ r[0], r[1], r[2], r[3] };
        q[i].kind = 1u; // As the hole for the window's vibrancy.
    }
    const size_t len = m->held_page_n * sizeof(QuadInst);
    [enc setRenderPipelineState:quad];
    [enc setVertexBytes:q length:len atIndex:0];
    [enc setVertexBytes:u length:sizeof(*u) atIndex:1];
    [enc setFragmentBytes:q length:len atIndex:0];
    [enc setFragmentBytes:u length:sizeof(*u) atIndex:1];
    // Without a clip in the frame there is no table; these quads name none.
    if (clips) [enc setFragmentBuffer:clips offset:0 atIndex:2];
    else [enc setFragmentBytes:(const float[16]){ 0 } length:64 atIndex:2];
    [enc drawPrimitives:MTLPrimitiveTypeTriangle vertexStart:0 vertexCount:6 instanceCount:m->held_page_n];
}

// Holds what the last frame showed. `pages`: x, y, w and h of each hosted page, in points from the top left. False when
// there is no last frame, or the GPU is stuck; what was held before then stays.
bool ui_metal_hold(UiMetal *m, const float *pages, uint32_t n) {
    if (!m || !m->last_frame.valid || !m->queue || !m->inflight) return false;
    // Asked again before another frame: that one already has the first picture in it, if anything reads it.
    if (m->held && m->held_frame == m->last_frame.uniforms.frame_ix) return true;
    uint32_t w, h;
    offscreen_target_dims(m, &w, &h);
    @autoreleasepool {
        MTLTextureDescriptor *td = [MTLTextureDescriptor texture2DDescriptorWithPixelFormat:target_format(m->encoded) width:w height:h mipmapped:NO];
        td.usage = MTLTextureUsageRenderTarget | MTLTextureUsageShaderRead;
        td.storageMode = MTLStorageModePrivate;
        id<MTLTexture> tex = [m->device newTextureWithDescriptor:td];
        if (!tex || dispatch_semaphore_wait(m->inflight, dispatch_time(DISPATCH_TIME_NOW, (int64_t)metal_frame_wait_ns(m))) != 0) return false;
        UiLastFrame f = m->last_frame;
        // Frost needs one target for all, which the window doesn't have then.
        if (m->overlay_layer || (!m->headless && m->layer.framebufferOnly)) f.frost_n = 0u;
        id<MTLCommandBuffer> cb = [m->queue commandBuffer];
        const uint32_t was_ri = m->encode_ri;
        m->encode_ri = f.ri; // The images it reads are busy as long as the slot is.
        m->held_page_n = n < UI_MAX_HELD_PAGES ? n : UI_MAX_HELD_PAGES;
        if (m->held_page_n) memcpy(m->held_pages, pages, m->held_page_n * sizeof(m->held_pages[0]));
        const bool ok = cb && encode_frame_passes(m, cb, tex, nil, false, &f, false);
        m->held_page_n = 0u;
        m->encode_ri = was_ri;
        dispatch_semaphore_t permit = m->inflight;
        if (!ok) {
            dispatch_semaphore_signal(permit);
            return false;
        }
        dispatch_group_t slot = m->slot_done[f.ri];
        dispatch_group_enter(slot);
        [cb addCompletedHandler:^(id<MTLCommandBuffer> done) {
            if (done.status != MTLCommandBufferStatusCompleted) fprintf(stderr, "ui metal: holding the picture failed (status=%lu)\n", (unsigned long)done.status);
            dispatch_group_leave(slot);
            dispatch_semaphore_signal(permit);
        }];
        [cb commit];
        // A picture held before, which this one may show, stays with the command buffer until it's done.
        m->held = tex;
        m->held_frame = m->last_frame.uniforms.frame_ix;
    }
    return true;
}

// Frames on the GPU keep the texture until they are done.
void ui_metal_drop_held(UiMetal *m) { if (m) m->held = nil; }

bool ui_metal_has_held(const UiMetal *m) { return m && m->held != nil; }
