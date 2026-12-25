// The driven app's socket, and stand-ins for everything the app asks of the user's Mac: it never comes to
// the front, has no Dock icon or status item, makes no sound, shows no panel, alert or notification, opens
// nothing, takes no shortcut, and has a clipboard of its own. What was asked is written to `asked.jsonl`
// in the run's folder. The app's own code runs unchanged up to the system's functions.
//
// A question is a line; so is its answer. `ev KIND MODS A B` goes into the window's queue as if the system
// had sent it. `menu MODS CHAR` is a shortcut of the menu bar, which gets every key with Cmd before the window
// does; it answers whether an item took it. `pick PATH\x1fPATH` and `reply BUTTON` say what the next file panel and alert answer;
// a button's number plus 16 also checks the alert's box.

#import <AppKit/AppKit.h>
#import <AudioToolbox/AudioToolbox.h>
#import <Carbon/Carbon.h>
#import <UserNotifications/UserNotifications.h>
#import <objc/runtime.h>
#include <pthread.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/un.h>
#include <unistd.h>

uint64_t blood_ui_post_event(uint64_t host, uint64_t kind, uint64_t mods, int64_t a, int64_t b);
uint64_t blood_ui_read_pixels(uint64_t host, uint8_t *dst, uint64_t cap);

static NSString *run_dir, *socket_path;
static NSFileHandle *asked;
static pthread_mutex_t mu = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t answered = PTHREAD_COND_INITIALIZER;
static NSData *pending, *reply_text;
static uint64_t window_host;
static NSMutableArray<NSArray<NSString *> *> *picks;
static NSMutableArray<NSNumber *> *replies;

static void note(NSString *what, NSDictionary *details) {
    NSMutableDictionary *d = [details mutableCopy] ?: [NSMutableDictionary dictionary];
    d[@"asked"] = what;
    NSMutableData *line = [[NSJSONSerialization dataWithJSONObject:d options:NSJSONWritingSortedKeys error:nil] mutableCopy];
    [line appendBytes:"\n" length:1];
    @synchronized (asked) { [asked writeData:line]; }
}

// --- Stand-ins ---

// The linker takes these before the system's, as they are in the program itself.
OSStatus AudioQueueNewOutput(const AudioStreamBasicDescription *f, AudioQueueOutputCallback cb, void *user, CFRunLoopRef loop, CFStringRef mode, UInt32 flags, AudioQueueRef *out) {
    (void)cb; (void)user; (void)loop; (void)mode; (void)flags;
    if (out) *out = NULL;
    note(@"sound", @{ @"rate": @(f ? f->mSampleRate : 0) });
    return -1;
}
OSStatus RegisterEventHotKey(UInt32 code, UInt32 mods, EventHotKeyID hk, EventTargetRef target, OptionBits options, EventHotKeyRef *out) {
    (void)hk; (void)target; (void)options;
    if (out) *out = NULL;
    note(@"hotkey", @{ @"code": @(code), @"mods": @(mods) });
    return -1;
}

@interface NovaDrivePanel : NSObject
@property(copy) NSString *title, *message, *prompt;
@property BOOL canChooseDirectories, canChooseFiles, canCreateDirectories, allowsMultipleSelection;
@property(copy) NSArray *allowedContentTypes, *URLs;
@end
@implementation NovaDrivePanel
- (void)beginWithCompletionHandler:(void (^)(NSModalResponse))chosen {
    NSArray<NSString *> *paths = nil;
    @synchronized (picks) {
        if (picks.count > 0) { paths = picks[0]; [picks removeObjectAtIndex:0]; }
    }
    NSMutableArray *urls = [NSMutableArray array];
    for (NSString *p in paths) [urls addObject:[NSURL fileURLWithPath:p]];
    self.URLs = urls;
    note(@"pick", @{ @"title": self.title ?: @"", @"folder": @(self.canChooseDirectories), @"several": @(self.allowsMultipleSelection), @"answer": paths ?: @[] });
    dispatch_async(dispatch_get_main_queue(), ^{ chosen(urls.count > 0 ? NSModalResponseOK : NSModalResponseCancel); });
}
- (void)beginSheetModalForWindow:(NSWindow *)w completionHandler:(void (^)(NSModalResponse))chosen { (void)w; [self beginWithCompletionHandler:chosen]; }
@end

