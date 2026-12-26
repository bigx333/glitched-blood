// pace SECONDS: when the display's picture changed, as the system's display stream tells it: a line of JSON with the
// number of new pictures and the milliseconds between them. It copies no picture, so that it costs little.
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
        double secs = argc > 1 ? atof(argv[1]) : 5;
        Make make = (Make)dlsym(RTLD_DEFAULT, "CGDisplayStreamCreateWithDispatchQueue"); Go start = (Go)dlsym(RTLD_DEFAULT, "CGDisplayStreamStart");
        CGDirectDisplayID d = CGMainDisplayID();
        NSMutableArray<NSNumber *> *at = [NSMutableArray array];
        // Every picture, not the ten or so a second that a stream gives by itself.
        NSDictionary *how = @{ @"kCGDisplayStreamMinimumFrameTime": @0, @"kCGDisplayStreamQueueDepth": @8, @"kCGDisplayStreamShowCursor": @NO };
        void *stream = make(d, CGDisplayPixelsWide(d), CGDisplayPixelsHigh(d), 'BGRA', (__bridge CFDictionaryRef)how, dispatch_queue_create("pace", DISPATCH_QUEUE_SERIAL), ^(int32_t status, uint64_t shown, IOSurfaceRef s, void *u) {
            (void)u;
            if (status || !s) return;
            @synchronized (at) { [at addObject:@(ms(shown))]; }
        });
        if (!stream || start(stream)) { fprintf(stderr, "pace: no display stream\n"); return 1; }
        usleep(500000);
        double from = ms(mach_absolute_time());
        usleep((useconds_t)(secs * 1e6));
        NSArray<NSNumber *> *all; @synchronized (at) { all = [at copy]; }
        NSMutableArray<NSString *> *gaps = [NSMutableArray array];
        double was = 0; long n = 0;
        for (NSNumber *t in all) {
            if (t.doubleValue < from) continue;
            n++;
            if (was > 0) [gaps addObject:[NSString stringWithFormat:@"%.1f", t.doubleValue - was]];
            was = t.doubleValue;
        }
        printf("{\"seconds\": %g, \"pictures\": %ld, \"gaps\": [%s]}\n", secs, n, [gaps componentsJoinedByString:@", "].UTF8String);
    }
    return 0;
}
