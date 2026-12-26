// What `ui.AppHost` (app_host.blood) does on macOS: traffic lights, remembered frames, drag and drop
// regions, the menu bar, a status item, opened URLs and a single instance (Glitched Nova addition, see
// pkg/UPSTREAM.md). Included by shell_mac.m after its menus and before windows open.
//
// What the user did waits in one queue of packets, and a pipe is readable while it has some, as in
// `ui.webview`. All of it runs on the main thread.

enum {
    APP_EV_MENU = 1, APP_EV_URL, APP_EV_INSTANCE, APP_EV_ACTIVE, APP_EV_FRAME, APP_EV_FILES_OVER, APP_EV_FILES,
};

static NSMutableArray<NSData *> *g_app_events;
static int g_app_pipe[2] = { -1, -1 };
static bool g_app_heard;   // Whether the app reads them,
static double g_app_put;   // and when the last pick from a menu came.
static NSStatusItem *g_app_tray;
static NSStatusBarButton *g_app_tray_button;
static CFMessagePortRef g_app_port;

@interface UiAppCenter : NSObject
@end
static UiAppCenter *g_app_center;

static bool app_ready(void) {
    if (![NSThread isMainThread]) return false;
    if (g_app_events) return true;
    if (pipe(g_app_pipe) != 0) return false;
    for (int i = 0; i < 2; i++) {
        (void)fcntl(g_app_pipe[i], F_SETFL, O_NONBLOCK);
        (void)fcntl(g_app_pipe[i], F_SETFD, FD_CLOEXEC);
    }
    g_app_events = [NSMutableArray new];
    g_app_center = [UiAppCenter new];
    NSNotificationCenter *nc = NSNotificationCenter.defaultCenter;
    [nc addObserver:g_app_center selector:@selector(active:) name:NSApplicationDidBecomeActiveNotification object:nil];
    [nc addObserver:g_app_center selector:@selector(inactive:) name:NSApplicationDidResignActiveNotification object:nil];
    return true;
}

// u32 kind, u32 string count, u64 host, f64 numbers[6], then each string as a u32 length and bytes.
static void app_push(uint32_t kind, uint64_t host, const double num[6], NSArray<NSString *> *strings) {
    if (!app_ready()) return;
    static const double none[6] = { 0 };
    NSMutableData *d = [NSMutableData data];
    uint32_t count = (uint32_t)strings.count;
    [d appendBytes:&kind length:4];
    [d appendBytes:&count length:4];
    [d appendBytes:&host length:8];
    [d appendBytes:num ? num : none length:6 * sizeof(double)];
    for (NSString *s in strings) {
        NSData *b = [s dataUsingEncoding:NSUTF8StringEncoding allowLossyConversion:YES] ?: [NSData data];
        uint32_t n = (uint32_t)b.length;
        [d appendBytes:&n length:4];
        [d appendData:b];
    }
    if (kind == APP_EV_MENU) g_app_put = CACurrentMediaTime();
    bool wake = g_app_events.count == 0u;
    [g_app_events addObject:d];
    if (wake) (void)!write(g_app_pipe[1], "e", 1);
}

// A window's events and picks from the menus come in two queues. So that letters typed right after Command K are
// for the palette, the poll loop takes no more events until the app has read a pick, and none in the turn after:
// the app reads picks between turns, and its views change by a message at the end of the next.
static bool g_app_picked;         // One was read, and no window has been polled since.
static uint64_t g_app_pick_first; // The window polled first since, or 0,
static double g_app_pick_at;      // and when: it may be closed, or polled no more.

static bool app_pick_waits(void) {
    if (g_app_picked) return true;
    // An app that reads none for a second has stopped doing so, and still wants its keys.
    if (!g_app_heard || g_app_events.count == 0u || CACurrentMediaTime() - g_app_put > 1.0) return false;
    for (NSData *d in g_app_events) if (*(const uint32_t *)d.bytes == APP_EV_MENU) return true;
    return false;
}

// A turn begins to read the events of this window.
static void app_pick_turn(uint64_t handle) {
    if (!g_app_picked) return;
    double now = CACurrentMediaTime();
    if (g_app_pick_first == 0u) { g_app_pick_first = handle; g_app_pick_at = now; }
    else if (g_app_pick_first == handle || now - g_app_pick_at > 0.1) g_app_picked = false;
}

@implementation UiAppCenter
- (void)active:(NSNotification *)n { (void)n; app_push(APP_EV_ACTIVE, 0u, (double[6]){ 1.0 }, @[]); }
- (void)inactive:(NSNotification *)n { (void)n; app_push(APP_EV_ACTIVE, 0u, NULL, @[]); }
- (void)pick:(NSMenuItem *)item { app_push(APP_EV_MENU, 0u, NULL, @[item.representedObject ?: @""]); }
@end