@interface NovaDriveNotifications : NSObject
@property(weak) id delegate;
@end
@implementation NovaDriveNotifications
- (void)requestAuthorizationWithOptions:(UNAuthorizationOptions)o completionHandler:(void (^)(BOOL, NSError *))done { (void)o; done(YES, nil); }
- (void)addNotificationRequest:(UNNotificationRequest *)r withCompletionHandler:(void (^)(NSError *))done {
    note(@"notification", @{ @"title": r.content.title, @"subtitle": r.content.subtitle, @"body": r.content.body, @"group": r.content.threadIdentifier });
    if (done) done(nil);
}
@end

static void stand_in(Class c, SEL s, bool of_class, id block) {
    Method m = of_class ? class_getClassMethod(c, s) : class_getInstanceMethod(c, s);
    if (m == NULL) { fprintf(stderr, "nova.driven: the system has no %s\n", sel_getName(s)); _exit(70); }
    Class owner = of_class ? object_getClass(c) : c;
    IMP imp = imp_implementationWithBlock(block);
    // An inherited method gets one of its own, so the parent class keeps its behaviour.
    if (!class_addMethod(owner, s, imp, method_getTypeEncoding(m))) method_setImplementation(m, imp);
}

static NSModalResponse answer_alert(NSAlert *a) {
    NSInteger n = (NSInteger)a.buttons.count - 1;
    @synchronized (replies) {
        if (replies.count > 0) { n = replies[0].integerValue; [replies removeObjectAtIndex:0]; }
    }
    if (n >= 16) { n -= 16; a.suppressionButton.state = NSControlStateValueOn; }
    NSMutableArray *labels = [NSMutableArray array];
    for (NSButton *b in a.buttons) [labels addObject:b.title];
    note(@"alert", @{ @"title": a.messageText ?: @"", @"detail": a.informativeText ?: @"", @"buttons": labels, @"answer": @(n) });
    return NSAlertFirstButtonReturn + n;
}

