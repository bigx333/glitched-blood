// Taking a drawable without waiting long for it (Glitched Nova addition, see pkg/UPSTREAM.md). Included
// by metal_mac.m before the frame is encoded.
//
// `nextDrawable` waits up to a second when the window server keeps the layer's drawables, as it does with
// those of a window behind others. It's asked on a queue of its own, and the thread that draws waits only
// this long; then it skips the frame, and the drawable, once it's there, brings a new one.
//
// A frame that wasn't shown, for whatever reason, is owed: the engine thinks it's on the screen and, with
// nothing left to move, stops. So frame_owed asks for another, soon at first and then more seldom, until one
// is shown. A window nobody sees is left alone, as it draws itself anew when it's seen again.
#define DRAWABLE_WAIT_MS         50
#define DRAWABLE_WAIT_PENDING_MS 4 // For one asked for by a frame before, or behind other windows.
#define OWED_FIRST_MS            16
#define OWED_MOST_MS             250

@interface UiDrawableGate : NSObject {
@public
    CAMetalLayer *layer;
    dispatch_queue_t queue;
    dispatch_semaphore_t done;
    pthread_mutex_t mu; // Guards `owner`, which wakes are sent through.
    UiMetal *owner;
    id<CAMetalDrawable> got;
    atomic_bool late; // The drawing thread gave up on the request under way.
    atomic_bool covered; // As the renderer's.
    atomic_bool owing; // A new frame will be asked for.
    atomic_uint misses; // How many frames in a row weren't shown.
    atomic_ullong last; // The latest frame handed over.
    bool asked;
    bool ahead; // Asked for before it was needed: nobody has waited for it yet.
}
@end

@implementation UiDrawableGate
- (void)dealloc { pthread_mutex_destroy(&mu); }
@end

static UiDrawableGate *drawable_gate(UiMetal *m, UiDrawableGate *old, CAMetalLayer *layer) {
    if (old && old->layer == layer) return old;
    if (old) {
        pthread_mutex_lock(&old->mu);
        old->owner = NULL;
        pthread_mutex_unlock(&old->mu);
    }
    if (!layer) return nil;
    UiDrawableGate *g = [UiDrawableGate new];
    g->layer = layer;
    g->queue = dispatch_queue_create("ui.drawable", dispatch_queue_attr_make_with_qos_class(DISPATCH_QUEUE_SERIAL, QOS_CLASS_USER_INTERACTIVE, 0));
    g->done = dispatch_semaphore_create(0);
    pthread_mutex_init(&g->mu, NULL);
    g->owner = m;
    atomic_store(&g->covered, atomic_load(&m->covered));
    return g;
}

static void drawable_wake(UiDrawableGate *g) {
    pthread_mutex_lock(&g->mu);
    UiMetal *m = g->owner;
    if (m && m->icon_mu_init) {
        pthread_mutex_lock(&m->icon_mu);
        void (*cb)(void *) = m->icon_ready_cb;
        void *ctx = m->icon_ready_ctx;
        pthread_mutex_unlock(&m->icon_mu);
        if (cb) cb(ctx);
    }
    pthread_mutex_unlock(&g->mu);
}

static void frame_owed(UiDrawableGate *g) {
    if (!g || atomic_load(&g->covered) || atomic_exchange(&g->owing, true)) return;
    const uint32_t n = atomic_fetch_add(&g->misses, 1u);
    const int64_t ms = n < 5u ? OWED_FIRST_MS << n : OWED_MOST_MS;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, MIN(ms, OWED_MOST_MS) * (int64_t)NSEC_PER_MSEC), dispatch_get_global_queue(QOS_CLASS_USER_INTERACTIVE, 0), ^{
        atomic_store(&g->owing, false);
        drawable_wake(g);
    });
}

// Whether this Mac's displays say when they showed a frame; a virtual one may give 0 for every frame.
// The iOS simulator can't be asked.
#if TARGET_OS_OSX
static atomic_bool g_times_told;
#endif

