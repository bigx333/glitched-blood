// `ui.webview` on macOS: WKWebViews in `View.surface` slots (see ../webview_abi.h).
//
// A view sits in a pane cut to its node's corners, in a clip cut to what its ancestors show, a
// child of the window's content view. The clip leaves the window while no frame places it, as
// Safari's background tabs do, which lets WebKit free what it drew. Everything runs on the main
// thread; what pages do becomes packets in one queue, and a pipe says when it has some.

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <QuartzCore/QuartzCore.h>
#include <fcntl.h>
#include <objc/message.h>
#include <signal.h>
#include <unistd.h>
#include "../webview_abi.h"
#include "../../mac/ui_surface.h"

@class NovaPage;

static NSMutableDictionary<NSNumber *, NovaPage *> *g_pages;
static NSMutableArray<NSData *> *g_events;
static NSMutableDictionary<NSNumber *, id<WKURLSchemeTask>> *g_tasks;
static NSMutableDictionary<NSString *, WKWebsiteDataStore *> *g_stores;
static uint64_t g_next_page = 1u, g_next_request = 1u;
static int g_pipe[2] = { -1, -1 };

static void place_pages(NSView *root, NSView *metal, NSView *above, const UiSurfacePlace *at, uint32_t n);

static bool wv_ready(void) {
    if (![NSThread isMainThread]) return false;
    if (g_pages) return true;
    if (pipe(g_pipe) != 0) return false;
    for (int i = 0; i < 2; i++) {
        (void)fcntl(g_pipe[i], F_SETFL, O_NONBLOCK);
        (void)fcntl(g_pipe[i], F_SETFD, FD_CLOEXEC);
    }
    g_pages = [NSMutableDictionary new];
    g_events = [NSMutableArray new];
    g_tasks = [NSMutableDictionary new];
    g_stores = [NSMutableDictionary new];
    [NSClassFromString(@"UiSurfaceHost") setPlacer:place_pages];
    return true;
}

// Queues one event. `strings` holds NSString or NSData.
static void push_event(uint32_t kind, uint64_t page, uint64_t request, int64_t code, NSArray *strings) {
    NSMutableData *d = [NSMutableData data];
    uint32_t id32 = (uint32_t)page, count = (uint32_t)strings.count;
    [d appendBytes:&kind length:4];
    [d appendBytes:&id32 length:4];
    [d appendBytes:&request length:8];
    [d appendBytes:&code length:8];
    [d appendBytes:&count length:4];
    for (id s in strings) {
        NSData *b = [s isKindOfClass:[NSData class]] ? s : ([(NSString *)s dataUsingEncoding:NSUTF8StringEncoding allowLossyConversion:YES] ?: [NSData data]);
        uint32_t n = (uint32_t)b.length;
        [d appendBytes:&n length:4];
        [d appendData:b];
    }
    bool wake = g_events.count == 0u;
    [g_events addObject:d];
    if (wake) (void)!write(g_pipe[1], "e", 1);
}

// Cuts what it holds to a rectangle, and lets nothing through while it is unseen.
@interface NovaClip : NSView <UiHostedSurface>
@property(nonatomic) BOOL overlay, blocked, wheelThrough;
@property(nonatomic) NSData *over; // NSRects in here where something lies over it that takes the pointer.
@property(nonatomic) NSEdgeInsets edges;
@end
@implementation NovaClip
- (BOOL)isFlipped { return YES; }
- (BOOL)uiSurfaceOverlay { return self.overlay; }
- (BOOL)uiSurfaceBlocked { return self.blocked; }
- (BOOL)uiSurfacePassesWheel { return self.wheelThrough; }
- (NSView *)hitTest:(NSPoint)p {
    if (self.alphaValue < 0.01) return nil;
    // What's in `edges`, in points of the window, is for the interface around the page.
    NSPoint at = [self convertPoint:p fromView:self.superview];
    NSRect b = self.bounds;
    if (at.x < NSMinX(b) + self.edges.left || at.x >= NSMaxX(b) - self.edges.right || at.y < NSMinY(b) + self.edges.top || at.y >= NSMaxY(b) - self.edges.bottom) return nil;
    const NSRect *over = self.over.bytes;
    for (NSUInteger i = 0; i < self.over.length / sizeof(NSRect); i++) if (NSPointInRect(at, over[i])) return nil;
    return [super hitTest:p];
}
// What the page left comes up the responder chain: a key, or Escape as the command it stands for.
- (void)keyDown:(NSEvent *)e { if (![NSClassFromString(@"UiSurfaceHost") keyLeft:e in:self]) [super keyDown:e]; }
- (void)cancelOperation:(id)sender {
    if (![NSClassFromString(@"UiSurfaceHost") keyLeft:nil in:self]) [self.nextResponder doCommandBySelector:@selector(cancelOperation:)];
    (void)sender;
}
@end

// Marks over a page's lower right corner.
@interface NovaCorner : NSView
@property(nonatomic) NSData *marks; // Their left and upper sides, from the corner.
@property(nonatomic) CGFloat size;
@property(nonatomic) NSColor *color;
@end
@implementation NovaCorner
- (BOOL)isFlipped { return YES; }
- (NSView *)hitTest:(NSPoint)p { (void)p; return nil; }
- (void)drawRect:(NSRect)dirty {
    (void)dirty;
    const double *at = self.marks.bytes;
    [self.color setFill];
    for (NSUInteger i = 0; i + 1u < self.marks.length / sizeof(double); i += 2u) {
        [[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(NSWidth(self.bounds) - at[i], NSHeight(self.bounds) - at[i + 1u], self.size, self.size)] fill];
    }
}
@end

// WebKitErrorCannotUseRestrictedPort
#define WV_PORT_REFUSED 103

// _WKRenderingProgressEventFirstVisuallyNonEmptyLayout
#define WV_FIRST_LAYOUT_WITH_CONTENT (1u << 1)

@interface NovaPane : NSView
@end
@implementation NovaPane
- (BOOL)isFlipped { return YES; }
@end

@interface NovaPage : NSObject <WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler, WKURLSchemeHandler, WKDownloadDelegate>
@property(nonatomic) uint64_t number;
@property(nonatomic) uint32_t flags;
@property(nonatomic) WKWebView *web;
@property(nonatomic) NovaClip *clip;
@property(nonatomic) NovaPane *pane;
@property(nonatomic) NovaCorner *corner;
@property(nonatomic) NSColor *fill; // What shows until a page paints; nil for WebKit's own white.
@property(nonatomic) NSColor *between; // What shows till the next page paints: the last one's colour.
@property(nonatomic) uint64_t document; // Counts them.
@property(nonatomic) BOOL loaded, settled; // Its document has; and lies on its own ground.
@property(nonatomic) NSMutableSet<NSNumber *> *evals, *snapshots;
@property(nonatomic) NSString *downloads;
@property(nonatomic) NSMapTable<WKDownload *, NSString *> *saving;
@property(nonatomic) BOOL asked, observing, clipsToVisible, closed;
@property(nonatomic) NSString *lastURL;
@property(nonatomic) NSString *heading; // Where the load under way goes, until its document comes.
@end

