// What the app asks of the Mac beside its window: its look, the clipboard, Finder, file dialogs,
// the question before quitting, and notifications. Any thread but the window's may call these;
// those that ask the user wait for the answer while the window goes on.

#import <AVFoundation/AVFoundation.h>
#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <UserNotifications/UserNotifications.h>
#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <stdatomic.h>
#include <stdint.h>
#include <string.h>
#include <unistd.h>

static NSString *text(const uint8_t *p, uint64_t n) {
    if (n == 0) return @"";
    return [[NSString alloc] initWithBytes:p length:(NSUInteger)n encoding:NSUTF8StringEncoding] ?: @"";
}

// The app's main window: where sheets go. Main thread only.
static NSWindow *front_window(void) {
    NSWindow *w = NSApp.mainWindow ?: NSApp.keyWindow;
    if (w != nil && w.visible) return w;
    for (NSWindow *other in NSApp.orderedWindows) {
        if (other.visible && !other.miniaturized && (other.styleMask & NSWindowStyleMaskTitled)) return other;
    }
    return nil;
}

// Bit 0: the Mac is dark. Bit 1: it asks for less motion.
uint32_t nova_desk_look(void) {
    @autoreleasepool {
        CFPreferencesAppSynchronize(kCFPreferencesAnyApplication);
        NSString *style = CFBridgingRelease(CFPreferencesCopyAppValue(CFSTR("AppleInterfaceStyle"), kCFPreferencesAnyApplication));
        uint32_t look = 0;
        if ([style isKindOfClass:NSString.class] && [style.lowercaseString containsString:@"dark"]) look |= 1;
        if (NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion) look |= 2;
        return look;
    }
}

// The version of macOS: the major one in the upper half, the minor one in the lower.
uint32_t nova_desk_macos_version(void) {
    @autoreleasepool {
        NSOperatingSystemVersion v = NSProcessInfo.processInfo.operatingSystemVersion;
        return (uint32_t)v.majorVersion << 16 | ((uint32_t)v.minorVersion & 0xffff);
    }
}

void nova_desk_copy(const uint8_t *p, uint64_t n) {
    @autoreleasepool {
        NSString *s = text(p, n);
        dispatch_async(dispatch_get_main_queue(), ^{
            NSPasteboard *board = NSPasteboard.generalPasteboard;
            [board clearContents];
            [board setString:s forType:NSPasteboardTypeString];
        });
    }
}

// Opens a URL, or with `is_path` a file, in the app that is for it. 0 when nothing opens it.
uint32_t nova_desk_open(const uint8_t *p, uint64_t n, uint32_t is_path) {
    @autoreleasepool {
        NSString *s = text(p, n);
        NSURL *url = is_path ? [NSURL fileURLWithPath:s] : [NSURL URLWithString:s];
        return url != nil && [NSWorkspace.sharedWorkspace openURL:url] ? 1 : 0;
    }
}

void nova_desk_reveal(const uint8_t *p, uint64_t n) {
    @autoreleasepool {
        NSURL *url = [NSURL fileURLWithPath:text(p, n)];
        dispatch_async(dispatch_get_main_queue(), ^{ [NSWorkspace.sharedWorkspace activateFileViewerSelectingURLs:@[url]]; });
    }
}

// The height of the screen with the menu bar, for turning places measured from the bottom around.
double nova_desk_screen_height(void) {
    @autoreleasepool { return NSScreen.screens.count > 0 ? NSScreen.screens[0].frame.size.height : 0; }
}

// The room for windows, without the menu bar and the Dock, on the screen that holds a point, measured from the top
// left as saved places are, or on the main one: the width in the upper half, the height in the lower. 0 without a
// screen.
uint64_t nova_desk_screen_room(double x, double y) {
    @autoreleasepool {
        if (NSScreen.screens.count == 0) return 0;
        NSScreen *on = NSScreen.mainScreen ?: NSScreen.screens[0];
        NSPoint at = NSMakePoint(x, NSScreen.screens[0].frame.size.height - y);
        for (NSScreen *s in NSScreen.screens) if (NSPointInRect(at, s.frame)) on = s;
        NSSize room = on.visibleFrame.size;
        return (uint64_t)room.width << 32 | (uint64_t)room.height;
    }
}

