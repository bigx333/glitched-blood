// A window, and ten times a second in /tmp/seen.now what nova_desk_is_seen says of it: whether a notification may stay away.
#include "../../../app/nova/desktop/desk_mac.m"
int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        NSWindow *w = [[NSWindow alloc] initWithContentRect:NSMakeRect(200, 200, 700, 450) styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable backing:NSBackingStoreBuffered defer:NO];
        w.title = @"Seen";
        w.collectionBehavior = NSWindowCollectionBehaviorFullScreenPrimary;
        [w makeKeyAndOrderFront:nil];
        [NSApp activateIgnoringOtherApps:YES];
        [NSTimer scheduledTimerWithTimeInterval:0.1 repeats:YES block:^(NSTimer *t) {
            (void)t;
            FILE *f = fopen("/tmp/seen.now", "w");
            fprintf(f, "%u active=%u mini=%u visible=%u space=%u level=%ld full=%u\n", nova_desk_is_seen(), NSApp.active, w.miniaturized, (unsigned)((w.occlusionState & NSWindowOcclusionStateVisible) != 0), w.onActiveSpace, (long)w.level, (unsigned)((w.styleMask & NSWindowStyleMaskFullScreen) != 0));
            fclose(f);
        }];
        [NSApp run];
    }
}
