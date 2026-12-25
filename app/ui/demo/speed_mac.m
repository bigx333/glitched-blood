// For `nova.ui.demo --speed`: keeps its window from taking the focus, and measures what the display showed.
// The window's own code runs unchanged; this listens where it hands frames to the graphics card.

#import <AppKit/AppKit.h>
#import <Metal/Metal.h>
#import <QuartzCore/QuartzCore.h>
#import <objc/runtime.h>
#include <pthread.h>
#include <stdint.h>
#include <stdlib.h>
#include <sys/resource.h>

enum { MOST = 8192 };

// One stretch of work. Times are in seconds, on the clock of `CACurrentMediaTime`.
static struct {
    double inputs[MOST];
    struct { double taken, shown; } frames[MOST];
    double gpu[MOST];
    uint32_t input_n, frame_n, gpu_n, lost;
    double began, cpu;
} now;
static pthread_mutex_t mu = PTHREAD_MUTEX_INITIALIZER;
static bool measuring;
static __weak CAMetalLayer *main_layer;

static IMP replace(Class c, SEL s, id block) {
    Method m = class_getInstanceMethod(c, s);
    if (m == NULL) { fprintf(stderr, "nova.ui.demo: the system has no %s\n", sel_getName(s)); _exit(70); }
    IMP was = method_getImplementation(m), imp = imp_implementationWithBlock(block);
    if (!class_addMethod(c, s, imp, method_getTypeEncoding(m))) method_setImplementation(m, imp);
    return was;
}

// Call it before the window opens. 0 without a graphics card.
uint32_t nova_speed_prepare(void) {
    @autoreleasepool {
        static BOOL (*policy)(id, SEL, NSApplicationActivationPolicy);
        policy = (void *)replace(NSApplication.class, @selector(setActivationPolicy:), ^BOOL(NSApplication *me, NSApplicationActivationPolicy p) {
            (void)p;
            return policy(me, @selector(setActivationPolicy:), NSApplicationActivationPolicyAccessory);
        });
        replace(NSApplication.class, @selector(activateIgnoringOtherApps:), ^(id me, BOOL y) { (void)me; (void)y; });
        replace(NSApplication.class, @selector(activate), ^(id me) { (void)me; });
        replace(NSRunningApplication.class, @selector(activateWithOptions:), ^BOOL(id me, NSUInteger o) { (void)me; (void)o; return NO; });
        replace(NSWindow.class, @selector(makeKeyWindow), ^(id me) { (void)me; });
        replace(NSWindow.class, @selector(makeKeyAndOrderFront:), ^(NSWindow *me, id sender) {
            (void)sender;
            // What the user does with the pointer goes to what is below.
            me.ignoresMouseEvents = YES;
            [me orderFrontRegardless];
        });

        static id (*next)(id, SEL);
        next = (void *)replace(CAMetalLayer.class, @selector(nextDrawable), ^id(CAMetalLayer *me) {
            id<CAMetalDrawable> d = next(me, @selector(nextDrawable));
            const double taken = CACurrentMediaTime();
            pthread_mutex_lock(&mu);
            if (main_layer == nil) main_layer = me;
            const bool ours = main_layer == me;
            pthread_mutex_unlock(&mu);
            if (!ours) return d;
            [d addPresentedHandler:^(id<MTLDrawable> shown) {
                pthread_mutex_lock(&mu);
                if (measuring && taken >= now.began) {
                    if (shown.presentedTime <= 0.0) now.lost++;
                    else if (now.frame_n < MOST) { now.frames[now.frame_n].taken = taken; now.frames[now.frame_n++].shown = shown.presentedTime; }
                }
                pthread_mutex_unlock(&mu);
            }];
            return d;
        });
        id<MTLDevice> card = MTLCreateSystemDefaultDevice();
        id<MTLCommandBuffer> one = [[card newCommandQueue] commandBuffer];
        if (one == nil) return 0;
        static void (*commit)(id, SEL);
        commit = (void *)replace(object_getClass(one), @selector(commit), ^(id<MTLCommandBuffer> me) {
            [me addCompletedHandler:^(id<MTLCommandBuffer> done) {
                const double took = done.GPUEndTime - done.GPUStartTime;
                pthread_mutex_lock(&mu);
                if (measuring && took > 0.0 && now.gpu_n < MOST) now.gpu[now.gpu_n++] = took;
                pthread_mutex_unlock(&mu);
            }];
            commit(me, @selector(commit));
        });
        return 1;
    }
}

