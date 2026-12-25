// windows PID...: how many windows the system has for these programs, on the screen or not, and which program
// is in front. Only asks; it needs no permission and shows nothing.
#import <AppKit/AppKit.h>

int main(int argc, char **argv) {
    @autoreleasepool {
        int count = 0, seen = 0;
        NSArray *all = CFBridgingRelease(CGWindowListCopyWindowInfo(kCGWindowListOptionAll, kCGNullWindowID));
        for (NSDictionary *w in all) {
            for (int i = 1; i < argc; i++) {
                if ([w[(id)kCGWindowOwnerPID] intValue] != atoi(argv[i])) continue;
                count++;
                seen += [w[(id)kCGWindowIsOnscreen] boolValue];
            }
        }
        printf("{\"windows\": %d, \"on_screen\": %d, \"listed\": %lu, \"front\": %d}\n", count, seen, (unsigned long)all.count, NSWorkspace.sharedWorkspace.frontmostApplication.processIdentifier);
    }
    return 0;
}