static NSString *page_url(NovaPage *p) { return p.web.URL.absoluteString ?: @""; }

// Whether `a` and `b` have the same scheme, host and port.
static bool same_origin(NSURL *a, NSURL *b) {
    if (!a || !b) return false;
    bool scheme = a.scheme && b.scheme && [a.scheme caseInsensitiveCompare:b.scheme] == NSOrderedSame;
    bool host = (a.host ?: @"").length == (b.host ?: @"").length && [(a.host ?: @"") caseInsensitiveCompare:(b.host ?: @"")] == NSOrderedSame;
    return scheme && host && (a.port == b.port || [a.port isEqual:b.port]);
}

// How long a picture that fails is taken again.
#define WV_PICTURE_SECONDS 8.0

// `img` as a PNG, on `under`, if any, where it is see-through. `clear`: whether nothing is in it at all.
static NSData *png_of(CGImageRef img, CGColorRef under, bool *clear) {
    @autoreleasepool {
        size_t w = CGImageGetWidth(img), h = CGImageGetHeight(img);
        CGRect all = CGRectMake(0.0, 0.0, (CGFloat)w, (CGFloat)h);
        CGContextRef alpha = CGBitmapContextCreate(NULL, w, h, 8, w, NULL, (CGBitmapInfo)kCGImageAlphaOnly);
        if (!alpha) return nil;
        CGContextDrawImage(alpha, all, img);
        const uint8_t *at = CGBitmapContextGetData(alpha);
        uint8_t some = 0, every = 255;
        for (size_t i = 0; i < w * h; i++) { some |= at[i]; every &= at[i]; }
        CGContextRelease(alpha);
        *clear = some == 0;
        CGImageRef on = NULL;
        if (under && every != 255) {
            CGContextRef c = CGBitmapContextCreate(NULL, w, h, 8, 0, CGImageGetColorSpace(img), (CGBitmapInfo)kCGImageAlphaPremultipliedLast);
            if (c) {
                CGContextSetFillColorWithColor(c, under);
                CGContextFillRect(c, all);
                CGContextDrawImage(c, all, img);
                on = CGBitmapContextCreateImage(c);
                CGContextRelease(c);
            }
        }
        NSData *png = [[[NSBitmapImageRep alloc] initWithCGImage:on ?: img] representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
        CGImageRelease(on);
        return png;
    }
}

@implementation NovaPage

- (void)push:(uint32_t)kind request:(uint64_t)request code:(int64_t)code strings:(NSArray *)strings {
    if (!self.closed) push_event(kind, self.number, request, code, strings);
}

- (BOOL)untrusted { return (self.flags & WV_UNTRUSTED) != 0u; }

// ---- What the page tells ------------------------------------------------------------------

- (void)observeValueForKeyPath:(NSString *)key ofObject:(id)o change:(NSDictionary *)c context:(void *)ctx {
    (void)o; (void)c; (void)ctx;
    if ([key isEqualToString:@"title"]) {
        [self push:WV_EV_TITLE request:0 code:0 strings:@[self.web.title ?: @""]];
    } else if ([key isEqualToString:@"loading"]) {
        [self push:WV_EV_LOADING request:0 code:self.web.loading ? 1 : 0 strings:@[]];
    } else if ([key isEqualToString:@"URL"]) {
        NSString *url = page_url(self);
        // A load tells its address as it commits; this is for changes within the document.
        if (url.length && !self.web.loading && ![url isEqualToString:self.lastURL]) {
            self.lastURL = url;
            [self push:WV_EV_URL request:0 code:0 strings:@[url]];
        }
    }
}

// What lies under the page: `c`, or for nil WebKit's own ground, white or what the document's `color-scheme`
// says. A document that sets no colours has black text, so each gets WebKit's in the end. But that ground
// shows at once and the page's picture later, so a dark page would flash white: till then the last page's
// colour stays, or at first `fill`. Without a document, and at about:blank, `fill` shows.
- (void)ground:(NSColor *)c {
    if (!self.fill || (self.flags & WV_TRANSPARENT) != 0u) return;
    [self.web setValue:@(c == nil) forKey:@"drawsBackground"];
    self.web.underPageBackgroundColor = c;
    if (c) self.pane.layer.backgroundColor = c.CGColor;
}

// Whether the ground of the page before may still lie under this one.
- (BOOL)unsettled { return self.hasGround && self.loaded && !self.settled; }

- (BOOL)hasGround { return self.fill && ![page_url(self) isEqualToString:@"about:blank"]; }

// `then`, unless another document has come by then.
- (void (^)(void))ifStill:(void (^)(NovaPage *))then {
    uint64_t document = self.document;
    __weak NovaPage *weak = self;
    return ^{ NovaPage *p = weak; if (p && !p.closed && p.document == document) then(p); };
}

// Asks the document for the colour it sets for its ground: `rgb(…)`, "other" for a picture or a translucent
// one, "" for none, and "late" while style sheets are on their way. In a world of ours, where the page can't
// answer for us. WebKit's own word (`underPageBackgroundColor`) is white until the page has been painted.
- (void)askGround:(void (^)(NovaPage *, NSString *))then {
    static NSString *const ask = @"(()=>{const of=e=>{const c=e&&getComputedStyle(e);if(!c)return '';"
        "if(c.backgroundImage!=='none')return 'other';const b=c.backgroundColor;return b==='rgba(0, 0, 0, 0)'?'':b.startsWith('rgb(')?b:'other'};"
        "if([...document.querySelectorAll('link[rel~=stylesheet]')].some(l=>!l.sheet&&!l.disabled))return 'late';"
        "return of(document.documentElement)||of(document.body)})()";
    uint64_t document = self.document;
    __weak NovaPage *weak = self;
    [self.web evaluateJavaScript:ask inFrame:nil inContentWorld:WKContentWorld.defaultClientWorld completionHandler:^(id said, NSError *e) {
        (void)e;
        NovaPage *p = weak;
        if (p && !p.closed && p.document == document && [said isKindOfClass:NSString.class]) then(p, said);
    }];
}

// Private, as is asking for it (`_setObservedRenderingProgressEvents:`). Without it the end of the load does.
- (void)_webView:(WKWebView *)w renderingProgressDidChange:(NSUInteger)events {
    (void)w;
    if (!(events & WV_FIRST_LAYOUT_WITH_CONTENT) || !self.hasGround) return;
    // Now only for a page without a ground of its own, and none on its way.
    [self askGround:^(NovaPage *p, NSString *own) { if (!own.length) [p ground:nil]; }];
}

// The document has loaded. Its picture may still be on its way, unless nobody sees the page.
- (void)groundLoaded {
    if (!self.hasGround) return;
    self.loaded = YES;
    [self askGround:^(NovaPage *p, NSString *own) {
        int r, g, b;
        if (sscanf(own.UTF8String, "rgb(%d, %d, %d)", &r, &g, &b) == 3) p.between = [NSColor colorWithSRGBRed:r / 255.0 green:g / 255.0 blue:b / 255.0 alpha:1.0];
        else p.between = own.length ? p.fill : nil;
    }];
    void (^now)(void) = [self ifStill:^(NovaPage *p) {
        if (p.settled) return;
        p.settled = YES;
        [p ground:nil];
    }];
    if (!self.web.window.isVisible) { now(); return; }
    SEL shown = sel_registerName("_doAfterNextPresentationUpdate:");
    if ([self.web respondsToSelector:shown]) ((void (*)(id, SEL, id))objc_msgSend)(self.web, shown, now);
    // Should no picture come.
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC), dispatch_get_main_queue(), now);
}