@implementation UiAppDelegate (Nova)
- (void)application:(NSApplication *)app openURLs:(NSArray<NSURL *> *)urls {
    (void)app;
    for (NSURL *u in urls) app_push(APP_EV_URL, 0u, NULL, @[u.absoluteString ?: @""]);
}
@end

// ---- One window -----------------------------------------------------------------------------

typedef struct { NSRect rect; uint32_t kind, tag; bool overlay; } AppRegion;
enum { APP_REGION_DRAG = 1, APP_REGION_HOLD, APP_REGION_DROP };

typedef struct {
    bool   lights, bg, framed, zoomed, full;
    NSPoint light_at;
    float  rgb[3];
    NSRect frame;
} AppChrome;

static AppChrome g_app_chrome;
static bool g_app_chrome_set;

@interface UiAppWindow : NSObject
@property(nonatomic) uint64_t handle;
@property(nonatomic, weak) NSWindow *window;
@property(nonatomic) NSData *regions;
@property(nonatomic) BOOL hasLights, laying, again, later, takesFiles, fullOnShow;
@property(nonatomic) NSPoint lightAt;
@property(nonatomic) CGFloat gap;
@property(nonatomic) NSArray<NSView *> *watched;
@property(nonatomic) int64_t over;
@property(nonatomic) NSRect plain;
@end

@implementation UiAppWindow

// Puts the close button's top left at `lightAt` and the others after it, in a title bar with as much
// room below them as above. AppKit moves them back whenever it lays the title bar out.
- (void)placeLights {
    NSWindow *win = self.window;
    if (!self.hasLights || !win || (win.styleMask & NSWindowStyleMaskFullScreen)) return;
    NSButton *close = [win standardWindowButton:NSWindowCloseButton];
    NSButton *mini = [win standardWindowButton:NSWindowMiniaturizeButton];
    NSButton *zoom = [win standardWindowButton:NSWindowZoomButton];
    NSView *bar = close.superview, *box = bar.superview;
    if (!box || !mini || !zoom) return;
    if (self.gap == 0.0) self.gap = mini.frame.origin.x - close.frame.origin.x;
    NSArray *views = @[close, mini, zoom, box];
    if (![views isEqual:self.watched]) {
        NSNotificationCenter *nc = NSNotificationCenter.defaultCenter;
        for (NSView *v in self.watched) [nc removeObserver:self name:NSViewFrameDidChangeNotification object:v];
        self.watched = views;
        for (NSView *v in views) {
            v.postsFrameChangedNotifications = YES;
            [nc addObserver:self selector:@selector(lightsMoved:) name:NSViewFrameDidChangeNotification object:v];
        }
    }
    CGFloat size = close.frame.size.height, height = size + 2.0 * self.lightAt.y;
    NSRect at = box.frame;
    if (at.size.height != height || at.origin.y != win.frame.size.height - height) {
        at.size.height = height;
        at.origin.y = win.frame.size.height - height;
        box.frame = at;
    }
    CGFloat y = bar.isFlipped ? self.lightAt.y : height - size - self.lightAt.y;
    for (NSUInteger i = 0; i < 3; i++) {
        NSPoint p = NSMakePoint(self.lightAt.x + (CGFloat)i * self.gap, y);
        NSView *b = views[i];
        if (!NSEqualPoints(b.frame.origin, p)) [b setFrameOrigin:p];
    }
}

- (void)layLights {
    if (self.laying) { self.again = YES; return; }
    self.laying = YES;
    // Moving one can have AppKit move another back, which a few rounds settle.
    for (int i = 0; i < 4; i++) {
        self.again = NO;
        [self placeLights];
        if (!self.again) break;
    }
    self.laying = NO;
}

- (void)lightsMoved:(NSNotification *)n {
    (void)n;
    BOOL ours = self.laying;
    [self layLights];
    if (ours || self.later) return;
    self.later = YES;
    __weak UiAppWindow *weak = self;
    dispatch_async(dispatch_get_main_queue(), ^{ weak.later = NO; [weak layLights]; });
}

// Tells the frame once it has kept still, as zooming and full screen resize on the way.
- (void)moved:(NSNotification *)n {
    (void)n;
    [self layLights];
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(settled) object:nil];
    [self performSelector:@selector(settled) withObject:nil afterDelay:0.3 inModes:@[NSRunLoopCommonModes]];
}

