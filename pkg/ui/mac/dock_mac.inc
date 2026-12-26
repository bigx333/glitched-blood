// The running app's icon in the Dock (Glitched Nova addition, see pkg/UPSTREAM.md). Included by shell_mac.m.
//
// It is the process's own and ends with it: nothing is written into the bundle, whose signature would break. The
// app isn't activated, and the Dock keeps a badge.

static pthread_mutex_t g_dock_mu = PTHREAD_MUTEX_INITIALIZER;
static NSData  *g_dock_png;   // As set last, nil for the bundle's own.
static NSImage *g_dock_image; // Made of it.
static bool     g_dock_ours;  // The Dock shows one of these. Main thread only.

// The sizes tools/macos/icns.py gives the bundle's icon: scaled down here, well, rather than by whoever draws it.
static NSImage *dock_image(NSData *png) {
    // ImageIO draws what there is of a file that was cut off, and calls it complete.
    static const uint8_t end[12] = { 0, 0, 0, 0, 'I', 'E', 'N', 'D', 0xAE, 0x42, 0x60, 0x82 };
    if (png.length < sizeof(end) || memcmp((const uint8_t *)png.bytes + png.length - sizeof(end), end, sizeof(end)) != 0) return nil;
    CGImageSourceRef src = CGImageSourceCreateWithData((__bridge CFDataRef)png, NULL);
    if (!src) return nil;
    NSImage *image = nil;
    bool is_png = CGImageSourceGetType(src) && CFEqual(CGImageSourceGetType(src), CFSTR("public.png"));
    CGImageRef whole = is_png ? CGImageSourceCreateImageAtIndex(src, 0, NULL) : NULL;
    if (whole && CGImageGetWidth(whole) == CGImageGetHeight(whole) && CGImageGetWidth(whole) <= 4096u) {
        const NSSize points = NSMakeSize(512.0, 512.0);
        image = [[NSImage alloc] initWithSize:points];
        CGColorSpaceRef srgb = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
        size_t own = CGImageGetWidth(whole);
        const size_t sizes[] = { 32, 64, 128, 256, 512, 1024 };
        for (size_t i = 0; i < 6; i++) {
            size_t n = sizes[i];
            if (n > own && n != 32) break;
            CGContextRef c = CGBitmapContextCreate(NULL, n, n, 8, 0, srgb, (CGBitmapInfo)kCGImageAlphaPremultipliedLast);
            if (!c) continue;
            CGContextSetInterpolationQuality(c, kCGInterpolationHigh);
            CGContextDrawImage(c, CGRectMake(0, 0, (CGFloat)n, (CGFloat)n), whole);
            CGImageRef one = CGBitmapContextCreateImage(c);
            CGContextRelease(c);
            if (!one) continue;
            NSBitmapImageRep *rep = [[NSBitmapImageRep alloc] initWithCGImage:one];
            CGImageRelease(one);
            rep.size = NSMakeSize((CGFloat)n / 2.0, (CGFloat)n / 2.0);
            [image addRepresentation:rep];
        }
        CGColorSpaceRelease(srgb);
        if (image.representations.count == 0u) image = nil;
    }
    if (whole) CGImageRelease(whole);
    CFRelease(src);
    return image;
}

// Shows what was set, once the app has a place in the Dock. A test without a window has none, and nova.driven gets none.
static void dock_show(void) {
    if (![NSThread isMainThread] || !g_app_inited || NSApp.activationPolicy != NSApplicationActivationPolicyRegular) return;
    pthread_mutex_lock(&g_dock_mu);
    NSImage *image = g_dock_image;
    pthread_mutex_unlock(&g_dock_mu);
    if (!image && !g_dock_ours) return;
    g_dock_ours = image != nil;
    NSApp.applicationIconImage = image;
}

// `len` 0 brings back the bundle's own icon. 0 for what is no whole, square PNG, and then nothing changes.
uint64_t blood_ui_set_dock_icon(const uint8_t *png, uint64_t len) {
    if (len > 0u && !png) return 0u;
    @autoreleasepool {
        NSData *data = nil;
        NSImage *image = nil;
        if (len > 0u) {
            data = [NSData dataWithBytes:png length:len];
            image = dock_image(data);
            if (!image) return 0u;
        }
        pthread_mutex_lock(&g_dock_mu);
        g_dock_png = data;
        g_dock_image = image;
        pthread_mutex_unlock(&g_dock_mu);
        if ([NSThread isMainThread]) dock_show(); else dispatch_async(dispatch_get_main_queue(), ^{ dock_show(); });
        return 1u;
    }
}

// The PNG set last, into `out` if it fits, and its length.
uint64_t blood_ui_dock_icon(uint8_t *out, uint64_t cap) {
    pthread_mutex_lock(&g_dock_mu);
    uint64_t n = g_dock_png.length;
    if (n > 0u && n <= cap && out) memcpy(out, g_dock_png.bytes, (size_t)n);
    pthread_mutex_unlock(&g_dock_mu);
    return n;
}