- (void)webView:(WKWebView *)w didStartProvisionalNavigation:(WKNavigation *)n {
    (void)w; (void)n;
    self.heading = page_url(self);
}

- (void)webView:(WKWebView *)w didCommitNavigation:(WKNavigation *)n {
    (void)w; (void)n;
    NSString *to = self.heading;
    self.heading = nil;
    // A page on WebKit's own ground: WebKit knows which that is.
    if (self.settled && !self.between) self.between = self.web.underPageBackgroundColor;
    if (!self.hasGround) self.between = nil;
    self.loaded = self.settled = NO;
    self.document++;
    [self ground:self.between ?: self.fill];
    self.lastURL = page_url(self);
    [self push:WV_EV_NAVIGATED request:0 code:0 strings:@[self.lastURL]];
    // WebKit opens no address with a port it keeps for another service, as 6000. On macOS 14 it shows an empty page
    // instead, without an error; later ones report a failure.
    if (to.length && ![to isEqualToString:@"about:blank"] && [self.lastURL isEqualToString:@"about:blank"])
        [self push:WV_EV_FAILED request:0 code:WV_PORT_REFUSED strings:@[to, @"WebKit does not open this address. Its port may be one kept for another service."]];
}

- (void)webView:(WKWebView *)w didFinishNavigation:(WKNavigation *)n {
    (void)w; (void)n;
    [self groundLoaded];
    [self push:WV_EV_LOADED request:0 code:0 strings:@[page_url(self)]];
}

- (void)failed:(NSError *)e {
    NSString *at = [e.userInfo[NSURLErrorFailingURLErrorKey] absoluteString];
    [self push:WV_EV_FAILED request:0 code:e.code strings:@[at ?: page_url(self), e.localizedDescription ?: @""]];
}
- (void)webView:(WKWebView *)w didFailProvisionalNavigation:(WKNavigation *)n withError:(NSError *)e { (void)w; (void)n; [self failed:e]; }
- (void)webView:(WKWebView *)w didFailNavigation:(WKNavigation *)n withError:(NSError *)e { (void)w; (void)n; [self failed:e]; }

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)w {
    (void)w;
    self.loaded = self.settled = NO;
    self.between = nil;
    [self ground:self.fill];
    for (NSNumber *r in self.snapshots.copy) [self picture:r.unsignedLongLongValue png:nil why:@"The page's process ended."];
    [self push:WV_EV_GONE request:0 code:0 strings:@[page_url(self)]];
}

- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
    (void)c;
    NSData *json = nil;
    @try {
        json = [NSJSONSerialization dataWithJSONObject:m.body options:NSJSONWritingFragmentsAllowed error:nil];
    } @catch (NSException *x) { (void)x; } // A NaN or a date: JSON has none.
    WKSecurityOrigin *o = m.frameInfo.securityOrigin;
    NSString *origin = [NSString stringWithFormat:@"%@://%@", o.protocol, o.host];
    if (o.port) origin = [origin stringByAppendingFormat:@":%ld", (long)o.port];
    [self push:WV_EV_MESSAGE request:0 code:m.frameInfo.isMainFrame ? 1 : 0 strings:@[json ?: @"null", origin]];
}

// ---- What the page asks -------------------------------------------------------------------

- (void)webView:(WKWebView *)w decidePolicyForNavigationAction:(WKNavigationAction *)a decisionHandler:(void (^)(WKNavigationActionPolicy))done {
    if (a.shouldPerformDownload) {
        done(self.untrusted ? WKNavigationActionPolicyCancel : WKNavigationActionPolicyDownload);
        return;
    }
    BOOL top = a.targetFrame.isMainFrame;
    BOOL ours = self.asked;
    if (top) self.asked = NO;
    if (self.untrusted && top && !ours && !same_origin(a.request.URL, w.URL)) {
        done(WKNavigationActionPolicyCancel);
        return;
    }
    done(WKNavigationActionPolicyAllow);
}

- (void)webView:(WKWebView *)w decidePolicyForNavigationResponse:(WKNavigationResponse *)r decisionHandler:(void (^)(WKNavigationResponsePolicy))done {
    (void)w;
    NSString *how = [r.response isKindOfClass:[NSHTTPURLResponse class]]
        ? [(NSHTTPURLResponse *)r.response valueForHTTPHeaderField:@"Content-Disposition"] : nil;
    BOOL file = !r.canShowMIMEType || [how.lowercaseString hasPrefix:@"attachment"];
    if (!file) done(WKNavigationResponsePolicyAllow);
    else done(self.untrusted ? WKNavigationResponsePolicyCancel : WKNavigationResponsePolicyDownload);
}

- (WKWebView *)webView:(WKWebView *)w createWebViewWithConfiguration:(WKWebViewConfiguration *)c forNavigationAction:(WKNavigationAction *)a windowFeatures:(WKWindowFeatures *)f {
    (void)w; (void)c; (void)f;
    if (!self.untrusted) [self push:WV_EV_WINDOW request:0 code:0 strings:@[a.request.URL.absoluteString ?: @""]];
    return nil;
}

- (void)webView:(WKWebView *)w requestMediaCapturePermissionForOrigin:(WKSecurityOrigin *)o initiatedByFrame:(WKFrameInfo *)f type:(WKMediaCaptureType)t decisionHandler:(void (^)(WKPermissionDecision))done {
    (void)w; (void)o; (void)f; (void)t;
    done(WKPermissionDecisionDeny);
}

// Tells of a dialog that nobody saw.
- (void)unseen:(int64_t)what text:(NSString *)text {
    // A page may ask in a loop, and a megabyte at a time.
    if (text.length > 1000) text = [[text substringToIndex:[text rangeOfComposedCharacterSequenceAtIndex:1000].location] stringByAppendingString:@"…"];
    [self push:WV_EV_DIALOG request:0 code:what strings:@[text ?: @""]];
}