// A window that is to fill the screen goes there in the turn after it shows: AppKit shows a hidden one
// when asked earlier.
- (void)shown {
    if (!self.fullOnShow || !self.window.visible) return;
    self.fullOnShow = NO;
    __weak UiAppWindow *weak = self;
    dispatch_async(dispatch_get_main_queue(), ^{
        NSWindow *win = weak.window;
        if (win && !(win.styleMask & NSWindowStyleMaskFullScreen)) [win toggleFullScreen:nil];
    });
}

- (void)settled {
    NSWindow *win = self.window;
    if (!win) return;
    BOOL full = (win.styleMask & NSWindowStyleMaskFullScreen) != 0, zoomed = !full && win.isZoomed;
    // The frame to come back to is the one before zooming.
    if (!full && !zoomed) self.plain = win.frame;
    NSRect f = NSIsEmptyRect(self.plain) ? win.frame : self.plain;
    double num[6] = { f.origin.x, f.origin.y, f.size.width, f.size.height, zoomed, full };
    app_push(APP_EV_FRAME, self.handle, num, @[]);
}

- (void)dealloc { [NSNotificationCenter.defaultCenter removeObserver:self]; }
@end

static UiAppWindow *app_window(MacShell *s) {
    if (!s->app && !s->headless && s->window && app_ready()) {
        UiAppWindow *a = [UiAppWindow new];
        a.handle = s->handle;
        a.window = s->window;
        a.over = -1;
        s->app = a;
        NSNotificationCenter *nc = NSNotificationCenter.defaultCenter;
        for (NSNotificationName name in @[NSWindowDidMoveNotification, NSWindowDidResizeNotification, NSWindowDidEnterFullScreenNotification, NSWindowDidExitFullScreenNotification]) {
            [nc addObserver:a selector:@selector(moved:) name:name object:s->window];
        }
    }
    return s->app;
}

static void app_apply_chrome(MacShell *s, const AppChrome *c) {
    UiAppWindow *a = app_window(s);
    NSWindow *win = s->window;
    if (!a || !win) return;
    if (c->bg) {
        NSColor *color = [NSColor colorWithSRGBRed:c->rgb[0] green:c->rgb[1] blue:c->rgb[2] alpha:1.0];
        win.backgroundColor = color;
        s->content_bg.layer.backgroundColor = color.CGColor;
    }
    if (c->framed && c->frame.size.width >= 1.0 && c->frame.size.height >= 1.0) {
        // On a screen that is gone, or was moved, the window would be out of reach.
        bool seen = false;
        for (NSScreen *sc in NSScreen.screens) {
            NSRect in = NSIntersectionRect(sc.visibleFrame, c->frame);
            if (in.size.width >= 80.0 && in.size.height >= 40.0 && NSMaxY(c->frame) <= NSMaxY(sc.visibleFrame) + 1.0) seen = true;
        }
        NSRect f = c->frame;
        f.size.width = MAX(f.size.width, win.minSize.width);
        f.size.height = MAX(f.size.height, win.minSize.height);
        [win setFrame:f display:NO];
        if (!seen) [win center];
        a.plain = win.frame;
        if (c->full) {
            a.fullOnShow = !(win.styleMask & NSWindowStyleMaskFullScreen);
            [a shown];
        } else if (c->zoomed && !win.isZoomed) {
            [win zoom:nil];
        }
    }
    a.hasLights = c->lights;
    a.lightAt = c->light_at;
    [a layLights];
}

static void app_window_shown(MacShell *s) { [s->app shown]; }

static void app_window_opened(MacShell *s) {
    if (!s->headless) dock_show();
    if (s->headless || s->is_panel || !g_app_chrome_set) return;
    app_apply_chrome(s, &g_app_chrome);
    g_app_chrome.framed = false; // It was the first window's.
}

// `v`: whether there are lights, their x and y; whether there is a background, its sRGB; whether there
// is a frame, its x, y, width and height, and whether it was zoomed (1) or filled the screen (2).
uint64_t blood_ui_set_window_chrome(uint64_t host, const float *v, uint64_t n) {
    if (!v || n != 13u || ![NSThread isMainThread]) return 0u;
    for (uint64_t i = 0; i < n; i++) if (!isfinite(v[i])) return 0u;
    AppChrome c = {
        .lights = v[0] != 0.0f, .light_at = { v[1], v[2] },
        .bg = v[3] != 0.0f, .rgb = { v[4], v[5], v[6] },
        .framed = v[7] != 0.0f, .frame = { { v[8], v[9] }, { v[10], v[11] } }, .zoomed = v[12] == 1.0f, .full = v[12] == 2.0f,
    };
    @autoreleasepool {
        if (host == 0u) {
            g_app_chrome = c;
            g_app_chrome_set = true;
            return 1u;
        }
        BORROW_SHELL(s, host);
        if (!s || s->headless || !s->window) return 0u;
        app_apply_chrome(s, &c);
        return 1u;
    }
}