static void stand_in_for_the_mac(void) {
    static NSPasteboard *board;
    board = [NSPasteboard pasteboardWithName:[NSString stringWithFormat:@"nova-driven-%d", getpid()]];
    [board clearContents];
    stand_in(NSPasteboard.class, @selector(generalPasteboard), true, ^NSPasteboard *(id me) { (void)me; return board; });
    // The app would get a Dock icon, and could take the keyboard.
    static IMP policy;
    policy = class_getMethodImplementation(NSApplication.class, @selector(setActivationPolicy:));
    stand_in(NSApplication.class, @selector(setActivationPolicy:), false, ^BOOL(NSApplication *me, NSApplicationActivationPolicy p) {
        note(@"dock", @{ @"policy": @(p) });
        return ((BOOL (*)(id, SEL, NSApplicationActivationPolicy))policy)(me, @selector(setActivationPolicy:), NSApplicationActivationPolicyProhibited);
    });
    stand_in(NSApplication.class, @selector(activateIgnoringOtherApps:), false, ^(id me, BOOL y) { (void)me; (void)y; note(@"activate", @{}); });
    stand_in(NSApplication.class, @selector(activate), false, ^(id me) { (void)me; note(@"activate", @{}); });
    stand_in(NSApplication.class, @selector(requestUserAttention:), false, ^NSInteger(id me, NSRequestUserAttentionType t) { (void)me; (void)t; note(@"attention", @{}); return 0; });
    stand_in(NSRunningApplication.class, @selector(activateWithOptions:), false, ^BOOL(id me, NSUInteger o) { (void)me; (void)o; note(@"activate other", @{}); return NO; });
    stand_in(NSStatusBar.class, @selector(statusItemWithLength:), false, ^NSStatusItem *(id me, CGFloat w) { (void)me; (void)w; note(@"status item", @{}); return nil; });
    stand_in(NSOpenPanel.class, @selector(openPanel), true, ^id(id me) { (void)me; return [NovaDrivePanel new]; });
    stand_in(NSSavePanel.class, @selector(savePanel), true, ^id(id me) { (void)me; return [NovaDrivePanel new]; });
    stand_in(NSAlert.class, @selector(runModal), false, ^NSModalResponse(NSAlert *a) { return answer_alert(a); });
    stand_in(NSAlert.class, @selector(beginSheetModalForWindow:completionHandler:), false, ^(NSAlert *a, NSWindow *w, void (^done)(NSModalResponse)) { (void)w; done(answer_alert(a)); });
    stand_in(NSWorkspace.class, @selector(openURL:), false, ^BOOL(id me, NSURL *u) { (void)me; note(@"open", @{ @"url": u.absoluteString ?: @"" }); return YES; });
    stand_in(NSWorkspace.class, @selector(activateFileViewerSelectingURLs:), false, ^(id me, NSArray<NSURL *> *us) { (void)me; note(@"reveal", @{ @"url": us.firstObject.absoluteString ?: @"" }); });
    stand_in(NSWorkspace.class, @selector(openURL:configuration:completionHandler:), false, ^(id me, NSURL *u, id c, void (^done)(id, NSError *)) {
        (void)me; (void)c;
        note(@"open", @{ @"url": u.absoluteString ?: @"" });
        if (done) done(nil, nil);
    });
    stand_in(NSWorkspace.class, @selector(openURLs:withApplicationAtURL:configuration:completionHandler:), false, ^(id me, NSArray<NSURL *> *us, NSURL *app, id c, void (^done)(id, NSError *)) {
        (void)me; (void)c;
        note(@"open", @{ @"url": us.firstObject.absoluteString ?: @"", @"with": app.path ?: @"" });
        if (done) done(nil, nil);
    });
    // Off screen there is no window of the system's at all (`blood_ui_open_*` returns before it makes one). If
    // that ever changes, none is shown, and `nova_drive_turn` ends the program.
    for (NSString *name in @[@"makeKeyAndOrderFront:", @"orderFront:", @"toggleFullScreen:", @"deminiaturize:", @"miniaturize:"])
        stand_in(NSWindow.class, NSSelectorFromString(name), false, ^(id me, id sender) { (void)me; (void)sender; note(@"window", @{ @"by": name }); });
    stand_in(NSWindow.class, @selector(orderFrontRegardless), false, ^(id me) { (void)me; note(@"window", @{ @"by": @"orderFrontRegardless" }); });
    for (NSString *name in @[@"hide:", @"unhide:", @"hideOtherApplications:", @"unhideAllApplications:", @"orderFrontStandardAboutPanel:"])
        stand_in(NSApplication.class, NSSelectorFromString(name), false, ^(id me, id sender) { (void)me; (void)sender; note(@"window", @{ @"by": name }); });
    for (NSString *name in @[@"hide", @"unhide"])
        stand_in(NSRunningApplication.class, NSSelectorFromString(name), false, ^BOOL(id me) { (void)me; note(@"window", @{ @"by": name }); return NO; });
    // The system has notifications only for a program in an app's bundle, which this one isn't.
    static NovaDriveNotifications *center;
    center = [NovaDriveNotifications new];
    stand_in(UNUserNotificationCenter.class, @selector(currentNotificationCenter), true, ^id(id me) { (void)me; return center; });
    static IMP path;
    path = class_getMethodImplementation(NSBundle.class, @selector(bundlePath));
    stand_in(NSBundle.class, @selector(bundlePath), false, ^NSString *(NSBundle *me) {
        if (me == NSBundle.mainBundle) return [run_dir stringByAppendingPathComponent:@"Driven.app"];
        return ((NSString * (*)(id, SEL)) path)(me, @selector(bundlePath));
    });
    static IMP name;
    name = class_getMethodImplementation(NSBundle.class, @selector(bundleIdentifier));
    stand_in(NSBundle.class, @selector(bundleIdentifier), false, ^NSString *(NSBundle *me) {
        if (me == NSBundle.mainBundle) return @"test.nova.driven";
        return ((NSString * (*)(id, SEL)) name)(me, @selector(bundleIdentifier));
    });
}

// --- The socket ---

static void remove_socket(void) { unlink(socket_path.fileSystemRepresentation); }

// Asks the window's thread, and waits for its answer.
static NSData *ask_window(NSData *q) {
    pthread_mutex_lock(&mu);
    pending = q;
    reply_text = nil;
    CFRunLoopWakeUp(CFRunLoopGetMain());
    struct timespec until;
    clock_gettime(CLOCK_REALTIME, &until);
    until.tv_sec += 20;
    int r = 0;
    while (reply_text == nil && r == 0) r = pthread_cond_timedwait(&answered, &mu, &until);
    NSData *a = reply_text;
    pending = nil;
    pthread_mutex_unlock(&mu);
    return a ?: [@"{\"ok\":false,\"error\":\"the window's thread did not answer for 20 s\"}" dataUsingEncoding:NSUTF8StringEncoding];
}