// Shows `alert` on the page's window, or answers at once where nobody can see it.
- (void)ask:(NSAlert *)alert for:(int64_t)what then:(void (^)(BOOL))done {
    NSWindow *win = self.web.window;
    if (self.untrusted) { done(NO); return; }
    if (!win.isVisible) { [self unseen:what text:alert.messageText]; done(NO); return; }
    [alert beginSheetModalForWindow:win completionHandler:^(NSModalResponse r) { done(r == NSAlertFirstButtonReturn); }];
}

- (void)webView:(WKWebView *)w runJavaScriptAlertPanelWithMessage:(NSString *)m initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(void))done {
    (void)w; (void)f;
    NSAlert *a = [NSAlert new];
    a.messageText = m;
    [self ask:a for:WV_ASKS_ALERT then:^(BOOL ok) { (void)ok; done(); }];
}
- (void)webView:(WKWebView *)w runJavaScriptConfirmPanelWithMessage:(NSString *)m initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(BOOL))done {
    (void)w; (void)f;
    NSAlert *a = [NSAlert new];
    a.messageText = m;
    [a addButtonWithTitle:@"OK"];
    [a addButtonWithTitle:@"Cancel"];
    [self ask:a for:WV_ASKS_CONFIRM then:done];
}
- (void)webView:(WKWebView *)w runJavaScriptTextInputPanelWithPrompt:(NSString *)m defaultText:(NSString *)t initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(NSString *))done {
    (void)w; (void)f;
    NSAlert *a = [NSAlert new];
    a.messageText = m;
    NSTextField *field = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 280, 24)];
    field.stringValue = t ?: @"";
    a.accessoryView = field;
    a.window.initialFirstResponder = field;
    [a addButtonWithTitle:@"OK"];
    [a addButtonWithTitle:@"Cancel"];
    [self ask:a for:WV_ASKS_PROMPT then:^(BOOL ok) { done(ok ? field.stringValue : nil); }];
}
- (void)webView:(WKWebView *)w runOpenPanelWithParameters:(WKOpenPanelParameters *)p initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(NSArray<NSURL *> *))done {
    (void)f;
    NSWindow *win = w.window;
    if (!win.isVisible) { if (!self.untrusted) [self unseen:WV_ASKS_FILES text:@""]; done(nil); return; }
    NSOpenPanel *panel = [NSOpenPanel openPanel];
    panel.allowsMultipleSelection = p.allowsMultipleSelection;
    panel.canChooseDirectories = p.allowsDirectories;
    [panel beginSheetModalForWindow:win completionHandler:^(NSModalResponse r) { done(r == NSModalResponseOK ? panel.URLs : nil); }];
}

// ---- Downloads ----------------------------------------------------------------------------

- (void)webView:(WKWebView *)w navigationAction:(WKNavigationAction *)a didBecomeDownload:(WKDownload *)d { (void)w; (void)a; d.delegate = self; }
- (void)webView:(WKWebView *)w navigationResponse:(WKNavigationResponse *)r didBecomeDownload:(WKDownload *)d { (void)w; (void)r; d.delegate = self; }

- (void)download:(WKDownload *)d decideDestinationUsingResponse:(NSURLResponse *)r suggestedFilename:(NSString *)name completionHandler:(void (^)(NSURL *))done {
    (void)r;
    NSString *dir = self.downloads.length ? self.downloads
        : NSSearchPathForDirectoriesInDomains(NSDownloadsDirectory, NSUserDomainMask, YES).firstObject;
    name = name.lastPathComponent.length ? name.lastPathComponent : @"download";
    NSString *base = name.stringByDeletingPathExtension, *ext = name.pathExtension;
    NSString *path = [dir stringByAppendingPathComponent:name];
    for (int i = 2; [NSFileManager.defaultManager fileExistsAtPath:path] && i < 10000; i++) {
        NSString *next = [NSString stringWithFormat:@"%@ %d", base, i];
        path = [dir stringByAppendingPathComponent:ext.length ? [next stringByAppendingPathExtension:ext] : next];
    }
    [self.saving setObject:path forKey:d];
    done([NSURL fileURLWithPath:path]);
}
- (void)ended:(WKDownload *)d why:(NSString *)why {
    NSString *path = [self.saving objectForKey:d] ?: @"";
    [self.saving removeObjectForKey:d];
    [self push:WV_EV_DOWNLOADED request:0 code:why ? 1 : 0 strings:@[d.originalRequest.URL.absoluteString ?: @"", path, why ?: @""]];
}
- (void)downloadDidFinish:(WKDownload *)d { [self ended:d why:nil]; }
- (void)download:(WKDownload *)d didFailWithError:(NSError *)e resumeData:(NSData *)r { (void)r; [self ended:d why:e.localizedDescription ?: @"The download failed."]; }

// ---- Custom schemes -----------------------------------------------------------------------

static NSData *request_body(NSURLRequest *r) {
    if (r.HTTPBody) return r.HTTPBody;
    NSInputStream *in = r.HTTPBodyStream;
    if (!in) return [NSData data];
    NSMutableData *d = [NSMutableData data];
    uint8_t buf[16384];
    [in open];
    for (NSInteger n; (n = [in read:buf maxLength:sizeof(buf)]) > 0;) [d appendBytes:buf length:(NSUInteger)n];
    [in close];
    return d;
}

- (void)webView:(WKWebView *)w startURLSchemeTask:(id<WKURLSchemeTask>)t {
    (void)w;
    uint64_t request = g_next_request++;
    g_tasks[@(request)] = t;
    NSMutableString *headers = [NSMutableString string];
    [t.request.allHTTPHeaderFields enumerateKeysAndObjectsUsingBlock:^(NSString *k, NSString *v, BOOL *stop) {
        (void)stop;
        [headers appendFormat:@"%@: %@\n", k, v];
    }];
    [self push:WV_EV_REQUEST request:request code:0 strings:@[t.request.HTTPMethod ?: @"GET", t.request.URL.absoluteString ?: @"", headers, request_body(t.request)]];
}

- (void)webView:(WKWebView *)w stopURLSchemeTask:(id<WKURLSchemeTask>)t {
    (void)w;
    for (NSNumber *k in g_tasks.allKeys) {
        if (g_tasks[k] != t) continue;
        [g_tasks removeObjectForKey:k];
        [self push:WV_EV_CANCELLED request:k.unsignedLongLongValue code:0 strings:@[]];
    }
}

// ---- Scripts and pictures -----------------------------------------------------------------