// Asks for a file, or with bit 0 of `kind` a folder, with bit 1 several files, with bit 2 an image.
// The paths go to `out`, with a NUL between them; 0 when the user cancels.
uint64_t nova_desk_pick(const uint8_t *title_p, uint64_t title_n, const uint8_t *button_p, uint64_t button_n, uint32_t kind, uint8_t *out, uint64_t cap) {
    @autoreleasepool {
        if (NSApp == nil || NSThread.isMainThread) return 0;
        NSString *title = text(title_p, title_n), *button = text(button_p, button_n);
        bool folder = (kind & 1) != 0;
        dispatch_semaphore_t done = dispatch_semaphore_create(0);
        NSMutableData *paths = [NSMutableData data];
        dispatch_async(dispatch_get_main_queue(), ^{
            NSOpenPanel *panel = [NSOpenPanel openPanel];
            panel.title = title;
            // A sheet has no title bar.
            panel.message = title;
            panel.prompt = button;
            panel.canChooseDirectories = folder;
            panel.canChooseFiles = !folder;
            panel.canCreateDirectories = folder;
            panel.allowsMultipleSelection = (kind & 2) != 0;
            if (kind & 4) panel.allowedContentTypes = @[UTTypeImage];
            void (^chosen)(NSModalResponse) = ^(NSModalResponse r) {
                if (r == NSModalResponseOK) {
                    for (NSURL *url in panel.URLs) {
                        if (url.path == nil) continue;
                        if (paths.length > 0) [paths appendBytes:"" length:1];
                        [paths appendData:[url.path dataUsingEncoding:NSUTF8StringEncoding]];
                    }
                }
                dispatch_semaphore_signal(done);
            };
            NSWindow *window = front_window();
            if (window != nil) [panel beginSheetModalForWindow:window completionHandler:chosen];
            else [panel beginWithCompletionHandler:chosen];
        });
        dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
        if (paths.length > cap) return 0;
        memcpy(out, paths.bytes, paths.length);
        return paths.length;
    }
}

// What is on the clipboard: `kind` 0 the text, 1 the copied files with a NUL between them, 2 an image as
// PNG. Returns its size, and copies it when `cap` has room for it.
uint64_t nova_desk_pasted(uint32_t kind, uint8_t *out, uint64_t cap) {
    @autoreleasepool {
        __block NSData *found = nil;
        void (^look)(void) = ^{
            NSPasteboard *board = NSPasteboard.generalPasteboard;
            if (kind == 0) {
                found = [[board stringForType:NSPasteboardTypeString] dataUsingEncoding:NSUTF8StringEncoding];
            } else if (kind == 1) {
                NSMutableData *paths = [NSMutableData data];
                for (NSURL *url in [board readObjectsForClasses:@[NSURL.class] options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}]) {
                    if (url.path == nil) continue;
                    if (paths.length > 0) [paths appendBytes:"" length:1];
                    [paths appendData:[url.path dataUsingEncoding:NSUTF8StringEncoding]];
                }
                found = paths;
            } else {
                found = [board dataForType:NSPasteboardTypePNG];
                NSData *tiff = found == nil ? [board dataForType:NSPasteboardTypeTIFF] : nil;
                if (tiff != nil) found = [[NSBitmapImageRep imageRepWithData:tiff] representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
            }
        };
        if (NSThread.isMainThread || NSApp == nil) look();
        else dispatch_sync(dispatch_get_main_queue(), look);
        if (found.length <= cap && found.length > 0) memcpy(out, found.bytes, found.length);
        return found.length;
    }
}

// --- Permissions. Looking at one never asks the user. ---

enum { UNKNOWN, NOT_DETERMINED, DENIED, RESTRICTED, GRANTED };

// Since macOS 27.3 a check without a target can succeed for access to a single app.
static bool controls_the_mac(void) {
    NSOperatingSystemVersion since = {27, 3, 0};
    if (![NSProcessInfo.processInfo isOperatingSystemAtLeastVersion:since]) return AXIsProcessTrustedWithOptions(NULL);
    CFStringRef *target = dlsym(RTLD_DEFAULT, "kAXTrustedCheckOptionTargetBundleIdentifier"), *all = dlsym(RTLD_DEFAULT, "kAXTrustedCheckTargetAllApplications");
    if (target == NULL || all == NULL) return false;
    return AXIsProcessTrustedWithOptions((__bridge CFDictionaryRef)@{(__bridge NSString *)*target: (__bridge NSString *)*all});
}