static double cpu_seconds(void) {
    struct rusage u;
    getrusage(RUSAGE_SELF, &u);
    return (double)(u.ru_utime.tv_sec + u.ru_stime.tv_sec) + (double)(u.ru_utime.tv_usec + u.ru_stime.tv_usec) / 1e6;
}

void nova_speed_begin(void) {
    pthread_mutex_lock(&mu);
    now.input_n = now.frame_n = now.gpu_n = now.lost = 0;
    now.cpu = cpu_seconds();
    now.began = CACurrentMediaTime();
    measuring = true;
    pthread_mutex_unlock(&mu);
}

// Something is about to reach the window.
void nova_speed_input(void) {
    pthread_mutex_lock(&mu);
    if (now.input_n < MOST) now.inputs[now.input_n++] = CACurrentMediaTime();
    pthread_mutex_unlock(&mu);
}

static int by_size(const void *a, const void *b) { const double x = *(const double *)a, y = *(const double *)b; return x < y ? -1 : x > y; }
static int by_taken(const void *a, const void *b) { return by_size(a, b); }

static void put(char *out, size_t cap, double *v, uint32_t n) {
    if (n == 0) { snprintf(out, cap, "-"); return; }
    qsort(v, n, sizeof(double), by_size);
    snprintf(out, cap, "%.1f / %.1f", v[n / 2] * 1000.0, v[n * 95 / 100] * 1000.0);
}

// Says what was measured since the beginning. `each` is whether every input stands for itself; else they
// come faster than frames, and only the frames count.
void nova_speed_end(const uint8_t *label, uint64_t label_n, uint32_t each) {
    static double waits[MOST], gaps[MOST];
    __block double rate = 0.0;
    __block bool seen = false;
    dispatch_sync(dispatch_get_main_queue(), ^{
        for (NSWindow *w in NSApp.windows) {
            if (!w.isVisible || w.contentView == nil || w.frame.size.width < 400.0) continue;
            rate = (double)w.screen.maximumFramesPerSecond;
            seen = (w.occlusionState & NSWindowOcclusionStateVisible) != 0;
        }
    });
    pthread_mutex_lock(&mu);
    measuring = false;
    const double took = CACurrentMediaTime() - now.began, cpu = cpu_seconds() - now.cpu;
    qsort(now.frames, now.frame_n, sizeof(now.frames[0]), by_taken);
    uint32_t wait_n = 0, gap_n = 0, late = 0;
    if (each) {
        for (uint32_t i = 0, f = 0; i < now.input_n; i++) {
            while (f < now.frame_n && now.frames[f].taken < now.inputs[i]) f++;
            if (f < now.frame_n) waits[wait_n++] = now.frames[f].shown - now.inputs[i];
        }
    }
    for (uint32_t f = 1; f < now.frame_n; f++) {
        const double gap = now.frames[f].shown - now.frames[f - 1].shown;
        gaps[gap_n++] = gap;
        if (rate > 0.0 && gap > 1.5 / rate) late++;
    }
    char w[48], g[48], c[48];
    put(w, sizeof w, waits, wait_n);
    put(g, sizeof g, gaps, gap_n);
    put(c, sizeof c, now.gpu, now.gpu_n);
    double load[3] = { 0 };
    getloadavg(load, 3);
    printf("%.*s: %u frames in %.1f s, %u not shown; between frames %s ms, %u of %u later than the display's next; ", (int)label_n, label, now.frame_n, took, now.lost, g, late, gap_n);
    if (each) printf("from input to the display %s ms; ", w);
    printf("graphics card %s ms; %.0f%% of a core; display %.0f Hz, window %s, load %.0f\n", c, cpu / took * 100.0, rate, seen ? "seen" : "COVERED", load[0]);
    fflush(stdout);
    pthread_mutex_unlock(&mu);
}