- (uint64_t)eval:(NSString *)body {
    uint64_t request = g_next_request++;
    [self.evals addObject:@(request)];
    NSString *js = [NSString stringWithFormat:@"const r=await(async()=>{%@\n})();const s=JSON.stringify(r);return s===undefined?'null':s", body];
    __weak NovaPage *weak = self;
    [self.web callAsyncJavaScript:js arguments:nil inFrame:nil inContentWorld:WKContentWorld.pageWorld completionHandler:^(id result, NSError *e) {
        NovaPage *p = weak;
        if (!p || ![p.evals containsObject:@(request)]) return;
        [p.evals removeObject:@(request)];
        NSString *why = e.userInfo[@"WKJavaScriptExceptionMessage"] ?: e.localizedDescription;
        if ([result isKindOfClass:[NSString class]]) [p push:WV_EV_EVALUATED request:request code:1 strings:@[result]];
        else [p push:WV_EV_EVALUATED request:request code:0 strings:@[why ?: @"The script gave no result."]];
    }];
    return request;
}

// WebKit's graphics process, which draws every page's pictures. Private; 0 for none, or if WebKit doesn't tell.
- (pid_t)drawer {
    SEL tells = sel_registerName("_gpuProcessIdentifier");
    return [self.web respondsToSelector:tells] ? ((pid_t (*)(id, SEL))objc_msgSend)(self.web, tells) : 0;
}

- (uint64_t)snapshot {
    uint64_t request = g_next_request++;
    [self.snapshots addObject:@(request)];
    [self picture:request until:CACurrentMediaTime() + WV_PICTURE_SECONDS];
    return request;
}

- (void)picture:(uint64_t)request png:(NSData *)png why:(NSString *)why {
    if (![self.snapshots containsObject:@(request)]) return;
    [self.snapshots removeObject:@(request)];
    [self push:WV_EV_SNAPSHOT request:request code:png ? 1 : 0 strings:@[png ?: [NSData data], why ?: @""]];
}

- (void)pictureAgain:(uint64_t)request until:(double)end why:(NSString *)why {
    if (CACurrentMediaTime() > end) { [self picture:request png:nil why:why]; return; }
    __weak NovaPage *weak = self;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 100 * (int64_t)NSEC_PER_MSEC), dispatch_get_main_queue(), ^{ [weak picture:request until:end]; });
}

// WebKit's picture has the page as it is now, painted or not. But when the graphics process ends meanwhile, and
// WebKit ends one that answers too slowly on a busy computer, it is clear, whole or in part, and no error tells.
// So then, and while the page has drawn nothing, another is taken.
- (void)picture:(uint64_t)request until:(double)end {
    if (![self.snapshots containsObject:@(request)]) return;
    __weak NovaPage *weak = self;
    if (self.web.bounds.size.width < 1.0 || self.web.bounds.size.height < 1.0) {
        dispatch_async(dispatch_get_main_queue(), ^{ [weak picture:request png:nil why:@""]; });
        return;
    }
    // Loaded, but what lies under it is still the last page's (see `ground:`). It takes a second at most.
    if (self.unsettled && !self.web.loading) {
        [self pictureAgain:request until:end why:@"The page has not been drawn yet."];
        return;
    }
    bool may_be_clear = (self.flags & WV_TRANSPARENT) != 0u || (self.fill && !self.hasGround);
    bool grounded = self.fill && (self.flags & WV_TRANSPARENT) == 0u && ![[self.web valueForKey:@"drawsBackground"] boolValue];
    CGColorRef under = grounded ? CGColorRetain(self.pane.layer.backgroundColor) : NULL;
    pid_t drawer = self.drawer;
    [self.web takeSnapshotWithConfiguration:nil completionHandler:^(NSImage *img, NSError *e) {
        CGImageRef cg = img ? CGImageRetain([img CGImageForProposedRect:NULL context:nil hints:nil]) : NULL;
        NSString *none = e.localizedDescription ?: @"The page drew nothing.";
        dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
            bool clear = false;
            NSData *png = cg ? png_of(cg, under, &clear) : nil;
            CGImageRelease(cg);
            CGColorRelease(under);
            dispatch_async(dispatch_get_main_queue(), ^{
                NovaPage *p = weak;
                if (drawer > 0 && p.drawer != drawer) [p pictureAgain:request until:end why:@"The system's graphics process ended while the picture was taken."];
                else if (!cg) [p pictureAgain:request until:end why:none]; // As after that end, for a page out of the window.
                else if (clear && !may_be_clear) [p pictureAgain:request until:end why:@"The page has drawn nothing, or the system's graphics process ended."];
                else [p picture:request png:png why:png ? nil : @"The picture could not be encoded."];
            });
        });
    }];
}

- (void)close {
    // Nothing is heard of a closed page but the end of what was asked of it.
    NSSet *evals = self.evals.copy, *snapshots = self.snapshots.copy;
    if (self.observing) for (NSString *k in @[@"title", @"loading", @"URL"]) [self.web removeObserver:self forKeyPath:k];
    self.observing = NO;
    [self.evals removeAllObjects];
    [self.snapshots removeAllObjects];
    [self.web stopLoading];
    self.web.navigationDelegate = nil;
    self.web.UIDelegate = nil;
    [self.web.configuration.userContentController removeAllUserScripts];
    [self.web.configuration.userContentController removeAllScriptMessageHandlers];
    [self.clip removeFromSuperview];
    [self.web removeFromSuperview];
    uint32_t number = (uint32_t)self.number;
    NSIndexSet *stale = [g_events indexesOfObjectsPassingTest:^BOOL(NSData *d, NSUInteger i, BOOL *stop) {
        (void)i; (void)stop;
        uint32_t head[2];
        [d getBytes:head length:8];
        return head[1] == number && head[0] != WV_EV_EVALUATED && head[0] != WV_EV_SNAPSHOT;
    }];
    [g_events removeObjectsAtIndexes:stale];
    for (NSNumber *r in evals) [self push:WV_EV_EVALUATED request:r.unsignedLongLongValue code:0 strings:@[@"The page closed."]];
    for (NSNumber *r in snapshots) [self push:WV_EV_SNAPSHOT request:r.unsignedLongLongValue code:0 strings:@[[NSData data], @"The page closed."]];
    self.closed = YES;
    // The configuration keeps its scheme handler, which is this page.
    self.web = nil;
    self.clip = nil;
    self.pane = nil;
}

@end