// Tries to open a file only apps with Full Disk Access may read.
static uint32_t reads_every_file(void) {
    NSString *home = NSHomeDirectory();
    for (NSString *path in @[@"Library/Application Support/com.apple.TCC/TCC.db", @"Library/Safari"]) {
        int fd = open([home stringByAppendingPathComponent:path].fileSystemRepresentation, O_RDONLY | O_CLOEXEC);
        if (fd >= 0) {
            close(fd);
            return GRANTED;
        }
        if (errno == EPERM || errno == EACCES) return DENIED;
    }
    return UNKNOWN;
}

// `which` numbers `nova.ui.backend.Permission`: notifications, accessibility, screen recording,
// microphone, full disk access. For notifications the original knows no answer on the Mac.
uint32_t nova_desk_permission(uint32_t which) {
    @autoreleasepool {
        switch (which) {
        case 1: return controls_the_mac() ? GRANTED : DENIED;
        case 2: return CGPreflightScreenCaptureAccess() ? GRANTED : DENIED;
        case 3:
            switch ([AVCaptureDevice authorizationStatusForMediaType:AVMediaTypeAudio]) {
            case AVAuthorizationStatusNotDetermined: return NOT_DETERMINED;
            case AVAuthorizationStatusRestricted: return RESTRICTED;
            case AVAuthorizationStatusDenied: return DENIED;
            case AVAuthorizationStatusAuthorized: return GRANTED;
            }
            return UNKNOWN;
        case 4: return reads_every_file();
        default: return UNKNOWN;
        }
    }
}

// Shows a permission's page in System Settings.
void nova_desk_open_permission(uint32_t which) {
    @autoreleasepool {
        NSArray<NSString *> *anchors = @[@"", @"Privacy_Accessibility", @"Privacy_ScreenCapture", @"Privacy_Microphone", @"Privacy_AllFiles"];
        if (which >= anchors.count) return;
        NSString *url = [@"x-apple.systempreferences:com.apple.preference.security?" stringByAppendingString:anchors[which]];
        if (which == 0) url = @"x-apple.systempreferences:com.apple.Notifications-Settings.extension";
        NSOperatingSystemVersion since = {27, 3, 0};
        if (which == 4 && [NSProcessInfo.processInfo isOperatingSystemAtLeastVersion:since]) {
            // The old link no longer opens this page.
            url = @"x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension";
            if ([NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:[url stringByAppendingString:@"?Privacy_AllFiles"]]]) return;
        }
        (void)[NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:url]];
    }
}

// Asks a question with up to four buttons, whose labels are lines of `buttons`; the last one is the
// default and what Escape means, the first one is marked as destroying something. Returns the button,
// plus 16 when the box was checked.
uint32_t nova_desk_ask(const uint8_t *title_p, uint64_t title_n, const uint8_t *detail_p, uint64_t detail_n, const uint8_t *buttons_p, uint64_t buttons_n, const uint8_t *box_p, uint64_t box_n) {
    @autoreleasepool {
        NSArray<NSString *> *labels = [text(buttons_p, buttons_n) componentsSeparatedByString:@"\n"];
        uint32_t last = (uint32_t)labels.count - 1;
        if (NSApp == nil || NSThread.isMainThread) return last;
        NSString *title = text(title_p, title_n), *detail = text(detail_p, detail_n), *box = text(box_p, box_n);
        dispatch_semaphore_t done = dispatch_semaphore_create(0);
        __block uint32_t answer = last;
        dispatch_async(dispatch_get_main_queue(), ^{
            NSAlert *alert = [[NSAlert alloc] init];
            alert.alertStyle = NSAlertStyleWarning;
            alert.messageText = title;
            alert.informativeText = detail;
            for (NSString *label in labels) [alert addButtonWithTitle:label].keyEquivalent = @"";
            alert.buttons.firstObject.hasDestructiveAction = YES;
            alert.buttons.lastObject.keyEquivalent = @"\r";
            if (box.length > 0) {
                alert.showsSuppressionButton = YES;
                alert.suppressionButton.title = box;
            }
            // A button has only one key, and the last one's is Return.
            id keys = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown handler:^NSEvent *(NSEvent *e) {
                bool period = (e.modifierFlags & NSEventModifierFlagCommand) && [e.charactersIgnoringModifiers isEqualToString:@"."];
                if (e.window != alert.window || (e.keyCode != 53 && !period)) return e;
                [alert.buttons.lastObject performClick:nil];
                return nil;
            }];
            void (^chosen)(NSModalResponse) = ^(NSModalResponse r) {
                [NSEvent removeMonitor:keys];
                if (r >= NSAlertFirstButtonReturn && r <= NSAlertFirstButtonReturn + (NSInteger)last) answer = (uint32_t)(r - NSAlertFirstButtonReturn);
                if (alert.suppressionButton.state == NSControlStateValueOn) answer |= 16;
                dispatch_semaphore_signal(done);
            };
            NSWindow *window = front_window();
            [NSApp activateIgnoringOtherApps:YES];
            if (window != nil) [alert beginSheetModalForWindow:window completionHandler:chosen];
            else chosen([alert runModal]);
        });
        dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
        return answer;
    }
}