// ---- Regions: where the pointer drags the window, and where files can be dropped ----------------

static bool app_owns_drag(uint64_t handle) {
    BORROW_SHELL(s, handle);
    return s && s->app && (s->app.hasLights || s->app.regions.length > 0u);
}

static void app_set_regions(MacShell *s, NSData *regions) {
    if (regions.length == 0u && !s->app) return;
    UiAppWindow *a = app_window(s);
    if (!a) return;
    a.regions = regions;
    if (a.takesFiles) return;
    const AppRegion *r = regions.bytes;
    for (NSUInteger i = 0; i < regions.length / sizeof(*r); i++) {
        if (r[i].kind != APP_REGION_DROP) continue;
        a.takesFiles = YES;
        [s->metal_view registerForDraggedTypes:@[NSPasteboardTypeFileURL]];
        break;
    }
}

// Starts moving the window for a press at a place that drags it: true when it was one. Blood hears a
// press and release there too, so menus close and fields let go; AppKit keeps the real release.
static bool app_mouse_down(uint64_t handle, NSEvent *e) {
    NSWindow *win = nil;
    {
        BORROW_SHELL(s, handle);
        if (!s || !s->app || !s->metal_view) return false;
        NSPoint pt = [s->metal_view convertPoint:e.locationInWindow fromView:nil];
        NSData *held = s->app.regions;
        const AppRegion *r = held.bytes;
        uint32_t kind = 0u;
        for (NSUInteger i = 0; i < held.length / sizeof(*r); i++) {
            // Only a control in an overlay counts, as a tab of a strip that is drawn in one.
            const bool counts = r[i].kind == APP_REGION_HOLD || (r[i].kind == APP_REGION_DRAG && !r[i].overlay);
            if (counts && NSPointInRect(pt, r[i].rect)) kind = r[i].kind;
        }
        if (kind != APP_REGION_DRAG) return false;
        win = s->window;
        double inv = s->ui_scale > 0.0f ? 1.0 / (double)s->ui_scale : 1.0;
        HostEvent ev = {
            .kind = 4u, .mods = translate_mods(e.modifierFlags),
            .a = (int32_t)lround(pt.x * inv * 16.0), .b = (int32_t)lround(pt.y * inv * 16.0), .t_ns = shell_now_ns(s),
        };
        inbox_push(s, ev);
        ev.kind = 5u;
        inbox_push(s, ev);
        s->left_drag_owner = 0u;
    }
    if (e.clickCount == 2) {
        NSString *how = [NSUserDefaults.standardUserDefaults stringForKey:@"AppleActionOnDoubleClick"];
        if ([how isEqualToString:@"Minimize"]) [win performMiniaturize:nil];
        else if (![how isEqualToString:@"None"]) [win performZoom:nil];
    } else if (e.clickCount < 2) {
        [win performWindowDragWithEvent:e];
    }
    return true;
}

// The topmost region that takes files under the pointer, or -1.
static int64_t app_drop_tag(MacShell *s, NSPoint pt) {
    NSData *held = s->app.regions;
    const AppRegion *r = held.bytes;
    bool covered = s->overlay_metal_view && !s->overlay_metal_view.isHidden
        && shell_overlay_hits_point(s->handle, pt, true, false, s->metal_view.bounds, NULL);
    int64_t tag = -1;
    for (NSUInteger i = 0; i < held.length / sizeof(*r); i++) {
        if (r[i].kind == APP_REGION_DROP && (!covered || r[i].overlay) && NSPointInRect(pt, r[i].rect)) tag = r[i].tag;
    }
    return tag;
}

static NSDragOperation app_files_over(uint64_t handle, id<NSDraggingInfo> info) {
    BORROW_SHELL(s, handle);
    if (!s || !s->app || !s->metal_view) return NSDragOperationNone;
    NSPoint pt = info ? [s->metal_view convertPoint:info.draggingLocation fromView:nil] : NSZeroPoint;
    int64_t tag = info ? app_drop_tag(s, pt) : -1;
    if (tag != s->app.over) {
        s->app.over = tag;
        app_push(APP_EV_FILES_OVER, handle, (double[6]){ (double)tag }, @[]);
    }
    return tag >= 0 ? NSDragOperationCopy : NSDragOperationNone;
}