// Reads `text` as WV_OP_CORNER says.
static bool mark_corner(NovaPage *p, NSString *text) {
    NSMutableData *all = [NSMutableData data];
    NSScanner *in = [NSScanner scannerWithString:text];
    in.locale = nil;
    for (double x; [in scanDouble:&x];) {
        if (!isfinite(x) || x < 0.0 || all.length > 64u * sizeof x) return false;
        [all appendBytes:&x length:sizeof x];
    }
    NSUInteger n = all.length / sizeof(double);
    if (!in.isAtEnd || n < 5u || n % 2u == 0u) return false;
    const double *v = all.bytes;
    [p.corner removeFromSuperview];
    p.corner = nil;
    if (n == 5u) return true;
    double reach = 0.0;
    for (NSUInteger i = 5u; i < n; i++) reach = MAX(reach, v[i]);
    NSRect b = p.clip.bounds;
    NovaCorner *c = [[NovaCorner alloc] initWithFrame:NSMakeRect(NSMaxX(b) - reach, NSMaxY(b) - reach, reach, reach)];
    c.autoresizingMask = NSViewMinXMargin | NSViewMinYMargin;
    c.color = [NSColor colorWithSRGBRed:v[0] green:v[1] blue:v[2] alpha:v[3]];
    c.size = v[4];
    c.marks = [NSData dataWithBytes:v + 5 length:(n - 5u) * sizeof(double)];
    p.corner = c;
    [p.clip addSubview:c positioned:NSWindowAbove relativeTo:nil];
    return true;
}

// ---- Placing --------------------------------------------------------------------------------

// Rounds `layer` to `r`: the largest radius, on the corners that have one.
static void round_layer(CALayer *layer, const float r[4], CGFloat scale) {
    static const CACornerMask corner[4] = { kCALayerMinXMinYCorner, kCALayerMaxXMinYCorner, kCALayerMaxXMaxYCorner, kCALayerMinXMaxYCorner };
    CGFloat most = 0.0;
    CACornerMask mask = 0;
    for (int i = 0; i < 4; i++) {
        if (!(r[i] > 0.0f)) continue;
        most = MAX(most, (CGFloat)r[i]);
        mask |= corner[i];
    }
    layer.cornerRadius = most / scale;
    layer.maskedCorners = mask;
}

static void place_pages(NSView *root, NSView *metal, NSView *above, const UiSurfacePlace *at, uint32_t n) {
    NSMutableSet<NovaPage *> *shown = [NSMutableSet set];
    NSView *under = nil;
    // Those in overlays come last, as the others are under all overlays.
    for (uint32_t k = 0; k < 2u * n; k++) {
        const uint32_t i = k % n;
        NovaPage *p = g_pages[@(at[i].slot)];
        if (!p || at[i].overlay != (k >= n) || [shown containsObject:p]) continue;
        const UiSurfacePlace *t = &at[i];
        CGFloat scale = t->scale > 0.0f ? (CGFloat)t->scale : 1.0;
        NSRect clip = [root convertRect:t->clip fromView:metal];
        NSRect frame = NSOffsetRect(t->frame, -t->clip.origin.x, -t->clip.origin.y);
        if (scale == 1.0) {
            // On whole pixels, or WebKit's text blurs.
            CGFloat px = root.window.backingScaleFactor > 0.0 ? root.window.backingScaleFactor : 1.0;
            frame = NSMakeRect(round(NSMinX(t->frame) * px) / px - NSMinX(t->clip), round(NSMinY(t->frame) * px) / px - NSMinY(t->clip),
                round(NSWidth(frame) * px) / px, round(NSHeight(frame) * px) / px);
        }
        NSSize size = NSMakeSize(frame.size.width / scale, frame.size.height / scale);
        if (!NSEqualRects(p.clip.frame, clip)) p.clip.frame = clip;
        if (p.corner) {
            // From nothing, as before a page is first shown, a view can't keep its distance by itself.
            NSSize c = p.corner.frame.size;
            NSPoint at = NSMakePoint(NSWidth(clip) - c.width, NSHeight(clip) - c.height);
            if (!NSEqualPoints(p.corner.frame.origin, at)) [p.corner setFrameOrigin:at];
        }
        if (!NSEqualRects(p.pane.frame, frame)) p.pane.frame = frame;
        if (!NSEqualSizes(p.pane.bounds.size, size)) p.pane.boundsSize = size;
        if (!NSEqualRects(p.web.frame, NSMakeRect(0, 0, size.width, size.height))) p.web.frame = NSMakeRect(0, 0, size.width, size.height);
        round_layer(p.pane.layer, t->radii, 1.0);
        round_layer(p.clip.layer, t->clip_radii, 1.0);
        if (p.clip.alphaValue != (CGFloat)t->opacity) p.clip.alphaValue = (CGFloat)t->opacity;
        p.clip.overlay = t->overlay;
        p.clip.blocked = t->blocked;
        NSMutableData *over = t->over_n ? [NSMutableData dataWithBytes:t->over length:t->over_n * sizeof(NSRect)] : nil;
        NSRect *r = over.mutableBytes;
        for (uint32_t j = 0; j < t->over_n; j++) r[j] = NSOffsetRect(r[j], -t->clip.origin.x, -t->clip.origin.y);
        p.clip.over = over;
        // Reordering takes a view out of the window for a moment, and its keyboard with it, so
        // it happens only when the order is wrong.
        if (p.clip.superview != root) {
            if (!above) [root addSubview:p.clip];
            else [root addSubview:p.clip positioned:NSWindowBelow relativeTo:above];
        }
        NSArray *subs = root.subviews;
        if (under && [subs indexOfObjectIdenticalTo:p.clip] < [subs indexOfObjectIdenticalTo:under]) {
            [root addSubview:p.clip positioned:NSWindowAbove relativeTo:under];
        }
        under = p.clip;
        if (p.clipsToVisible) {
            NSRect seen = NSIntersectionRect([p.web convertRect:p.clip.bounds fromView:p.clip], p.web.bounds);
            [p.web prepareContentInRect:NSIntersectionRect(NSInsetRect(seen, 0.0, -NSHeight(seen)), p.web.bounds)];
        }
        [shown addObject:p];
    }
    for (NovaPage *p in g_pages.objectEnumerator) {
        if (p.clip.superview != root || [shown containsObject:p]) continue;
        NSResponder *first = root.window.firstResponder;
        if ([first isKindOfClass:[NSView class]] && [(NSView *)first isDescendantOf:p.clip]) [root.window makeFirstResponder:metal];
        [p.clip removeFromSuperview];
    }
}

// ---- The calls ------------------------------------------------------------------------------

typedef struct { const uint8_t *at; uint64_t left; bool ok; } Packet;

static void take(Packet *p, void *out, uint64_t n) {
    if (!p->ok || p->left < n) { p->ok = false; memset(out, 0, n); return; }
    memcpy(out, p->at, n);
    p->at += n;
    p->left -= n;
}
static uint32_t take_u32(Packet *p) { uint32_t v; take(p, &v, 4); return v; }
static NSString *take_string(Packet *p) {
    uint32_t n = take_u32(p);
    if (!p->ok || p->left < n) { p->ok = false; return @""; }
    NSString *s = [[NSString alloc] initWithBytes:p->at length:n encoding:NSUTF8StringEncoding];
    p->at += n;
    p->left -= n;
    if (!s) p->ok = false;
    return s ?: @"";
}

static NovaPage *page_of(uint64_t view) { return wv_ready() ? g_pages[@(view)] : nil; }