void nova_drive_answer(const uint8_t *p, size_t n);

// The system has one queue for letters and shortcuts, and its poll loop keeps what follows a pick from the menu
// bar until the app has read it (`app_pick_waits` in pkg/ui/mac/app_mac.inc). Events posted here pass that by, so
// they wait here: a shortcut for the letters before it, and the letters after it for the app to show what it did.
static uint64_t turns, held_until;
static uint64_t read_by; // The turn in which the app has surely read the last event: what is asked after it waits for that.
static void wait_for_turn(uint64_t turn) {
    for (int i = 0; i < 2000 && __atomic_load_n(&turns, __ATOMIC_ACQUIRE) < turn; i++) usleep(500);
}

static NSData *handle(NSData *line) {
    static NSString *const OK = @"{\"ok\":true}";
    NSString *q = [[NSString alloc] initWithData:line encoding:NSUTF8StringEncoding] ?: @"";
    if ([q hasPrefix:@"ev "]) {
        long long kind = 0, mods = 0, a = 0, b = 0;
        wait_for_turn(held_until);
        bool sent = sscanf(q.UTF8String, "ev %lld %lld %lld %lld", &kind, &mods, &a, &b) == 4
            && blood_ui_post_event(__atomic_load_n(&window_host, __ATOMIC_ACQUIRE), (uint64_t)kind, (uint64_t)mods, a, b) == 1;
        if (sent) read_by = __atomic_load_n(&turns, __ATOMIC_ACQUIRE) + 3;
        return [sent ? OK : @"{\"ok\":false,\"error\":\"the window took no event\"}" dataUsingEncoding:NSUTF8StringEncoding];
    }
    if ([q hasPrefix:@"menu "]) {
        unsigned mods = 0;
        int at = 0;
        __block BOOL took = NO;
        if (sscanf(q.UTF8String, "menu %u %n", &mods, &at) == 1 && (NSUInteger)at < strlen(q.UTF8String)) {
            NSString *c = @(q.UTF8String + at);
            NSEventModifierFlags f = (mods & 1 ? NSEventModifierFlagCommand : 0) | (mods & 2 ? NSEventModifierFlagShift : 0) | (mods & 4 ? NSEventModifierFlagOption : 0) | (mods & 8 ? NSEventModifierFlagControl : 0);
            wait_for_turn(__atomic_load_n(&turns, __ATOMIC_ACQUIRE) + 2);
            dispatch_sync(dispatch_get_main_queue(), ^{
                NSString *typed = mods & 2 ? c.uppercaseString : c;
                NSEvent *e = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint modifierFlags:f timestamp:NSProcessInfo.processInfo.systemUptime windowNumber:0 context:nil characters:typed charactersIgnoringModifiers:typed isARepeat:NO keyCode:0];
                for (NSMenuItem *top in NSApp.mainMenu.itemArray) {
                    // The window keeps what the Edit menu has for its own fields (`menu_bar_perform_key`).
                    if (top.submenu == nil || [top.submenu.title isEqualToString:@"Edit"]) continue;
                    if ([top.submenu performKeyEquivalent:e]) { took = YES; break; }
                }
            });
            if (took) held_until = __atomic_load_n(&turns, __ATOMIC_ACQUIRE) + 4;
        }
        return [NSJSONSerialization dataWithJSONObject:@{ @"ok": @YES, @"took": @(took) } options:0 error:nil];
    }
    if ([q hasPrefix:@"pick "]) {
        NSString *rest = [q substringFromIndex:5];
        @synchronized (picks) { [picks addObject:rest.length ? [rest componentsSeparatedByString:@"\x1f"] : @[]]; }
        return [OK dataUsingEncoding:NSUTF8StringEncoding];
    }
    if ([q hasPrefix:@"reply "]) {
        @synchronized (replies) { [replies addObject:@([q substringFromIndex:6].integerValue)]; }
        return [OK dataUsingEncoding:NSUTF8StringEncoding];
    }
    if ([q hasPrefix:@"copy "]) {
        NSString *s = [[q substringFromIndex:5] stringByReplacingOccurrencesOfString:@"\x1f" withString:@"\n"];
        [NSPasteboard.generalPasteboard clearContents];
        [NSPasteboard.generalPasteboard setString:s forType:NSPasteboardTypeString];
        return [OK dataUsingEncoding:NSUTF8StringEncoding];
    }
    if ([q isEqualToString:@"clipboard"]) {
        NSString *s = [NSPasteboard.generalPasteboard stringForType:NSPasteboardTypeString];
        return [NSJSONSerialization dataWithJSONObject:@{ @"ok": @YES, @"text": s ?: @"" } options:0 error:nil];
    }
    wait_for_turn(read_by);
    return ask_window(line);
}