// Follows a frame handed to the GPU, `serial` of its window. It's owed when the GPU fails it, or when the
// window server lets the last one go without showing it; one before the last doesn't matter.
static void frame_follow(UiDrawableGate *g, id<MTLCommandBuffer> cb, id<CAMetalDrawable> d, uint64_t serial) {
    if (!g) return;
    atomic_store(&g->last, serial);
    [cb addCompletedHandler:^(id<MTLCommandBuffer> done) {
        if (done.status != MTLCommandBufferStatusCompleted && atomic_load(&g->last) == serial) frame_owed(g);
    }];
#if TARGET_OS_OSX
    [d addPresentedHandler:^(id<MTLDrawable> shown) {
        if (atomic_load(&g->last) != serial) return;
        if (shown.presentedTime > 0.0) atomic_store(&g_times_told, true);
        if (shown.presentedTime > 0.0 || !atomic_load(&g_times_told)) atomic_store(&g->misses, 0u);
        else if (atomic_load(&g->misses) < 8u) frame_owed(g); // A window off every screen never shows one.
    }];
#else
    (void)d;
#endif
}

// Changes the layer only when it must, as a drawable may be on its way from it.
static void layer_transaction(CAMetalLayer *layer, bool with) {
    if (layer.presentsWithTransaction != (BOOL)with) layer.presentsWithTransaction = with;
}

static void drawable_ask(UiDrawableGate *g) {
    if (g->asked) return;
    g->asked = true;
    dispatch_async(g->queue, ^{
        @autoreleasepool {
            id<CAMetalDrawable> d = [g->layer nextDrawable];
            bool any = d != nil;
            g->got = d;
            dispatch_semaphore_signal(g->done);
            if (!atomic_exchange(&g->late, false)) return;
            if (any) drawable_wake(g); else frame_owed(g);
        }
    });
}

// The one asked for, if it is there, and else none, without waiting. Who draws with it asks for the next one right after,
// so that it's there in time.
static id<CAMetalDrawable> drawable_at_hand(UiDrawableGate *g) {
    if (!g) return nil;
    if (!g->asked) g->ahead = true;
    drawable_ask(g);
    if (dispatch_semaphore_wait(g->done, DISPATCH_TIME_NOW) != 0) return nil;
    id<CAMetalDrawable> d = g->got;
    g->got = nil;
    g->asked = g->ahead = false;
    CGSize size = g->layer.drawableSize;
    return d && fabs((double)d.texture.width - size.width) < 1.0 && fabs((double)d.texture.height - size.height) < 1.0 ? d : nil;
}

static id<CAMetalDrawable> take_drawable(UiMetal *m, UiDrawableGate *g) {
    if (!g) return nil;
    const int64_t wait = (atomic_load(&m->covered) || (g->asked && !g->ahead) ? DRAWABLE_WAIT_PENDING_MS : DRAWABLE_WAIT_MS) * (int64_t)NSEC_PER_MSEC;
    const dispatch_time_t until = dispatch_time(DISPATCH_TIME_NOW, wait);
    g->ahead = false;
    for (int tries = 0; tries < 2; tries++) {
        drawable_ask(g);
        if (dispatch_semaphore_wait(g->done, until) != 0) {
            atomic_store(&g->late, true);
            if (dispatch_semaphore_wait(g->done, DISPATCH_TIME_NOW) != 0) return nil;
            atomic_store(&g->late, false);
        }
        id<CAMetalDrawable> d = g->got;
        g->got = nil;
        g->asked = false;
        // One asked for before the window changed its size is let go.
        CGSize size = g->layer.drawableSize;
        if (!d || (fabs((double)d.texture.width - size.width) < 1.0 && fabs((double)d.texture.height - size.height) < 1.0)) return d;
    }
    return nil;
}

void ui_metal_set_covered(UiMetal *m, bool covered) {
    if (!m) return;
    atomic_store(&m->covered, covered);
    if (m->gate) atomic_store(&m->gate->covered, covered);
}

// The host calls it after a frame for the screen that drew nothing there, or only a part.
void ui_metal_frame_missed(UiMetal *m) {
    if (m && !m->headless) frame_owed(m->gate);
}