static NSString *text_of(const uint8_t *text, uint64_t len) {
    return len ? [[NSString alloc] initWithBytes:text length:len encoding:NSUTF8StringEncoding] : @"";
}

static bool load_url(NovaPage *p, NSString *url) {
    NSURL *u = url.length ? [NSURL URLWithString:url] : nil;
    if (!u.scheme) return false;
    p.asked = YES;
    if (u.isFileURL) [p.web loadFileURL:u allowingReadAccessToURL:u.URLByDeletingLastPathComponent];
    else [p.web loadRequest:[NSURLRequest requestWithURL:u]];
    return true;
}

static void load_html(NovaPage *p, NSString *html) {
    p.asked = YES;
    [p.web loadHTMLString:html baseURL:nil];
}

static WKWebsiteDataStore *store_of(NSString *name, bool private) {
    if (!name.length) return private ? WKWebsiteDataStore.nonPersistentDataStore : WKWebsiteDataStore.defaultDataStore;
    NSString *key = [(private ? @"p:" : @"d:") stringByAppendingString:name];
    WKWebsiteDataStore *s = g_stores[key];
    if (s) return s;
    if (private) {
        s = WKWebsiteDataStore.nonPersistentDataStore;
    } else if (@available(macOS 14.0, *)) {
        NSUUID *which = [[NSUUID alloc] initWithUUIDString:name];
        s = which ? [WKWebsiteDataStore dataStoreForIdentifier:which] : nil;
    }
    if (s) g_stores[key] = s;
    return s;
}

// Calls `[o name:on]` where WebKit has it: these keep a page running while nobody sees it, and
// make one taller than the window draw only what shows. None is public.
static void set_flag(id o, const char *name, BOOL on) {
    SEL sel = sel_registerName(name);
    if ([o respondsToSelector:sel]) ((void (*)(id, SEL, BOOL))objc_msgSend)(o, sel, on);
}

uint64_t blood_ui_webview_open(const uint8_t *packet, uint64_t len) {
    if (!wv_ready() || !packet) return 0u;
    @autoreleasepool {
        Packet in = { packet, len, true };
        uint32_t flags = take_u32(&in);
        float bg[4];
        take(&in, bg, sizeof(bg));
        double zoom;
        take(&in, &zoom, sizeof(zoom));
        NSString *url = take_string(&in), *html = take_string(&in), *agent = take_string(&in);
        NSString *store = take_string(&in), *schemes = take_string(&in), *downloads = take_string(&in);
        uint32_t scripts = take_u32(&in);

        NovaPage *p = [NovaPage new];
        p.flags = flags;
        p.evals = [NSMutableSet set];
        p.snapshots = [NSMutableSet set];
        p.downloads = downloads;
        p.saving = [NSMapTable strongToStrongObjectsMapTable];

        WKWebViewConfiguration *cfg = [WKWebViewConfiguration new];
        WKWebsiteDataStore *data = store_of(store, (flags & WV_STORE_PRIVATE) != 0u);
        if (!data) return 0u;
        cfg.websiteDataStore = data;
        for (NSString *s in [schemes componentsSeparatedByString:@"\n"]) {
            if (!s.length) continue;
            @try { [cfg setURLSchemeHandler:p forURLScheme:s]; } @catch (NSException *x) { (void)x; return 0u; }
        }
        WKUserContentController *ucc = cfg.userContentController;
        for (uint32_t i = 0; i < scripts && in.ok; i++) {
            uint32_t f = take_u32(&in);
            NSString *js = take_string(&in);
            [ucc addUserScript:[[WKUserScript alloc] initWithSource:js
                injectionTime:(f & WV_SCRIPT_AT_END) ? WKUserScriptInjectionTimeAtDocumentEnd : WKUserScriptInjectionTimeAtDocumentStart
                forMainFrameOnly:(f & WV_SCRIPT_ALL_FRAMES) == 0u]];
        }
        if (!in.ok) return 0u;
        if (flags & WV_MESSAGES) [ucc addScriptMessageHandler:p name:@"nova"];
        WKPreferences *prefs = cfg.preferences;
        if (@available(macOS 12.3, *)) {
            prefs.elementFullscreenEnabled = YES;
            prefs.tabFocusesLinks = YES;
        }
        if (flags & WV_NO_THROTTLE) {
            if (@available(macOS 14.0, *)) prefs.inactiveSchedulingPolicy = WKInactiveSchedulingPolicyNone;
            set_flag(prefs, "_setHiddenPageDOMTimerThrottlingEnabled:", NO);
            set_flag(prefs, "_setHiddenPageCSSAnimationSuspensionEnabled:", NO);
            set_flag(prefs, "_setPageVisibilityBasedProcessSuppressionEnabled:", NO);
        }

        WKWebView *web = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:cfg];
        if (!web) return 0u;
        p.web = web;
        web.navigationDelegate = p;
        web.UIDelegate = p;
        web.autoresizingMask = NSViewNotSizable;
        web.allowsBackForwardNavigationGestures = (flags & WV_SWIPE) != 0u;
        web.allowsMagnification = (flags & WV_PINCH) != 0u;
        if (@available(macOS 13.3, *)) web.inspectable = (flags & WV_INSPECTABLE) != 0u;
        if (agent.length) web.customUserAgent = agent;
        if (zoom > 0.0 && zoom != 1.0) web.pageZoom = zoom;
        if (flags & WV_NO_THROTTLE) set_flag(web, "_setWindowOcclusionDetectionEnabled:", NO);

        NovaClip *clip = [[NovaClip alloc] initWithFrame:NSZeroRect];
        clip.wantsLayer = YES;
        clip.layer.masksToBounds = YES;
        clip.autoresizingMask = NSViewNotSizable;
        clip.wheelThrough = (flags & WV_WHEEL_THROUGH) != 0u;
        NovaPane *pane = [[NovaPane alloc] initWithFrame:NSZeroRect];
        pane.wantsLayer = YES;
        pane.layer.masksToBounds = YES;
        pane.autoresizesSubviews = NO;
        clip.autoresizesSubviews = NO;
        if (flags & (WV_TRANSPARENT | WV_BACKGROUND)) {
            [web setValue:@NO forKey:@"drawsBackground"];
            if (flags & WV_BACKGROUND) {
                NSColor *c = [NSColor colorWithSRGBRed:bg[0] green:bg[1] blue:bg[2] alpha:bg[3]];
                p.fill = c;
                SEL watch = sel_registerName("_setObservedRenderingProgressEvents:");
                if ([web respondsToSelector:watch]) ((void (*)(id, SEL, NSUInteger))objc_msgSend)(web, watch, WV_FIRST_LAYOUT_WITH_CONTENT);
                web.underPageBackgroundColor = c;
                if (!(flags & WV_TRANSPARENT)) pane.layer.backgroundColor = c.CGColor;
            }
        }
        if (flags & WV_WHEEL_THROUGH) {
            p.clipsToVisible = [web respondsToSelector:sel_registerName("_setClipsToVisibleRect:")];
            set_flag(web, "_setClipsToVisibleRect:", YES);
        }
        [pane addSubview:web];
        [clip addSubview:pane];
        p.clip = clip;
        p.pane = pane;
        for (NSString *k in @[@"title", @"loading", @"URL"]) [web addObserver:p forKeyPath:k options:0 context:NULL];
        p.observing = YES;
        p.number = g_next_page++;
        g_pages[@(p.number)] = p;
        if (url.length) {
            if (!load_url(p, url)) {
                [p close];
                [g_pages removeObjectForKey:@(p.number)];
                return 0u;
            }
        } else if (html.length) {
            load_html(p, html);
        }
        return p.number;
    }
}