static void *serve(void *arg) {
    int s = (int)(intptr_t)arg;
    pthread_setname_np("nova.driven socket");
    for (;;) {
        int c = accept(s, NULL, NULL);
        if (c < 0) continue;
        int on = 1;
        (void)setsockopt(c, SOL_SOCKET, SO_NOSIGPIPE, &on, sizeof(on));
        @autoreleasepool {
            NSMutableData *in = [NSMutableData data];
            uint8_t buf[4096];
            ssize_t n;
            while ((n = read(c, buf, sizeof(buf))) > 0) {
                [in appendBytes:buf length:(NSUInteger)n];
                if (in.length > 1048576) break;
                NSRange end;
                while ((end = [in rangeOfData:[NSData dataWithBytes:"\n" length:1] options:0 range:NSMakeRange(0, in.length)]).location != NSNotFound) @autoreleasepool { // the answers of a whole day would pile up in the outer one
                    NSMutableData *a = [handle([in subdataWithRange:NSMakeRange(0, end.location)]) mutableCopy];
                    [a appendBytes:"\n" length:1];
                    [in replaceBytesInRange:NSMakeRange(0, end.location + 1) withBytes:NULL length:0];
                    for (NSUInteger at = 0; at < a.length;) {
                        ssize_t w = write(c, (const uint8_t *)a.bytes + at, a.length - at);
                        if (w <= 0) break;
                        at += (NSUInteger)w;
                    }
                }
            }
        }
        close(c);
    }
    return NULL;
}

static NSString *str(const uint8_t *p, size_t n) { return [[NSString alloc] initWithBytes:p length:n encoding:NSUTF8StringEncoding] ?: @""; }

// The real path of a folder that is ours alone, or nil.
static NSString *private_dir(NSString *p) {
    char real[PATH_MAX];
    struct stat st;
    if (p.length == 0 || !p.isAbsolutePath || realpath(p.fileSystemRepresentation, real) == NULL || lstat(real, &st) != 0) return nil;
    return S_ISDIR(st.st_mode) && st.st_uid == getuid() && (st.st_mode & 077) == 0 ? @(real) : nil;
}

uint32_t nova_drive_listen(const uint8_t *run_p, size_t run_n, const uint8_t *sock_p, size_t sock_n, const uint8_t *home_p, size_t home_n, const uint8_t *data_p, size_t data_n) {
    @autoreleasepool {
        run_dir = private_dir(str(run_p, run_n));
        if (run_dir == nil) return 1;
        NSString *inside = [run_dir stringByAppendingString:@"/"];
        NSString *home = private_dir(str(home_p, home_n)), *data = private_dir(str(data_p, data_n));
        if (home == nil || ![home hasPrefix:inside]) return 2;
        if (data == nil || ![data hasPrefix:inside]) return 3;
        NSString *sock = str(sock_p, sock_n);
        if (![private_dir(sock.stringByDeletingLastPathComponent) isEqualToString:run_dir]) return 4;
        socket_path = [run_dir stringByAppendingPathComponent:sock.lastPathComponent];
        struct sockaddr_un at = { .sun_family = AF_UNIX };
        if (strlcpy(at.sun_path, socket_path.fileSystemRepresentation, sizeof(at.sun_path)) >= sizeof(at.sun_path)) return 5;
        int log = open([run_dir stringByAppendingPathComponent:@"asked.jsonl"].fileSystemRepresentation, O_WRONLY | O_CREAT | O_APPEND | O_CLOEXEC | O_NOFOLLOW, 0600);
        if (log < 0) return 6;
        asked = [[NSFileHandle alloc] initWithFileDescriptor:log closeOnDealloc:NO];
        picks = [NSMutableArray array];
        replies = [NSMutableArray array];
        stand_in_for_the_mac();
        int s = socket(AF_UNIX, SOCK_STREAM, 0);
        if (s < 0) return 7;
        (void)fcntl(s, F_SETFD, FD_CLOEXEC);
        // Never one that is there: two programs would answer for the same run.
        mode_t old = umask(0177);
        int bound = bind(s, (struct sockaddr *)&at, sizeof(at));
        (void)umask(old);
        if (bound != 0 || listen(s, 8) != 0) return 8;
        atexit(remove_socket);
        pthread_t t;
        if (pthread_create(&t, NULL, serve, (void *)(intptr_t)s) != 0) return 9;
        pthread_detach(t);
        return 0;
    }
}

