// hand COMMAND: a person's hands and eyes in the VM, with real events of the system. Points are from the
// screen's top left corner. It refuses to run on a real Mac.
//   windows [PID]              the system's windows, front to back, and which app is in front
//   click X Y [right|double]   down, up; says so if something else covers the app in front there
//   drag X Y X2 Y2 [SECONDS]   in 20 steps of 20 ms, or over so long a time: 0.1 for a flick, 3 to take pictures of it
//   scroll X Y DY              positive shows what is further down
//                              click, drag and scroll hold no keys, or those of a last word such as holding=Cmd+Shift
//   key CHORD                  Cmd+Shift+P, Escape, Ctrl+Left
//   burst TEXT CHORD TEXT      the three without a pause, as while a frame takes long
//   type TEXT [fast]           fast: all of it at once, faster than any hand
//   tree PID                   what VoiceOver finds in the app
//   press PID LABEL            does what VoiceOver does to activate the element
//   window PID minimise|restore|fullscreen|window|close|front
#import <AppKit/AppKit.h>
#include <sys/sysctl.h>

static double g_hold = 0.02; // How long a key of a chord is held.

static void nap(double s) { [NSThread sleepForTimeInterval:s]; }

// What the system hasn't taken in yet is lost when the program that posted it ends, so `main` waits for it.
// Its count is always one ahead of ours, measured in the VM.
static uint32_t g_posted, g_before;
static uint32_t taken(void) { return CGEventSourceCounterForEventType(kCGEventSourceStateCombinedSessionState, kCGAnyInputEventType); }
static void post(CGEventRef e) {
    if (g_posted++ == 0) g_before = taken();
    CGEventPost(kCGHIDEventTap, e);
}
static void wait_taken(void) {
    if (!g_posted) return;
    NSDate *from = NSDate.date;
    while (taken() - g_before <= g_posted && -from.timeIntervalSinceNow < 5) nap(0.005);
    uint32_t n = taken() - g_before;
    if (n <= g_posted) fprintf(stderr, "hand: the system took %u of %u events in 5 s\n", n, g_posted);
    nap(0.02);
}

static CGEventFlags g_held; // The keys a click, a drag or the wheel is meant to have.

static void mouse(CGEventType t, CGPoint p, CGMouseButton b, int64_t clicks) {
    CGEventRef e = CGEventCreateMouseEvent(NULL, t, p, b);
    CGEventSetFlags(e, g_held); // Else it has the modifiers of the last chord, and Ctrl makes it a right click.
    CGEventSetIntegerValueField(e, kCGMouseEventClickState, clicks);
    post(e);
    CFRelease(e);
    nap(0.02);
}

static CGKeyCode code_of(NSString *name, bool *found) {
    static NSDictionary<NSString *, NSNumber *> *named;
    if (!named) {
        NSMutableDictionary *d = [@{ @"escape": @53, @"return": @36, @"enter": @36, @"tab": @48, @"space": @49, @"backspace": @51, @"delete": @117, @"left": @123, @"right": @124, @"down": @125, @"up": @126,
                                     @"home": @115, @"end": @119, @"pageup": @116, @"pagedown": @121, @"f1": @122, @"f3": @99, @"f5": @96, @"f11": @103 } mutableCopy];
        // The VM has the US layout.
        const char *keys = "asdfhgzxcv\0bqweryt123465=97-80]ou[ip\0lj'k;\\,/nm.";
        for (int i = 0; i < 48; i++) if (keys[i]) d[[NSString stringWithFormat:@"%c", keys[i]]] = @(i);
        named = d;
    }
    NSNumber *n = named[name.lowercaseString];
    *found = n != nil;
    return n.unsignedShortValue;
}

static bool modifiers(NSArray<NSString *> *names, CGEventFlags *flags) {
    for (NSString *m in names) {
        NSString *l = m.lowercaseString;
        if ([l isEqualToString:@"cmd"]) *flags |= kCGEventFlagMaskCommand;
        else if ([l isEqualToString:@"shift"]) *flags |= kCGEventFlagMaskShift;
        else if ([l isEqualToString:@"alt"] || [l isEqualToString:@"option"]) *flags |= kCGEventFlagMaskAlternate;
        else if ([l isEqualToString:@"ctrl"]) *flags |= kCGEventFlagMaskControl;
        else { fprintf(stderr, "hand: no modifier %s\n", m.UTF8String); return false; }
    }
    return true;
}