static BOOL app_files_dropped(uint64_t handle, id<NSDraggingInfo> info) {
    BORROW_SHELL(s, handle);
    if (!s || !s->app || !s->metal_view) return NO;
    NSPoint pt = [s->metal_view convertPoint:info.draggingLocation fromView:nil];
    int64_t tag = app_drop_tag(s, pt);
    NSArray<NSURL *> *urls = [info.draggingPasteboard readObjectsForClasses:@[NSURL.class]
        options:@{ NSPasteboardURLReadingFileURLsOnlyKey: @YES }];
    NSMutableArray<NSString *> *paths = [NSMutableArray array];
    for (NSURL *u in urls) if (u.path) [paths addObject:u.path];
    s->app.over = -1;
    if (tag < 0 || paths.count == 0u) {
        app_push(APP_EV_FILES_OVER, handle, (double[6]){ -1.0 }, @[]);
        return NO;
    }
    double inv = s->ui_scale > 0.0f ? 1.0 / (double)s->ui_scale : 1.0;
    app_push(APP_EV_FILES, handle, (double[6]){ (double)tag, pt.x * inv, pt.y * inv }, paths);
    return YES;
}

@implementation UiMetalView (NovaDrop)
- (NSDragOperation)draggingEntered:(id<NSDraggingInfo>)info { return app_files_over(self.shellHandle, info); }
- (NSDragOperation)draggingUpdated:(id<NSDraggingInfo>)info { return app_files_over(self.shellHandle, info); }
- (void)draggingExited:(id<NSDraggingInfo>)info { (void)info; (void)app_files_over(self.shellHandle, nil); }
- (BOOL)performDragOperation:(id<NSDraggingInfo>)info { return app_files_dropped(self.shellHandle, info); }
@end

// ---- Menus ------------------------------------------------------------------------------------

typedef struct { const uint8_t *at; uint64_t left; bool ok; } AppPacket;

static uint32_t app_take_u32(AppPacket *p) {
    uint32_t v = 0u;
    if (!p->ok || p->left < 4u) { p->ok = false; return 0u; }
    memcpy(&v, p->at, 4u);
    p->at += 4;
    p->left -= 4u;
    return v;
}

static NSData *app_take_data(AppPacket *p) {
    uint32_t n = app_take_u32(p);
    if (!p->ok || p->left < n) { p->ok = false; return [NSData data]; }
    NSData *d = [NSData dataWithBytes:p->at length:n];
    p->at += n;
    p->left -= n;
    return d;
}

static NSString *app_take_string(AppPacket *p) {
    return [[NSString alloc] initWithData:app_take_data(p) encoding:NSUTF8StringEncoding] ?: @"";
}

// Sets `item`'s shortcut from one like `cmd+shift+t`.
static void app_set_key(NSMenuItem *item, NSString *keys) {
    if (!keys.length) return;
    NSEventModifierFlags mods = 0;
    NSArray<NSString *> *parts = [keys componentsSeparatedByString:@"+"];
    for (NSUInteger i = 0; i + 1u < parts.count; i++) {
        NSString *m = parts[i].lowercaseString;
        if ([m isEqualToString:@"cmd"]) mods |= NSEventModifierFlagCommand;
        else if ([m isEqualToString:@"shift"]) mods |= NSEventModifierFlagShift;
        else if ([m isEqualToString:@"alt"]) mods |= NSEventModifierFlagOption;
        else if ([m isEqualToString:@"ctrl"]) mods |= NSEventModifierFlagControl;
    }
    NSString *k = parts.lastObject.lowercaseString;
    static NSDictionary<NSString *, NSNumber *> *named;
    if (!named) named = @{
        @"enter": @0x0D, @"tab": @0x09, @"esc": @0x1B, @"space": @0x20, @"backspace": @0x08, @"delete": @(NSDeleteFunctionKey),
        @"up": @(NSUpArrowFunctionKey), @"down": @(NSDownArrowFunctionKey), @"left": @(NSLeftArrowFunctionKey), @"right": @(NSRightArrowFunctionKey),
        @"home": @(NSHomeFunctionKey), @"end": @(NSEndFunctionKey), @"pageup": @(NSPageUpFunctionKey), @"pagedown": @(NSPageDownFunctionKey),
    };
    if (named[k]) {
        unichar c = named[k].unsignedShortValue;
        k = [NSString stringWithCharacters:&c length:1];
    } else if (k.length > 1u && [k hasPrefix:@"f"] && [k substringFromIndex:1].intValue > 0) {
        unichar c = (unichar)(NSF1FunctionKey + [k substringFromIndex:1].intValue - 1);
        k = [NSString stringWithCharacters:&c length:1];
    } else if (mods & NSEventModifierFlagShift) {
        k = k.uppercaseString; // Matches real and synthetic events alike (see sync_close_menu_item).
    }
    item.keyEquivalent = k;
    item.keyEquivalentModifierMask = mods;
}