// --- What wasn't drawn ---
//
// `stale` waits until the picture is at rest, has the window draw again, and compares. What a redraw changes had
// not been drawn, although nothing moved any more. Places that never rest, or start to move, don't count.
#define TILE 32u           // pixels
#define REST 0.12          // seconds without a change
#define LONGEST 0.6        // to wait for that

enum { NONE, SETTLING, DRAWING, AFTER };
static struct { uint8_t *pixels[4]; uint64_t cap; uint32_t wide, high, across, down, turns; int phase; double since, began; NSMutableData *moving; } check;

static bool take(uint64_t host, uint32_t n) {
    uint64_t size = blood_ui_read_pixels(host, NULL, 0); // width and height
    uint32_t wide = (uint32_t)(size >> 32), high = (uint32_t)size;
    uint64_t need = (uint64_t)wide * high * 4;
    if (need == 0 || (n > 0 && (wide != check.wide || high != check.high))) return false;
    if (need > check.cap) {
        for (int i = 0; i < 4; i++) { free(check.pixels[i]); check.pixels[i] = malloc(need); }
        check.cap = need;
    }
    check.wide = wide;
    check.high = high;
    check.across = (wide + TILE - 1) / TILE;
    check.down = (high + TILE - 1) / TILE;
    return check.pixels[n] != NULL && blood_ui_read_pixels(host, check.pixels[n], need) == need;
}

// Whether a tile of two pictures differs by more than a shade that rounding makes.
static bool differs(int one, int two, uint32_t tx, uint32_t ty) {
    const uint8_t *a = check.pixels[one], *b = check.pixels[two];
    for (uint32_t y = ty * TILE; y < MIN((ty + 1) * TILE, check.high); y++) {
        size_t from = ((size_t)y * check.wide + tx * TILE) * 4, n = (size_t)(MIN((tx + 1) * TILE, check.wide) - tx * TILE) * 4;
        if (memcmp(a + from, b + from, n) == 0) continue;
        for (size_t i = from; i < from + n; i++) if (abs((int)a[i] - (int)b[i]) > 12) return true;
    }
    return false;
}

// Marks the tiles in which two pictures differ, and tells whether there are any.
static bool mark(int one, int two) {
    uint8_t *m = check.moving.mutableBytes;
    bool any = false;
    for (uint32_t y = 0; y < check.down; y++) for (uint32_t x = 0; x < check.across; x++) if (differs(one, two, x, y)) { m[y * check.across + x] = 1; any = true; }
    return any;
}

static NSData *undrawn(void) {
    const uint8_t *m = check.moving.bytes;
    NSMutableArray *places = [NSMutableArray array];
    for (uint32_t y = 0; y < check.down; y++) for (uint32_t x = 0; x < check.across; x++) {
        bool near = false;
        for (uint32_t v = y ? y - 1 : 0; v <= MIN(y + 1, check.down - 1); v++) for (uint32_t u = x ? x - 1 : 0; u <= MIN(x + 1, check.across - 1); u++) near |= m[v * check.across + u];
        if (!near && differs(1, 2, x, y)) [places addObject:@[@(x * TILE / 2), @(y * TILE / 2)]];
    }
    return [NSJSONSerialization dataWithJSONObject:@{ @"ok": @YES, @"tile": @(TILE / 2), @"places": places } options:0 error:nil];
}

static NSData *failed(void) { return [@"{\"ok\":false,\"error\":\"the picture could not be read\"}" dataUsingEncoding:NSUTF8StringEncoding]; }

