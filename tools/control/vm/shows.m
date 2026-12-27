// shows X Y W H SECONDS: says "ready", and then the time of the day, in seconds, at which that part of the display (in points)
// first looked different, or "never". By the system's display stream, so nothing touches the app that is looked at.
#import <AppKit/AppKit.h>
#import <IOSurface/IOSurface.h>
#include <dlfcn.h>
#include <sys/time.h>
typedef void (^Got)(int32_t, uint64_t, IOSurfaceRef, void *);
typedef void *(*Make)(CGDirectDisplayID, size_t, size_t, int32_t, CFDictionaryRef, dispatch_queue_t, Got);
int main(int c, char **v) { @autoreleasepool {
    int X = atoi(v[1]), Y = atoi(v[2]), W = atoi(v[3]), H = atoi(v[4]); double secs = atof(v[5]);
    Make make = (Make)dlsym(RTLD_DEFAULT, "CGDisplayStreamCreateWithDispatchQueue"); CGError (*go)(void *) = dlsym(RTLD_DEFAULT, "CGDisplayStreamStart");
    static uint8_t *was; __block bool armed = false, said = false; NSObject *lock = [NSObject new];
    void *s = make(CGMainDisplayID(), 1440, 900, 'BGRA', (__bridge CFDictionaryRef)@{ @"kCGDisplayStreamMinimumFrameTime": @0, @"kCGDisplayStreamShowCursor": @NO }, dispatch_queue_create("s", 0), ^(int32_t st, uint64_t t, IOSurfaceRef io, void *u) {
        if (st || !io) return;
        IOSurfaceLock(io, 1, NULL); const uint8_t *b = IOSurfaceGetBaseAddress(io); size_t row = IOSurfaceGetBytesPerRow(io); long n = 0;
        @synchronized (lock) {
            if (!was) was = calloc(W * H, 1);
            for (int y = 0; y < H; y++) for (int x = 0; x < W; x++) { uint8_t p = b[(Y + y) * row + (X + x) * 4 + 1]; if (!armed) was[y * W + x] = p; else n += abs(p - was[y * W + x]) > 20; }
            if (armed && n > 60 && !said) { said = true; struct timeval tv; gettimeofday(&tv, NULL); printf("%.4f\n", tv.tv_sec + tv.tv_usec / 1e6); fflush(stdout); exit(0); }
        }
        IOSurfaceUnlock(io, 1, NULL); });
    go(s); usleep(700000); @synchronized (lock) { armed = true; } puts("ready"); fflush(stdout); usleep(secs * 1e6); puts("never"); } return 0; }