// --- The end of the session ---

static _Atomic uint32_t session_ends;

@interface NovaDeskQuit : NSObject
- (void)quit:(NSAppleEventDescriptor *)event reply:(NSAppleEventDescriptor *)reply;
@end

@implementation NovaDeskQuit
// The system, the Dock and scripts ask the app to quit with this event. At a logout, restart or
// shutdown the user has already decided, and the event says so. No answer means the app will end, where
// the window's own would stop the logout.
- (void)quit:(NSAppleEventDescriptor *)event reply:(NSAppleEventDescriptor *)reply {
    (void)reply;
    switch ([event attributeDescriptorForKeyword:kAEQuitReason].enumCodeValue ?: [event attributeDescriptorForKeyword:kAEQuitReason].typeCodeValue) {
    case kAELogOut:
    case kAEReallyLogOut:
    case kAEQuitAll:
    case kAERestart:
    case kAEShutDown:
    case kAEShowRestartDialog:
    case kAEShowShutdownDialog:
        atomic_store(&session_ends, 1);
        break;
    default: break;
    }
    [NSApp terminate:nil];
}
@end

static NovaDeskQuit *quit_events;

static void do_nothing(int s) { (void)s; }

// Quits when `s` comes, as Command Q does, with its question about runs; a second one ends the app at once. One the parent ignores
// stays ignored. The handler does nothing by itself but keep the signal from ending the app: unlike an
// ignored signal, it isn't passed on to the programs the app starts.
static void quit_at(int s) {
    static dispatch_source_t sources[2];
    static _Atomic uint32_t came;
    struct sigaction old;
    if (sigaction(s, NULL, &old) != 0 || old.sa_handler == SIG_IGN) return;
    struct sigaction mine = {.sa_handler = do_nothing, .sa_flags = SA_RESTART};
    sigaction(s, &mine, NULL);
    // Not on the main queue, so that the second one works while the window hangs.
    dispatch_source_t source = dispatch_source_create(DISPATCH_SOURCE_TYPE_SIGNAL, (uintptr_t)s, 0, dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0));
    dispatch_source_set_event_handler(source, ^{
        if (atomic_fetch_add(&came, 1) > 0) _exit(128 + s);
        dispatch_async(dispatch_get_main_queue(), ^{ [NSApp terminate:nil]; });
    });
    dispatch_resume(source);
    sources[s == SIGTERM] = source;
}

// Hears the system and signals quit the app. Call it once the window is open, as AppKit sets its own
// answer while it starts.
void nova_desk_hear_quits(void) {
    if (quit_events != nil) return;
    quit_at(SIGINT);
    quit_at(SIGTERM);
    quit_events = [[NovaDeskQuit alloc] init];
    [NSAppleEventManager.sharedAppleEventManager setEventHandler:quit_events andSelector:@selector(quit:reply:) forEventClass:kCoreEventClass andEventID:kAEQuitApplication];
}

// Whether the app is to end without asking: the Mac logs out, restarts or shuts down.
uint32_t nova_desk_session_ends(void) { return atomic_load(&session_ends); }

