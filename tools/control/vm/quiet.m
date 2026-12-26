// A library for one start of the app that measures it on a Mac somebody uses (DYLD_INSERT_LIBRARIES): its window shows
// without taking the focus, has no Dock icon, makes no sound and asks for nothing. The app itself believes that it's in
// front, as it rests otherwise; the system and the other programs know better. It writes to $QUIET_LOG, each second,
// how many pictures the window drew, and what the display link was asked for. $QUIET_CLICK is "X Y" from the window's top
// left corner: a click of the app's own that no other program sees, once the file $QUIET_CLICK_WHEN is there.
#import <AppKit/AppKit.h>
#import <QuartzCore/QuartzCore.h>
#import <objc/runtime.h>
#include <stdatomic.h>

static FILE *g_log;
static atomic_long g_drawn;
static double now(void) { return CACurrentMediaTime(); }

static IMP swap(Class c, SEL s, id block) {
    Method m = class_getInstanceMethod(c, s);
    return m ? method_setImplementation(m, imp_implementationWithBlock(block)) : NULL;
}

static void click(NSWindow *w, double x, double y) {
    NSPoint p = NSMakePoint(x, w.frame.size.height - y);
    static const NSEventType kinds[] = {NSEventTypeMouseMoved, NSEventTypeLeftMouseDown, NSEventTypeLeftMouseUp};
    for (int i = 0; i < 3; i++) dispatch_after(dispatch_time(DISPATCH_TIME_NOW, i * 80 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
        [NSApp postEvent:[NSEvent mouseEventWithType:kinds[i] location:p modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime windowNumber:w.windowNumber context:nil eventNumber:0 clickCount:i > 0 pressure:i == 1] atStart:NO];
    });
}

__attribute__((constructor)) static void begin(void) {
    const char *log = getenv("QUIET_LOG");
    NSArray<NSString *> *args = NSProcessInfo.processInfo.arguments;
    // Not in the daemon, the launcher, or an agent's CLI, which inherit it.
    if (!log || ![args[0].lastPathComponent isEqualToString:@"nova"] || [args containsObject:@"daemon"] || [args containsObject:@"mcp"]) return;
    g_log = fopen(log, "a");
    if (!g_log) return;
    setlinebuf(g_log);
    __block IMP policy = swap(NSApplication.class, @selector(setActivationPolicy:), ^BOOL(NSApplication *a, NSApplicationActivationPolicy p) {
        (void)p;
        return ((BOOL (*)(id, SEL, NSInteger))policy)(a, @selector(setActivationPolicy:), NSApplicationActivationPolicyAccessory);
    });
    swap(NSApplication.class, @selector(activateIgnoringOtherApps:), ^(id a, BOOL f) { (void)a; (void)f; });
    if (@available(macOS 14.0, *)) swap(NSApplication.class, @selector(activate), ^(id a) { (void)a; });
    swap(NSWindow.class, @selector(makeKeyAndOrderFront:), ^(NSWindow *w, id s) { (void)s; [w orderFrontRegardless]; });
    swap(NSWindow.class, @selector(makeKeyWindow), ^(id w) { (void)w; });
    swap(NSApplication.class, @selector(isActive), ^BOOL(id a) { (void)a; return YES; });
    swap(NSWindow.class, @selector(isKeyWindow), ^BOOL(NSWindow *w) { return w.frame.size.width > 600; });
    swap(NSSound.class, @selector(play), ^BOOL(id s) { (void)s; return YES; });
    Class notices = NSClassFromString(@"UNUserNotificationCenter");
    if (notices) {
        swap(notices, NSSelectorFromString(@"requestAuthorizationWithOptions:completionHandler:"), ^(id c, NSUInteger o, void (^done)(BOOL, NSError *)) { (void)c; (void)o; if (done) done(NO, nil); });
        swap(notices, NSSelectorFromString(@"addNotificationRequest:withCompletionHandler:"), ^(id c, id r, void (^done)(NSError *)) { (void)c; (void)r; if (done) done(nil); });
    }
    __block IMP next = swap(CAMetalLayer.class, @selector(nextDrawable), ^id(CAMetalLayer *l) {
        atomic_fetch_add(&g_drawn, 1);
        return ((id (*)(id, SEL))next)(l, @selector(nextDrawable));
    });
    if (@available(macOS 14.0, *)) {
        __block IMP range = swap(CADisplayLink.class, @selector(setPreferredFrameRateRange:), ^(CADisplayLink *l, CAFrameRateRange r) {
            fprintf(g_log, "%.3f link %g %g %g\n", now(), (double)r.minimum, (double)r.maximum, (double)r.preferred);
            ((void (*)(id, SEL, CAFrameRateRange))range)(l, @selector(setPreferredFrameRateRange:), r);
        });
    }
    dispatch_source_t t = dispatch_source_create(DISPATCH_SOURCE_TYPE_TIMER, 0, 0, dispatch_get_global_queue(QOS_CLASS_UTILITY, 0));
    dispatch_source_set_timer(t, dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC), NSEC_PER_SEC, 0);
    __block BOOL clicked = NO;
    dispatch_source_set_event_handler(t, ^{
        fprintf(g_log, "%.3f drawn %ld\n", now(), atomic_exchange(&g_drawn, 0));
        const char *when = getenv("QUIET_CLICK_WHEN"), *at = getenv("QUIET_CLICK");
        double x, y;
        if (clicked || !when || !at || access(when, F_OK) || sscanf(at, "%lf %lf", &x, &y) != 2) return;
        clicked = YES;
        dispatch_async(dispatch_get_main_queue(), ^{
            for (NSWindow *w in NSApp.windows) if (w.visible && w.frame.size.width > 600) {
                fprintf(g_log, "%.3f click in a window of %.0f x %.0f, app active: %d, seen: %d\n", now(), w.frame.size.width, w.frame.size.height, NSRunningApplication.currentApplication.active, (w.occlusionState & NSWindowOcclusionStateVisible) != 0);
                [NSNotificationCenter.defaultCenter postNotificationName:NSApplicationDidBecomeActiveNotification object:NSApp];
                [NSNotificationCenter.defaultCenter postNotificationName:NSWindowDidBecomeKeyNotification object:w];
                click(w, x, y);
                return;
            }
        });
    });
    dispatch_resume(t);
    (void)CFBridgingRetain(t);
}
