// tint SECONDS DIR X Y W H [X Y W H ...]: the mean color of some places of the display in every picture it shows, at one
// pixel for a point. A line for each picture: when, in milliseconds since 1970, and a color (rrggbb) for each place. In
// DIR it leaves up to 24 whole pictures, at least 60 ms apart, called by their time; `-` leaves none. With
// TINT_EACH=1 it is every picture, up to 90.
#import <AppKit/AppKit.h>
#import <IOSurface/IOSurface.h>
#include <dlfcn.h>
#include <mach/mach_time.h>
typedef void (^Got)(int32_t status, uint64_t shown, IOSurfaceRef s, void *update);
typedef void *(*Make)(CGDirectDisplayID, size_t, size_t, int32_t, CFDictionaryRef, dispatch_queue_t, Got);
typedef CGError (*Go)(void *);
static double ms(uint64_t t) { static mach_timebase_info_data_t b; if (!b.denom) mach_timebase_info(&b); return (double)t * b.numer / b.denom / 1e6; }

int main(int argc, char **argv) {
    @autoreleasepool {
        if (argc < 7 || (argc - 3) % 4) { fprintf(stderr, "tint SECONDS DIR X Y W H ...\n"); return 2; }
        double secs = atof(argv[1]); NSString *dir = [@(argv[2]) isEqualToString:@"-"] ? nil : @(argv[2]);
        int places = (argc - 3) / 4; bool each = getenv("TINT_EACH") != NULL; NSUInteger most = each ? 90 : 24;
        Make make = (Make)dlsym(RTLD_DEFAULT, "CGDisplayStreamCreateWithDispatchQueue"); Go start = (Go)dlsym(RTLD_DEFAULT, "CGDisplayStreamStart");
        CGDirectDisplayID d = CGMainDisplayID();
        int W = (int)CGDisplayBounds(d).size.width, H = (int)CGDisplayBounds(d).size.height;
        double epoch = NSDate.date.timeIntervalSince1970 * 1000 - ms(mach_absolute_time());
        NSMutableArray<NSData *> *kept = [NSMutableArray array]; NSMutableArray<NSNumber *> *when = [NSMutableArray array];
        NSObject *lock = [NSObject new];
        NSDictionary *how = @{ @"kCGDisplayStreamMinimumFrameTime": @0, @"kCGDisplayStreamQueueDepth": @8, @"kCGDisplayStreamShowCursor": @NO };
        void *stream = make(d, (size_t)W, (size_t)H, 'BGRA', (__bridge CFDictionaryRef)how, dispatch_queue_create("tint", DISPATCH_QUEUE_SERIAL), ^(int32_t status, uint64_t shown, IOSurfaceRef s, void *u) {
            (void)u;
            if (status || !s) return;
            double t = ms(shown) + epoch;
            IOSurfaceLock(s, kIOSurfaceLockReadOnly, NULL);
            const uint8_t *b = IOSurfaceGetBaseAddress(s); size_t row = IOSurfaceGetBytesPerRow(s);
            NSMutableString *line = [NSMutableString stringWithFormat:@"%.0f", t];
            for (int i = 0; i < places; i++) {
                int at[4]; for (int k = 0; k < 4; k++) at[k] = atoi(argv[3 + i * 4 + k]);
                long sum[3] = {0}, n = 0;
                for (int y = MAX(at[1], 0); y < MIN(at[1] + at[3], H); y++) for (int x = MAX(at[0], 0); x < MIN(at[0] + at[2], W); x++, n++) for (int c = 0; c < 3; c++) sum[c] += b[(size_t)y * row + (size_t)x * 4 + (size_t)c];
                if (!n) n = 1;
                [line appendFormat:@" %02lx%02lx%02lx", sum[2] / n, sum[1] / n, sum[0] / n];
            }
            @synchronized (lock) {
                puts(line.UTF8String);
                if (dir && kept.count < most && (each || !when.count || t - when.lastObject.doubleValue >= 60)) {
                    NSMutableData *whole = [NSMutableData dataWithLength:(NSUInteger)(W * H * 4)];
                    for (int y = 0; y < H; y++) memcpy((uint8_t *)whole.mutableBytes + y * W * 4, b + (size_t)y * row, (size_t)W * 4);
                    [kept addObject:whole]; [when addObject:@(t)];
                }
            }
            IOSurfaceUnlock(s, kIOSurfaceLockReadOnly, NULL);
        });
        if (!stream || start(stream)) { fprintf(stderr, "tint: no display stream\n"); return 1; }
        usleep((useconds_t)(secs * 1e6));
        @synchronized (lock) {
            fflush(stdout);
            CGColorSpaceRef rgb = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
            for (NSUInteger i = 0; i < kept.count; i++) {
                CGDataProviderRef from = CGDataProviderCreateWithCFData((__bridge CFDataRef)kept[i]);
                CGImageRef image = CGImageCreate((size_t)W, (size_t)H, 8, 32, (size_t)W * 4, rgb, (CGBitmapInfo)kCGImageAlphaNoneSkipFirst | kCGBitmapByteOrder32Little, from, NULL, false, kCGRenderingIntentDefault);
                NSData *png = [[[NSBitmapImageRep alloc] initWithCGImage:image] representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
                [png writeToFile:[dir stringByAppendingFormat:@"/%.0f.png", when[i].doubleValue] atomically:NO];
                CGImageRelease(image); CGDataProviderRelease(from);
            }
            _exit(0);
        }
    }
}
