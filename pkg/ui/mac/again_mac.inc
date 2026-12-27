// The last frame once more, at a later time (Glitched Nova addition, see pkg/UPSTREAM.md and ui/app/pace.blood).
// Included by metal_mac.m after ui_metal_render_frame.
//
// Where nothing moves but shaders on the window's clock, the next picture is the last frame with another time. The
// renderer still has all it was made of (UiLastFrame), so nobody lays out, encodes or shapes anything for it: it takes
// a drawable and has the GPU draw the same buffers.

// Whether the next frame has more to do than draw: atlases to clear, glyphs or icons that didn't make the last one.
static bool again_owes(UiMetal *m) {
    return (m->async_state && atomic_load_explicit(&m->async_state->fail_bits, memory_order_acquire) != 0u)
        || atomic_load_explicit(&m->atlas_reset_bits, memory_order_acquire) != 0u || atomic_load_explicit(&m->icon_atlas_full, memory_order_acquire)
        || m->atlas_overflowed || m->atlas_needs_clear || m->color_atlas_needs_clear || m->icon_atlas_prev
        || m->icon_upload_n > 0u || m->glyph_blit_n > 0u || m->immediate_wake_needed;
}

// Draws the last frame with its live shaders at `time`, in seconds. Returns 0 when it can't and a whole frame has to
// come, else the microseconds it took, at least 1. With `at_hand` it waits for nothing, and says UI_AGAIN_LATER when no
// drawable is there. What waits here keeps keys and messages waiting.
uint64_t ui_metal_again(UiMetal *m, float time, bool at_hand) {
    if (!m || !m->last_frame.valid || !m->queue || !m->inflight || !m->shaders || again_owes(m)) return 0;
    const uint64_t t0 = now_ns(m);
    UiShaderLane *lane = m->shaders;
    UiLastFrame *f = &m->last_frame;
    const uint32_t ri = f->ri;
    @autoreleasepool {
        // The layer above hosted pages keeps its picture unless a shader may be in it.
        const bool pages = m->overlay_layer && !m->headless, both = pages && f->ov_i_count > 0u;
        // Two drawables at once are for a caller that waits.
        if (at_hand && (both || m->headless)) return 0;
        if (dispatch_semaphore_wait(m->inflight, at_hand ? DISPATCH_TIME_NOW : dispatch_time(DISPATCH_TIME_NOW, (int64_t)metal_frame_wait_ns(m))) != 0) return at_hand ? UI_AGAIN_LATER : 0;
        dispatch_semaphore_t permit = m->inflight;
        id<CAMetalDrawable> drawable = nil, over = nil;
        id<MTLTexture> target = nil;
        if (m->headless) {
            if (ensure_offscreen_texture(m)) target = m->offscreen_tex;
        } else {
            m->gate = drawable_gate(m, m->gate, m->layer);
            layer_transaction(m->layer, false);
            if (both) {
                m->overlay_gate = drawable_gate(m, m->overlay_gate, m->overlay_layer);
                layer_transaction(m->overlay_layer, false);
                over = take_drawable(m, m->overlay_gate);
            }
            if (at_hand) {
                drawable = drawable_at_hand(m->gate);
                if (!drawable) {
                    dispatch_semaphore_signal(permit);
                    return UI_AGAIN_LATER;
                }
            } else if (!both || over) drawable = take_drawable(m, m->gate);
            target = drawable.texture;
        }
        pthread_mutex_lock(&m->post_pass_mu);
        const bool post = m->post_pass_fn != NULL;
        pthread_mutex_unlock(&m->post_pass_mu);
        id<MTLCommandBuffer> cb = target ? [m->queue commandBuffer] : nil;
        dispatch_group_t gpu_done = nil;
        for (uint32_t i = 0; cb && i < RING_COUNT && !gpu_done; i++) if (dispatch_group_wait(m->gpu_done[i], DISPATCH_TIME_NOW) == 0) {
            gpu_done = m->gpu_done[i];
            m->gpu_ticket[i] = ++m->gpu_serial; // Whoever draws into an image this reads waits for it.
        }
        for (uint32_t r = 0; r < lane->rec_n[ri]; r++) if (lane->recs[ri][r].live) lane->recs[ri][r].time = time;
        f->uniforms.frame_ix = m->frame_ix++;
        m->encode_ri = ri;
        if (!gpu_done || !encode_frame_passes(m, cb, target, over.texture, pages && !both, f, post)) {
            dispatch_semaphore_signal(permit);
            return 0;
        }
        dispatch_group_t slot = m->slot_done[ri];
        dispatch_group_enter(slot);
        dispatch_group_enter(gpu_done);
        [cb addCompletedHandler:^(id<MTLCommandBuffer> done) {
            if (done.status != MTLCommandBufferStatusCompleted) fprintf(stderr, "ui metal: drawing the last frame again failed (status=%lu)\n", (unsigned long)done.status);
            dispatch_group_leave(slot);
            dispatch_group_leave(gpu_done);
            dispatch_semaphore_signal(permit);
        }];
        if (m->headless) {
            [cb commit];
            [cb waitUntilCompleted];
            atomic_store(&m->offscreen_fresh, cb.status == MTLCommandBufferStatusCompleted);
        } else {
            frame_follow(m->gate, cb, drawable, ++m->frame_serial);
            release_windowed_offscreen(m, false);
            [cb presentDrawable:drawable];
            if (over) [cb presentDrawable:over];
            [cb commit];
            if (at_hand) {
                m->gate->ahead = true;
                drawable_ask(m->gate);
            }
        }
        m->again_n++;
    }
    const uint64_t us = (now_ns(m) - t0) / 1000uLL;
    return us > 0uLL ? us : 1uLL;
}

void ui_metal_when_at_hand(UiMetal *m, void (*then)(uint64_t host, uint64_t ts), uint64_t host, uint64_t ts) {
    // The queue asks for one drawable after the other, so this comes after the one that is on its way.
    if (m && m->gate) dispatch_async(m->gate->queue, ^{ dispatch_async(dispatch_get_main_queue(), ^{ then(host, ts); }); });
}

// How often it did. For tests.
uint64_t ui_metal_again_count(const UiMetal *m) { return m ? m->again_n : 0; }