// Shows the main window again, also from the Dock.
void nova_desk_show(void) {
    if (!NSThread.isMainThread) return;
    for (NSWindow *w in NSApp.windows) {
        if (!(w.styleMask & NSWindowStyleMaskTitled) || w.sheetParent != nil || w.level != NSNormalWindowLevel) continue;
        if (w.miniaturized) [w deminiaturize:nil];
        [w makeKeyAndOrderFront:nil];
        break;
    }
    [NSApp activateIgnoringOtherApps:YES];
}

// --- Notifications ---

@interface NovaDeskNotifications : NSObject <UNUserNotificationCenterDelegate>
@end

@implementation NovaDeskNotifications
// They show even while the app is in front.
- (void)userNotificationCenter:(UNUserNotificationCenter *)center willPresentNotification:(UNNotification *)n withCompletionHandler:(void (^)(UNNotificationPresentationOptions))handler {
    (void)center;
    (void)n;
    handler(UNNotificationPresentationOptionSound | UNNotificationPresentationOptionList | UNNotificationPresentationOptionBanner);
}
- (void)userNotificationCenter:(UNUserNotificationCenter *)center didReceiveNotificationResponse:(UNNotificationResponse *)r withCompletionHandler:(void (^)(void))handler {
    (void)center;
    (void)r;
    handler();
}
@end

static NovaDeskNotifications *notifications;

// Whether the user can see the main window now: the app is in front, and the window is neither minimised nor
// covered as a whole, on another Space or by the lock screen. Main thread only. A program that runs without any
// window, as the tests do, says yes: what it has is all there is to see.
uint32_t nova_desk_is_seen(void) {
    bool any = false;
    for (NSWindow *w in NSApp.windows) {
        if (!(w.styleMask & NSWindowStyleMaskTitled) || w.sheetParent != nil) continue;
        any = true;
        if (NSApp.active && w.visible && !w.miniaturized && w.onActiveSpace && (w.occlusionState & NSWindowOcclusionStateVisible)) return 1;
    }
    return any ? 0 : 1;
}

static uint32_t notify(const uint8_t *title_p, uint64_t title_n, const uint8_t *sub_p, uint64_t sub_n, const uint8_t *body_p, uint64_t body_n, const uint8_t *group_p, uint64_t group_n, bool unless_seen) {
    @autoreleasepool {
        if (NSBundle.mainBundle.bundleIdentifier == nil || ![NSBundle.mainBundle.bundlePath hasSuffix:@".app"]) return 0;
        UNMutableNotificationContent *content = [[UNMutableNotificationContent alloc] init];
        content.title = text(title_p, title_n);
        content.subtitle = text(sub_p, sub_n);
        content.body = text(body_p, body_n);
        content.threadIdentifier = text(group_p, group_n);
        content.sound = UNNotificationSound.defaultSound;
        UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:NSUUID.UUID.UUIDString content:content trigger:nil];
        dispatch_async(dispatch_get_main_queue(), ^{
            if (unless_seen && nova_desk_is_seen()) return;
            UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
            if (notifications == nil) {
                notifications = [[NovaDeskNotifications alloc] init];
                center.delegate = notifications;
            }
            // The system asks the user the first time only, and drops what comes before the answer.
            [center requestAuthorizationWithOptions:UNAuthorizationOptionBadge | UNAuthorizationOptionSound | UNAuthorizationOptionAlert
                                  completionHandler:^(BOOL granted, NSError *error) {
                (void)error;
                if (granted) [center addNotificationRequest:request withCompletionHandler:nil];
            }];
        });
        return 1;
    }
}

// Shows a notification. 0 when the program isn't in an app's bundle, where the system has none.
uint32_t nova_desk_notify(const uint8_t *title_p, uint64_t title_n, const uint8_t *sub_p, uint64_t sub_n, const uint8_t *body_p, uint64_t body_n, const uint8_t *group_p, uint64_t group_n) { return notify(title_p, title_n, sub_p, sub_n, body_p, body_n, group_p, group_n, false); }

// The same, but none for what the user sees already.
uint32_t nova_desk_notify_unless_seen(const uint8_t *title_p, uint64_t title_n, const uint8_t *sub_p, uint64_t sub_n, const uint8_t *body_p, uint64_t body_n, const uint8_t *group_p, uint64_t group_n) { return notify(title_p, title_n, sub_p, sub_n, body_p, body_n, group_p, group_n, true); }