static int key(NSString *chord) {
    NSArray<NSString *> *parts = [chord componentsSeparatedByString:@"+"];
    CGEventFlags flags = 0;
    if (!modifiers([parts subarrayWithRange:NSMakeRange(0, parts.count - 1)], &flags)) return 2;
    bool found;
    CGKeyCode c = code_of(parts.lastObject, &found);
    if (!found) { fprintf(stderr, "hand: no key %s\n", parts.lastObject.UTF8String); return 2; }
    if (c >= 123 && c <= 126) flags |= kCGEventFlagMaskSecondaryFn | kCGEventFlagMaskNumericPad;
    for (int down = 1; down >= 0; down--) {
        CGEventRef e = CGEventCreateKeyboardEvent(NULL, c, down);
        CGEventSetFlags(e, flags);
        post(e);
        CFRelease(e);
        if (g_hold > 0) nap(g_hold);
    }
    return 0;
}

static void type(NSString *text, bool fast) {
    [text enumerateSubstringsInRange:NSMakeRange(0, text.length) options:NSStringEnumerationByComposedCharacterSequences usingBlock:^(NSString *s, NSRange a, NSRange b, BOOL *stop) {
        (void)a; (void)b; (void)stop;
        if ([s isEqualToString:@"\n"]) { key(@"Return"); return; }
        UniChar u[16];
        NSUInteger n = MIN(s.length, 16u);
        [s getCharacters:u range:NSMakeRange(0, n)];
        for (int down = 1; down >= 0; down--) {
            CGEventRef e = CGEventCreateKeyboardEvent(NULL, 0, down);
            CGEventSetFlags(e, 0); // Else it has the modifiers of the last chord.
            CGEventKeyboardSetUnicodeString(e, n, u);
            post(e);
            CFRelease(e);
        }
        if (!fast) nap(0.01);
    }];
}

static id attribute(AXUIElementRef e, CFStringRef name) {
    CFTypeRef v = NULL;
    return AXUIElementCopyAttributeValue(e, name, &v) == kAXErrorSuccess ? CFBridgingRelease(v) : nil;
}

static CGRect frame_of(AXUIElementRef e) {
    CGRect r = CGRectZero;
    id p = attribute(e, kAXPositionAttribute), s = attribute(e, kAXSizeAttribute);
    if (p) AXValueGetValue((__bridge AXValueRef)p, kAXValueTypeCGPoint, &r.origin);
    if (s) AXValueGetValue((__bridge AXValueRef)s, kAXValueTypeCGSize, &r.size);
    return r;
}

// What VoiceOver would say of it.
static NSString *name_of(AXUIElementRef e) {
    for (NSString *a in @[@"AXTitle", @"AXDescription"]) {
        id v = attribute(e, (__bridge CFStringRef)a);
        if ([v isKindOfClass:NSString.class] && [v length]) return v;
    }
    return @"";
}

static bool walk(AXUIElementRef e, int depth, bool (^each)(AXUIElementRef, int)) {
    if (depth > 60 || each(e, depth)) return depth <= 60;
    for (id kid in attribute(e, kAXChildrenAttribute)) if (walk((__bridge AXUIElementRef)kid, depth + 1, each)) return true;
    return false;
}

// Says so when a click won't reach the app in front, such as under a notification.
static void look_before(CGPoint p) {
    NSRunningApplication *front = NSWorkspace.sharedWorkspace.frontmostApplication;
    AXUIElementRef all = AXUIElementCreateSystemWide(), e = NULL;
    pid_t pid = 0;
    if (AXUIElementCopyElementAtPosition(all, p.x, p.y, &e) == kAXErrorSuccess && e) {
        (void)AXUIElementGetPid(e, &pid);
        CFRelease(e);
    }
    CFRelease(all);
    if (!pid || pid == front.processIdentifier) return;
    NSRunningApplication *there = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
    if ([there.bundleIdentifier hasPrefix:@"com.apple.WebKit"]) return; // The inside of a web view.
    fprintf(stderr, "hand: at %g,%g is %s, not %s\n", p.x, p.y, (there.localizedName ?: @"another program").UTF8String, (front.localizedName ?: @"the app in front").UTF8String);
}