uint64_t blood_ui_webview_op(uint64_t view, uint32_t op, double arg, const uint8_t *text, uint64_t len) {
    @autoreleasepool {
        NovaPage *p = page_of(view);
        if (!p) return 0u;
        NSString *s = text_of(text, len);
        if (!s) return 0u;
        switch (op) {
        case WV_OP_LOAD_URL: return load_url(p, s) ? 1u : 0u;
        case WV_OP_LOAD_HTML: load_html(p, s); return 1u;
        case WV_OP_RELOAD: p.asked = YES; [p.web reload]; return 1u;
        case WV_OP_RELOAD_FRESH: p.asked = YES; [p.web reloadFromOrigin]; return 1u;
        case WV_OP_STOP: [p.web stopLoading]; return 1u;
        case WV_OP_BACK: if (!p.web.canGoBack) return 0u; p.asked = YES; [p.web goBack]; return 1u;
        case WV_OP_FORWARD: if (!p.web.canGoForward) return 0u; p.asked = YES; [p.web goForward]; return 1u;
        case WV_OP_EVAL: return [p eval:s];
        case WV_OP_SNAPSHOT: return [p snapshot];
        case WV_OP_END_DRAWER: { pid_t d = p.drawer; return d > 1 && kill(d, SIGKILL) == 0 ? 1u : 0u; }
        case WV_OP_ZOOM: if (!(arg > 0.0) || !isfinite(arg)) return 0u; if (p.web.pageZoom != arg) p.web.pageZoom = arg; return 1u;
        case WV_OP_FOCUS: return p.web.window && [p.web.window makeFirstResponder:p.web] ? 1u : 0u;
        case WV_OP_EDGES: {
            double e[4] = { 0 };
            if (sscanf(s.UTF8String ?: "", "%lf %lf %lf %lf", &e[0], &e[1], &e[2], &e[3]) != 4) return 0u;
            for (int i = 0; i < 4; i++) if (!(e[i] >= 0.0) || !isfinite(e[i])) return 0u;
            p.clip.edges = NSEdgeInsetsMake(e[1], e[0], e[3], e[2]);
            return 1u;
        }
        case WV_OP_CORNER: return mark_corner(p, s) ? 1u : 0u;
        case WV_OP_USER_AGENT: p.web.customUserAgent = s.length ? s : nil; return 1u;
        case WV_OP_CLOSE:
            [p close];
            [g_pages removeObjectForKey:@(view)];
            return 1u;
        default: return 0u;
        }
    }
}

uint64_t blood_ui_webview_state(uint64_t view) {
    NovaPage *p = page_of(view);
    if (!p) return 0u;
    NSResponder *first = p.web.window.firstResponder;
    bool focus = [first isKindOfClass:[NSView class]] && [(NSView *)first isDescendantOf:p.web];
    return WV_IS_OPEN | (p.web.loading ? WV_IS_LOADING : 0u) | (p.web.canGoBack ? WV_CAN_BACK : 0u)
        | (p.web.canGoForward ? WV_CAN_FORWARD : 0u) | (p.clip.superview ? WV_IS_PLACED : 0u) | (focus ? WV_HAS_FOCUS : 0u);
}

uint64_t blood_ui_webview_text(uint64_t view, uint32_t what, uint8_t *out, uint64_t cap) {
    @autoreleasepool {
        NovaPage *p = page_of(view);
        NSData *d = [(what == 0u ? page_url(p) : p.web.title) dataUsingEncoding:NSUTF8StringEncoding];
        if (!p || !d) return 0u;
        if (d.length <= cap) [d getBytes:out length:d.length];
        return d.length;
    }
}

int32_t blood_ui_webview_event_fd(void) { return wv_ready() ? g_pipe[0] : -1; }

uint64_t blood_ui_webview_next(uint8_t *out, uint64_t cap) {
    if (!wv_ready()) return 0u;
    NSData *d = g_events.firstObject;
    if (d && d.length <= cap) {
        [d getBytes:out length:d.length];
        [g_events removeObjectAtIndex:0];
    }
    if (g_events.count == 0u) {
        uint8_t sink[64];
        while (read(g_pipe[0], sink, sizeof(sink)) > 0) {}
    }
    return d.length;
}

uint64_t blood_ui_webview_respond(uint64_t request, uint32_t status, const uint8_t *headers, uint64_t headers_len, const uint8_t *body, uint64_t body_len) {
    if (!wv_ready()) return 0u;
    @autoreleasepool {
        id<WKURLSchemeTask> t = g_tasks[@(request)];
        if (!t) return 0u;
        [g_tasks removeObjectForKey:@(request)];
        NSMutableDictionary *fields = [NSMutableDictionary dictionary];
        for (NSString *line in [text_of(headers, headers_len) componentsSeparatedByString:@"\n"]) {
            NSRange colon = [line rangeOfString:@":"];
            if (colon.location == NSNotFound) continue;
            fields[[line substringToIndex:colon.location]] =
                [[line substringFromIndex:colon.location + 1u] stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
        }
        NSHTTPURLResponse *r = [[NSHTTPURLResponse alloc] initWithURL:t.request.URL statusCode:(NSInteger)status HTTPVersion:@"HTTP/1.1" headerFields:fields];
        @try {
            [t didReceiveResponse:r];
            if (body_len) [t didReceiveData:[NSData dataWithBytes:body length:body_len]];
            [t didFinish];
        } @catch (NSException *x) { (void)x; return 0u; } // Its page went on without it.
        return 1u;
    }
}

void blood_ui_webview_pump(uint64_t ms) {
    if (!wv_ready()) return;
    CFAbsoluteTime until = CFAbsoluteTimeGetCurrent() + (double)ms / 1000.0;
    while (g_events.count == 0u) {
        CFTimeInterval left = until - CFAbsoluteTimeGetCurrent();
        if (left <= 0.0) break;
        @autoreleasepool { (void)CFRunLoopRunInMode(kCFRunLoopDefaultMode, MIN(left, 0.05), true); }
    }
}