// One turn of it. True when the window has to draw again.
static bool step_check(uint64_t host, bool busy) {
    double now = NSProcessInfo.processInfo.systemUptime;
    NSData *a = nil;
    switch (check.phase) {
    case NONE:
        check.began = check.since = now;
        if (!take(host, 0)) { a = failed(); break; }
        check.phase = SETTLING;
        return false;
    case SETTLING:
        if (busy && now - check.began < LONGEST) { check.since = now; return false; }
        if (now - check.since < REST) return false;
        if (!take(host, 1)) { a = failed(); break; }
        check.moving = [NSMutableData dataWithLength:(size_t)check.across * check.down];
        if (mark(0, 1) && now - check.began < LONGEST) {
            uint8_t *swap = check.pixels[0];
            check.pixels[0] = check.pixels[1];
            check.pixels[1] = swap;
            check.since = now;
            return false;
        }
        check.phase = DRAWING;
        check.turns = 0;
        return true;
    case DRAWING:
        if (++check.turns < 4) return check.turns == 1; // twice, and time for the last frame to be finished
        if (!take(host, 2)) { a = failed(); break; }
        check.since = now;
        check.phase = AFTER;
        return false;
    default:
        if (now - check.since < REST) return false;
        if (!take(host, 3)) { a = failed(); break; }
        (void)mark(2, 3);
        a = undrawn();
    }
    check.phase = NONE;
    nova_drive_answer(a.bytes, a.length);
    return false;
}

static bool is_stale(NSData *q) { return q.length == 5 && memcmp(q.bytes, "stale", 5) == 0; }

static const char REDRAW[] = "redraw";
static bool redraw;

// What moves goes on with the display's refresh, which a window without a screen doesn't have. `busy`: something
// moves, or waits to be drawn.
static void tick(uint64_t host, bool busy) {
    static double last;
    double now = NSProcessInfo.processInfo.systemUptime, left = last + 1.0 / 60 - now;
    if (!busy) return;
    if (left > 0) (void)CFRunLoopRunInMode(kCFRunLoopDefaultMode, MIN(left, 0.004), true);
    if (NSProcessInfo.processInfo.systemUptime < last + 1.0 / 60) return;
    last = NSProcessInfo.processInfo.systemUptime;
    (void)blood_ui_post_event(host, 1, 0, 0, 0);
}

uint64_t nova_drive_turn(uint64_t host, uint32_t wait_ms) {
    (void)__atomic_add_fetch(&turns, 1, __ATOMIC_RELEASE);
    @autoreleasepool {
        tick(host, wait_ms == 0);
        __atomic_store_n(&window_host, host, __ATOMIC_RELEASE);
        for (NSWindow *w in NSApp.windows) {
            if (!w.visible) continue;
            fprintf(stderr, "nova.driven: a window came onto the screen (%s); ending\n", object_getClassName(w));
            remove_socket();
            _exit(71);
        }
        // Also runs what the app sent to the main queue.
        while (CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0, true) == kCFRunLoopRunHandledSource) {}
        pthread_mutex_lock(&mu);
        bool any = pending != nil && reply_text == nil;
        bool stale = any && is_stale(pending);
        pthread_mutex_unlock(&mu);
        if (stale) {
            redraw = step_check(host, wait_ms == 0);
            if (!redraw && wait_ms > 0) (void)CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0.004, true);
            return redraw ? sizeof(REDRAW) - 1 : 0;
        }
        if (!any && wait_ms > 0) (void)CFRunLoopRunInMode(kCFRunLoopDefaultMode, wait_ms / 1000.0, true);
        pthread_mutex_lock(&mu);
        uint64_t n = pending != nil && reply_text == nil && !is_stale(pending) ? pending.length : 0; // that one in the next turn
        pthread_mutex_unlock(&mu);
        return n;
    }
}

void nova_drive_question(uint8_t *out, size_t cap) {
    if (redraw) {
        memcpy(out, REDRAW, MIN(cap, sizeof(REDRAW) - 1));
        redraw = false;
        return;
    }
    pthread_mutex_lock(&mu);
    if (pending != nil) memcpy(out, pending.bytes, MIN(cap, pending.length));
    pthread_mutex_unlock(&mu);
}

void nova_drive_answer(const uint8_t *p, size_t n) {
    pthread_mutex_lock(&mu);
    reply_text = [NSData dataWithBytes:p length:n];
    pthread_cond_signal(&answered);
    pthread_mutex_unlock(&mu);
}
