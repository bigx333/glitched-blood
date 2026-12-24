// Taking a drawable without waiting long for it (Glitched Nova addition, see pkg/UPSTREAM.md). Included
// by metal_mac.m before the frame is encoded.
//
// `nextDrawable` waits up to a second when the window server keeps the layer's drawables, as it does with
// those of a window behind others. It's asked on a queue of its own, and the thread that draws waits only
// this long; then it skips the frame, and the drawable, once it's there, brings a new one.
#define DRAWABLE_WAIT_MS         50
#define DRAWABLE_WAIT_COVERED_MS 4

@interface UiDrawableGate : NSObject {
@public
    CAMetalLayer *layer;
    dispatch_queue_t queue;
    dispatch_semaphore_t done;
    pthread_mutex_t mu; // Guards `owner`, which wakes are sent through.
    UiMetal *owner;
    id<CAMetalDrawable> got;
    atomic_bool late; // The drawing thread gave up on the request under way.
    bool asked;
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

static id<CAMetalDrawable> take_drawable(UiMetal *m, UiDrawableGate *g) {
    if (!g) return nil;
    const int64_t wait = (atomic_load(&m->covered) ? DRAWABLE_WAIT_COVERED_MS : DRAWABLE_WAIT_MS) * (int64_t)NSEC_PER_MSEC;
    const dispatch_time_t until = dispatch_time(DISPATCH_TIME_NOW, wait);
    for (int tries = 0; tries < 2; tries++) {
        if (!g->asked) {
            g->asked = true;
            dispatch_async(g->queue, ^{
                @autoreleasepool {
                    id<CAMetalDrawable> d = [g->layer nextDrawable];
                    bool any = d != nil;
                    g->got = d;
                    dispatch_semaphore_signal(g->done);
                    // Late with nothing, behind other windows: asking again would only wait again.
                    if (atomic_exchange(&g->late, false) && any) drawable_wake(g);
                }
            });
        }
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
    if (m) atomic_store(&m->covered, covered);
}