static int windows(pid_t only) {
    NSMutableArray *out = [NSMutableArray array];
    for (NSDictionary *w in CFBridgingRelease(CGWindowListCopyWindowInfo(kCGWindowListOptionAll, kCGNullWindowID))) {
        pid_t pid = [w[(id)kCGWindowOwnerPID] intValue];
        if (only ? pid != only : [w[(id)kCGWindowLayer] intValue] != 0) continue;
        [out addObject:@{ @"pid": @(pid), @"app": w[(id)kCGWindowOwnerName] ?: @"", @"title": w[(id)kCGWindowName] ?: @"", @"layer": w[(id)kCGWindowLayer], @"on_screen": w[(id)kCGWindowIsOnscreen] ?: @NO, @"at": w[(id)kCGWindowBounds] }];
    }
    NSRunningApplication *front = NSWorkspace.sharedWorkspace.frontmostApplication;
    NSMutableDictionary *all = [@{ @"front": @(front.processIdentifier), @"front_app": front.localizedName ?: @"", @"windows": out } mutableCopy];
    if (only) {
        AXUIElementRef app = AXUIElementCreateApplication(only);
        NSMutableArray *ax = [NSMutableArray array];
        for (id w in attribute(app, kAXWindowsAttribute)) {
            AXUIElementRef e = (__bridge AXUIElementRef)w;
            CGRect r = frame_of(e);
            [ax addObject:@{ @"title": name_of(e), @"minimised": attribute(e, kAXMinimizedAttribute) ?: @NO, @"full_screen": attribute(e, CFSTR("AXFullScreen")) ?: @NO, @"main": attribute(e, kAXMainAttribute) ?: @NO, @"focused": attribute(e, kAXFocusedAttribute) ?: @NO, @"at": @[@(r.origin.x), @(r.origin.y), @(r.size.width), @(r.size.height)] }];
        }
        all[@"ax"] = ax;
        CFRelease(app);
    }
    puts([[NSString alloc] initWithData:[NSJSONSerialization dataWithJSONObject:all options:NSJSONWritingSortedKeys error:nil] encoding:NSUTF8StringEncoding].UTF8String);
    return 0;
}

static int tree(pid_t pid) {
    AXUIElementRef app = AXUIElementCreateApplication(pid);
    __block int n = 0;
    walk(app, 0, ^bool(AXUIElementRef e, int depth) {
        CGRect r = frame_of(e);
        id value = attribute(e, kAXValueAttribute);
        NSString *said = [value isKindOfClass:NSString.class] || [value isKindOfClass:NSNumber.class] ? [NSString stringWithFormat:@" = %@", value] : @"";
        printf("%*s%s \"%s\"%s%s%s [%g,%g %gx%g]\n", depth * 2, "", [attribute(e, kAXRoleAttribute) ?: @"?" UTF8String], name_of(e).UTF8String, said.UTF8String,
               [attribute(e, kAXFocusedAttribute) boolValue] ? " focused" : "", attribute(e, kAXEnabledAttribute) && ![attribute(e, kAXEnabledAttribute) boolValue] ? " disabled" : "", r.origin.x, r.origin.y, r.size.width, r.size.height);
        return ++n > 4000;
    });
    CFRelease(app);
    return n > 1 ? 0 : 1;
}

static int press(pid_t pid, NSString *label) {
    AXUIElementRef app = AXUIElementCreateApplication(pid);
    __block int code = 1;
    walk(app, 0, ^bool(AXUIElementRef e, int depth) {
        (void)depth;
        if (![name_of(e) isEqualToString:label]) return false;
        CFArrayRef actions = NULL;
        bool can = AXUIElementCopyActionNames(e, &actions) == kAXErrorSuccess && [(__bridge NSArray *)actions containsObject:(__bridge NSString *)kAXPressAction];
        if (actions) CFRelease(actions);
        if (can) code = AXUIElementPerformAction(e, kAXPressAction) == kAXErrorSuccess ? 0 : 3;
        return can;
    });
    CFRelease(app);
    if (code) fprintf(stderr, "hand: %s \"%s\"\n", code == 1 ? "nothing can be pressed that is called" : "the app refused to press", label.UTF8String);
    return code;
}

static int window(pid_t pid, NSString *what) {
    AXUIElementRef app = AXUIElementCreateApplication(pid);
    id w = [attribute(app, kAXWindowsAttribute) firstObject];
    AXError r = kAXErrorNoValue;
    if (w) {
        AXUIElementRef e = (__bridge AXUIElementRef)w;
        if ([what isEqualToString:@"minimise"]) r = AXUIElementSetAttributeValue(e, kAXMinimizedAttribute, kCFBooleanTrue);
        else if ([what isEqualToString:@"restore"]) r = AXUIElementSetAttributeValue(e, kAXMinimizedAttribute, kCFBooleanFalse);
        else if ([what isEqualToString:@"fullscreen"]) r = AXUIElementSetAttributeValue(e, CFSTR("AXFullScreen"), kCFBooleanTrue);
        else if ([what isEqualToString:@"window"]) r = AXUIElementSetAttributeValue(e, CFSTR("AXFullScreen"), kCFBooleanFalse);
        else if ([what isEqualToString:@"front"]) {
            (void)AXUIElementSetAttributeValue(app, kAXFrontmostAttribute, kCFBooleanTrue);
            r = AXUIElementPerformAction(e, kAXRaiseAction);
        } else if ([what isEqualToString:@"close"]) {
            id b = attribute(e, kAXCloseButtonAttribute);
            r = b ? AXUIElementPerformAction((__bridge AXUIElementRef)b, kAXPressAction) : kAXErrorNoValue;
        }
    }
    CFRelease(app);
    if (r != kAXErrorSuccess) fprintf(stderr, "hand: %s failed (%d)\n", what.UTF8String, r);
    return r == kAXErrorSuccess ? 0 : 1;
}