enum { APP_ITEM = 0, APP_SEPARATOR, APP_SUBMENU, APP_ROLE_APP, APP_ROLE_EDIT, APP_ROLE_WINDOW, APP_ROLE_FULLSCREEN };

static NSMenuItem *app_role_item(uint32_t role, NSMenu **edit) {
    NSString *name = NSBundle.mainBundle.infoDictionary[@"CFBundleName"] ?: NSProcessInfo.processInfo.processName;
    NSMenuItem *top = [NSMenuItem new];
    if (role == APP_ROLE_FULLSCREEN) {
        top.title = @"Toggle Full Screen";
        top.action = @selector(toggleFullScreen:);
        top.keyEquivalent = @"f";
        top.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagControl;
        return top;
    }
    NSMenu *m;
    if (role == APP_ROLE_APP) {
        m = [[NSMenu alloc] initWithTitle:name];
        [m addItemWithTitle:[@"About " stringByAppendingString:name] action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];
        [m addItem:NSMenuItem.separatorItem];
        NSMenuItem *services = [m addItemWithTitle:@"Services" action:nil keyEquivalent:@""];
        services.submenu = [[NSMenu alloc] initWithTitle:@"Services"];
        NSApp.servicesMenu = services.submenu;
        [m addItem:NSMenuItem.separatorItem];
        [m addItemWithTitle:[@"Hide " stringByAppendingString:name] action:@selector(hide:) keyEquivalent:@"h"];
        [m addItemWithTitle:@"Hide Others" action:@selector(hideOtherApplications:) keyEquivalent:@"h"].keyEquivalentModifierMask =
            NSEventModifierFlagCommand | NSEventModifierFlagOption;
        [m addItemWithTitle:@"Show All" action:@selector(unhideAllApplications:) keyEquivalent:@""];
        [m addItem:NSMenuItem.separatorItem];
        [m addItemWithTitle:[@"Quit " stringByAppendingString:name] action:@selector(cmdQuit:) keyEquivalent:@"q"].target = g_app_delegate;
    } else if (role == APP_ROLE_EDIT) {
        m = [[NSMenu alloc] initWithTitle:@"Edit"];
        [m addItemWithTitle:@"Undo" action:@selector(undo:) keyEquivalent:@"z"];
        [m addItemWithTitle:@"Redo" action:@selector(redo:) keyEquivalent:@"Z"];
        [m addItem:NSMenuItem.separatorItem];
        [m addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
        [m addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
        [m addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
        [m addItemWithTitle:@"Paste and Match Style" action:@selector(pasteAsPlainText:) keyEquivalent:@"v"].keyEquivalentModifierMask =
            NSEventModifierFlagCommand | NSEventModifierFlagOption | NSEventModifierFlagShift;
        [m addItemWithTitle:@"Delete" action:@selector(delete:) keyEquivalent:@""];
        [m addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
        [m addItem:NSMenuItem.separatorItem];
        NSMenuItem *speech = [m addItemWithTitle:@"Speech" action:nil keyEquivalent:@""];
        speech.submenu = [[NSMenu alloc] initWithTitle:@"Speech"];
        [speech.submenu addItemWithTitle:@"Start Speaking" action:@selector(startSpeaking:) keyEquivalent:@""];
        [speech.submenu addItemWithTitle:@"Stop Speaking" action:@selector(stopSpeaking:) keyEquivalent:@""];
        if (edit) *edit = m;
    } else {
        m = [[NSMenu alloc] initWithTitle:@"Window"];
        [m addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
        [m addItemWithTitle:@"Zoom" action:@selector(performZoom:) keyEquivalent:@""];
        [m addItem:NSMenuItem.separatorItem];
        [m addItemWithTitle:@"Bring All to Front" action:@selector(arrangeInFront:) keyEquivalent:@""];
        NSApp.windowsMenu = m;
    }
    top.title = m.title;
    top.submenu = m;
    return top;
}

// Writes the badges with a color of their own into the titles, in a column after the longest one, as
// MyGo does: the system's badge has no colors, and came with macOS 14. `badges`: an item, its text and color.
static void app_color_badges(NSMenu *m, NSArray<NSArray *> *badges) {
    if (badges.count == 0u) return;
    NSDictionary *plain = @{ NSFontAttributeName: [NSFont menuFontOfSize:0.0] };
    NSFont *digits = [NSFont monospacedDigitSystemFontOfSize:12.0 weight:NSFontWeightRegular];
    CGFloat longest = 0.0, widest = 0.0;
    for (NSMenuItem *item in m.itemArray) if (!item.separatorItem) longest = MAX(longest, [item.title sizeWithAttributes:plain].width);
    for (NSArray *b in badges) widest = MAX(widest, [b[1] sizeWithAttributes:@{ NSFontAttributeName: digits }].width);
    NSMutableParagraphStyle *column = [NSMutableParagraphStyle new];
    column.tabStops = @[[[NSTextTab alloc] initWithTextAlignment:NSTextAlignmentRight location:longest + 24.0 + widest options:@{}]];
    for (NSArray *b in badges) {
        NSMenuItem *item = b[0];
        NSString *lead = [item.title stringByAppendingString:@"\t"];
        NSMutableAttributedString *title = [[NSMutableAttributedString alloc] initWithString:[lead stringByAppendingString:b[1]] attributes:plain];
        [title addAttribute:NSParagraphStyleAttributeName value:column range:NSMakeRange(0, title.length)];
        [title addAttributes:@{ NSFontAttributeName: digits, NSBackgroundColorAttributeName: b[2], NSForegroundColorAttributeName: NSColor.whiteColor }
            range:NSMakeRange(lead.length, title.length - lead.length)];
        item.attributedTitle = title;
    }
}

// An item is its kind and flags (1 off, 2 checked), then for APP_ITEM its id, label, shortcut, badge and
// the badge's color (0xFFRRGGBB, or 0 for the system's own), for APP_SUBMENU its label and items.
static NSMenu *app_take_menu(AppPacket *p, NSString *title, int depth, NSMenu **edit) {
    NSMenu *m = [[NSMenu alloc] initWithTitle:title];
    m.autoenablesItems = NO;
    NSMutableArray<NSArray *> *colored = [NSMutableArray array];
    uint32_t n = app_take_u32(p);
    for (uint32_t i = 0; i < n && p->ok && depth < 8; i++) {
        uint32_t kind = app_take_u32(p), flags = app_take_u32(p);
        NSMenuItem *item = nil;
        if (kind == APP_SEPARATOR) {
            item = NSMenuItem.separatorItem;
        } else if (kind == APP_SUBMENU) {
            item = [NSMenuItem new];
            item.title = app_take_string(p);
            item.submenu = app_take_menu(p, item.title, depth + 1, edit);
        } else if (kind == APP_ITEM) {
            NSString *ident = app_take_string(p), *label = app_take_string(p), *keys = app_take_string(p), *badge = app_take_string(p);
            uint32_t color = app_take_u32(p);
            item = [[NSMenuItem alloc] initWithTitle:label action:@selector(pick:) keyEquivalent:@""];
            item.target = g_app_center;
            item.representedObject = ident;
            app_set_key(item, keys);
            if (badge.length && color != 0u) {
                NSColor *ink = [NSColor colorWithSRGBRed:((color >> 16) & 255u) / 255.0 green:((color >> 8) & 255u) / 255.0 blue:(color & 255u) / 255.0 alpha:1.0];
                [colored addObject:@[item, [NSString stringWithFormat:@"\u2002%@\u2002", badge], ink]];
            } else if (badge.length) {
                if (@available(macOS 14.0, *)) item.badge = [[NSMenuItemBadge alloc] initWithString:badge];
            }
        } else if (kind <= APP_ROLE_FULLSCREEN) {
            item = app_role_item(kind, edit);
        } else {
            p->ok = false;
            break;
        }
        if (flags & 1u) item.enabled = NO;
        if (flags & 2u) item.state = NSControlStateValueOn;
        [m addItem:item];
    }
    app_color_badges(m, colored);
    return m;
}

// The menu bar: one menu packet, whose items are its menus.
uint64_t blood_ui_set_app_menu(const uint8_t *packet, uint64_t len) {
    if (!app_ready() || !packet) return 0u;
    @autoreleasepool {
        ensure_app_initialized(NSProcessInfo.processInfo.processName);
        AppPacket p = { packet, len, true };
        NSMenu *edit = nil;
        NSMenu *bar = app_take_menu(&p, @"", 0, &edit);
        if (!p.ok) return 0u;
        g_edit_menu = edit;
        g_close_menu_item = nil; // The app says what closes.
        [NSApp setMainMenu:bar];
        return 1u;
    }
}

// The status item: an SF Symbol's name or a PNG, whether it is a template, a tooltip and a menu
// packet. An empty packet takes it away.
uint64_t blood_ui_set_tray(const uint8_t *packet, uint64_t len) {
    if (!app_ready()) return 0u;
    @autoreleasepool {
        if (len == 0u) {
            if (g_app_tray) [NSStatusBar.systemStatusBar removeStatusItem:g_app_tray];
            g_app_tray = nil;
            g_app_tray_button = nil;
            return 1u;
        }
        AppPacket p = { packet, len, true };
        NSString *symbol = app_take_string(&p);
        NSData *png = app_take_data(&p);
        uint32_t template = app_take_u32(&p);
        NSString *tip = app_take_string(&p);
        NSMenu *menu = app_take_menu(&p, @"", 0, NULL);
        NSImage *img = symbol.length ? [NSImage imageWithSystemSymbolName:symbol accessibilityDescription:tip] : [[NSImage alloc] initWithData:png];
        if (!p.ok || !img) return 0u;
        ensure_app_initialized(NSProcessInfo.processInfo.processName);
        if (!symbol.length && img.size.height > 0.0) img.size = NSMakeSize(18.0 * img.size.width / img.size.height, 18.0);
        img.template = template != 0u;
        if (!g_app_tray) g_app_tray = [NSStatusBar.systemStatusBar statusItemWithLength:NSVariableStatusItemLength];
        g_app_tray_button = g_app_tray.button;
        g_app_tray_button.image = img;
        g_app_tray_button.toolTip = tip;
        g_app_tray.menu = menu;
        return 1u;
    }
}

// ---- The app ----------------------------------------------------------------------------------

static CFDataRef app_port_heard(CFMessagePortRef port, SInt32 id_, CFDataRef data, void *info) {
    (void)port; (void)id_; (void)info;
    NSData *d = (__bridge NSData *)data;
    AppPacket p = { d.bytes, d.length, true };
    NSMutableArray *args = [NSMutableArray array];
    uint32_t n = app_take_u32(&p);
    for (uint32_t i = 0; i < n && p.ok; i++) [args addObject:app_take_string(&p)];
    if (p.ok) app_push(APP_EV_INSTANCE, 0u, NULL, args);
    return NULL;
}

// 1 when this process now holds `name`. 0 when another does, which hears `args`: a packet of a count
// and strings.
uint64_t blood_ui_first_instance(const uint8_t *name, uint64_t name_len, const uint8_t *args, uint64_t args_len) {
    if (!app_ready() || !name_len) return 0u;
    @autoreleasepool {
        if (g_app_port) return 1u;
        NSString *key = [[NSString alloc] initWithBytes:name length:name_len encoding:NSUTF8StringEncoding];
        if (!key) return 0u;
        CFMessagePortRef mine = CFMessagePortCreateLocal(NULL, (__bridge CFStringRef)key, app_port_heard, NULL, NULL);
        if (mine) {
            CFRunLoopSourceRef src = CFMessagePortCreateRunLoopSource(NULL, mine, 0);
            if (src) {
                CFRunLoopAddSource(CFRunLoopGetMain(), src, kCFRunLoopCommonModes);
                CFRelease(src);
            }
            g_app_port = mine;
            return 1u;
        }
        CFMessagePortRef other = CFMessagePortCreateRemote(NULL, (__bridge CFStringRef)key);
        if (other) {
            NSData *d = [NSData dataWithBytes:args length:args_len];
            (void)CFMessagePortSendRequest(other, 0, (__bridge CFDataRef)d, 2.0, 0.0, NULL, NULL);
            CFRelease(other);
        }
        return 0u;
    }
}

uint64_t blood_ui_always_show_bars(void) {
    @autoreleasepool { return NSScroller.preferredScrollerStyle == NSScrollerStyleLegacy ? 1u : 0u; }
}

uint64_t blood_ui_activate_app(void) {
    if (![NSThread isMainThread] || !NSApp) return 0u;
    [NSApp activateIgnoringOtherApps:YES];
    return 1u;
}

int32_t blood_ui_app_event_fd(void) {
    if (!app_ready()) return -1;
    g_app_heard = true;
    return g_app_pipe[0];
}

uint64_t blood_ui_app_event_next(uint8_t *out, uint64_t cap) {
    if (!app_ready()) return 0u;
    NSData *d = g_app_events.firstObject;
    if (d && d.length <= cap) {
        [d getBytes:out length:d.length];
        if (*(const uint32_t *)d.bytes == APP_EV_MENU) { g_app_picked = true; g_app_pick_first = 0u; }
        [g_app_events removeObjectAtIndex:0];
    }
    if (g_app_events.count == 0u) {
        uint8_t sink[64];
        while (read(g_app_pipe[0], sink, sizeof(sink)) > 0) {}
    }
    return d.length;
}