int main(int argc, char **argv) {
    @autoreleasepool {
        int vm = 0;
        size_t size = sizeof(vm);
        if (sysctlbyname("kern.hv_vmm_present", &vm, &size, NULL, 0) != 0 || vm != 1) { fprintf(stderr, "hand: only in the VM\n"); return 64; }
        if (argc < 2) return 2;
        NSMutableArray<NSString *> *a = [NSMutableArray array];
        for (int i = 2; i < argc; i++) [a addObject:@(argv[i])];
        NSString *cmd = @(argv[1]);
        // `holding=Cmd+Shift` may come last with click, drag and scroll.
        if ([a.lastObject hasPrefix:@"holding="] && ([cmd isEqualToString:@"click"] || [cmd isEqualToString:@"drag"] || [cmd isEqualToString:@"scroll"])) {
            if (!modifiers([[a.lastObject substringFromIndex:8] componentsSeparatedByString:@"+"], &g_held)) return 2;
            [a removeLastObject];
        }
        CGPoint p = a.count > 1 ? CGPointMake(a[0].doubleValue, a[1].doubleValue) : CGPointZero;
        if ([cmd isEqualToString:@"windows"]) return windows(a.count ? a[0].intValue : 0);
        if ([cmd isEqualToString:@"tree"] && a.count) return tree(a[0].intValue);
        if (!AXIsProcessTrusted()) { fprintf(stderr, "hand: it may not send events here\n"); return 77; }
        if ([cmd isEqualToString:@"click"] && a.count > 1) {
            bool right = a.count > 2 && [a[2] isEqualToString:@"right"];
            int times = a.count > 2 && [a[2] isEqualToString:@"double"] ? 2 : 1;
            look_before(p);
            mouse(kCGEventMouseMoved, p, kCGMouseButtonLeft, 0);
            nap(0.05);
            for (int i = 1; i <= times; i++) {
                mouse(right ? kCGEventRightMouseDown : kCGEventLeftMouseDown, p, right ? kCGMouseButtonRight : kCGMouseButtonLeft, i);
                mouse(right ? kCGEventRightMouseUp : kCGEventLeftMouseUp, p, right ? kCGMouseButtonRight : kCGMouseButtonLeft, i);
            }
        } else if ([cmd isEqualToString:@"drag"] && a.count > 3) {
            CGPoint to = CGPointMake(a[2].doubleValue, a[3].doubleValue);
            mouse(kCGEventMouseMoved, p, kCGMouseButtonLeft, 0);
            mouse(kCGEventLeftMouseDown, p, kCGMouseButtonLeft, 1);
            int steps = a.count > 4 ? MAX(3, (int)(a[4].doubleValue * 50)) : 20; // One takes 20 ms.
            for (int i = 1; i <= steps; i++) mouse(kCGEventLeftMouseDragged, CGPointMake(p.x + (to.x - p.x) * i / steps, p.y + (to.y - p.y) * i / steps), kCGMouseButtonLeft, 1);
            mouse(kCGEventLeftMouseUp, to, kCGMouseButtonLeft, 1);
        } else if ([cmd isEqualToString:@"scroll"] && a.count > 2) {
            mouse(kCGEventMouseMoved, p, kCGMouseButtonLeft, 0);
            for (int left = a[2].intValue; left != 0;) {
                int step = MAX(-40, MIN(40, left));
                CGEventRef e = CGEventCreateScrollWheelEvent(NULL, kCGScrollEventUnitPixel, 1, -step);
                CGEventSetFlags(e, g_held);
                post(e);
                CFRelease(e);
                nap(0.01);
                left -= step;
            }
        } else if ([cmd isEqualToString:@"key"] && a.count) {
            int code = key(a[0]);
            wait_taken();
            return code;
        }
        else if ([cmd isEqualToString:@"type"] && a.count) type(a[0], a.count > 1 && [a[1] isEqualToString:@"fast"]);
        else if ([cmd isEqualToString:@"burst"] && a.count > 2) {
            g_hold = 0;
            type(a[0], true);
            int code = key(a[1]);
            type(a[2], true);
            wait_taken();
            return code;
        } else if ([cmd isEqualToString:@"press"] && a.count > 1) return press(a[0].intValue, a[1]);
        else if ([cmd isEqualToString:@"window"] && a.count > 1) return window(a[0].intValue, a[1]);
        else { fprintf(stderr, "hand: what?\n"); return 2; }
        wait_taken();
        return 0;
    }
}
